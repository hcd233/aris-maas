package pool_manager

import (
	"context"
	"testing"
	"time"

	"github.com/hcd233/aris-maas/internal/common/activity"
	"github.com/hcd233/aris-maas/internal/domain/modelcall"
	mcaggregate "github.com/hcd233/aris-maas/internal/domain/modelcall/aggregate"
	"github.com/hcd233/aris-maas/internal/dto"
	"github.com/hcd233/aris-maas/internal/infrastructure/pool"
	"github.com/hcd233/aris-maas/internal/util"
)

type blockedAudit struct {
	modelcall.AuditRepository
	started chan struct{}
	release chan struct{}
}

func (a *blockedAudit) Save(context.Context, *mcaggregate.ModelCallAudit) error {
	close(a.started)
	<-a.release
	return nil
}

//nolint:paralleltest // 活动订阅汇集整个进程的事件，断言时需与其他请求隔离。
func TestAuditActivityOutlivesResponse(t *testing.T) {
	sub := activity.Subscribe()
	if sub == nil {
		t.Fatal("activity subscription unavailable")
	}
	defer sub.Close()
	repo := &blockedAudit{started: make(chan struct{}), release: make(chan struct{})}
	pm := pool.NewPoolManager(nil, repo, nil, nil, nil)
	ctx := activity.Start(t.Context(), "responses", "processing")
	err := pm.SubmitModelCallAuditTask(&dto.ModelCallAuditTask{Ctx: util.CopyContextValues(ctx)})
	activity.End(ctx, "ok")
	if err != nil {
		pm.Stop()
		t.Fatal(err)
	}
	select {
	case <-repo.started:
	case <-time.After(5 * time.Second):
		close(repo.release)
		t.Fatal("audit worker did not start")
	}
	progress := sub.Next().Events
	close(repo.release)
	pm.Stop()
	if len(progress) != 4 || progress[1].Op != "audit" || progress[1].Phase != "queued" || progress[1].ParentTaskID != progress[0].TaskID {
		t.Fatalf("missing queued audit: %+v", progress)
	}
	processing, finished := progress[2], progress[3]
	if processing.Type == "end" {
		processing, finished = finished, processing
	}
	if processing.Phase != "processing" || processing.TaskID != progress[1].TaskID || finished.TaskID != progress[0].TaskID {
		t.Fatalf("incorrect handoff: %+v", progress)
	}
	done := sub.Next().Events
	if len(done) != 1 || done[0].TaskID != processing.TaskID || done[0].Outcome != "ok" {
		t.Fatalf("incorrect audit outcome: %+v", done)
	}
}
