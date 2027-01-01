// dataset 导出内联图片（共享 sqlite 内存库，串行执行）。
//
//nolint:paralleltest // 共享 sqlite 内存库，必须串行
package cross_tenant_session

import (
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/bytedance/sonic"

	"github.com/hcd233/aris-maas/internal/common/enum"
	"github.com/hcd233/aris-maas/internal/common/vo"
	dbmodel "github.com/hcd233/aris-maas/internal/infrastructure/database/model"
)

type exportedConversation struct {
	Images []string `json:"images"`
}

// exportImages 按 SSE 事件读取会话，核对 X-Total-Sessions 声明的数量。
func (f *crossTenantSessionFixture) exportImages(t *testing.T) (images [][]string, done bool) {
	t.Helper()
	status, header, data := f.doWithHeader(t, http.MethodGet, "/api/web/v1/dataset/export", f.tokenA, "")
	if status != http.StatusOK || !strings.HasPrefix(header.Get("Content-Type"), "text/event-stream") {
		t.Fatalf("export status=%d content-type=%s body=%s", status, header.Get("Content-Type"), data)
	}
	if header.Get("X-Accel-Buffering") != "no" || header.Get("Content-Encoding") != "" {
		t.Fatalf("unexpected stream headers: %v", header)
	}
	total, err := strconv.Atoi(header.Get("X-Total-Sessions"))
	if err != nil || total == 0 {
		t.Fatalf("bad X-Total-Sessions %q", header.Get("X-Total-Sessions"))
	}
	body, complete := strings.CutSuffix(string(data), "\n\n")
	if !complete {
		t.Fatal("incomplete SSE event")
	}
	events := strings.Split(body, "\n\n")
	for _, event := range events {
		line, ok := strings.CutPrefix(event, "data: ")
		if !ok || strings.ContainsAny(line, "\r\n") {
			t.Fatalf("want a single SSE data line, got %q", event)
		}
		var conv exportedConversation
		if err := sonic.UnmarshalString(line, &conv); err != nil {
			t.Fatalf("decode line: %v (%s)", err, line)
		}
		if len(conv.Images) > 0 {
			images = append(images, conv.Images)
		}
	}
	return images, len(events) == total
}

// TestDatasetExportNoMatchIsJSONError 无匹配会话时在开始流式输出前返回普通 JSON 业务错误
func TestDatasetExportNoMatchIsJSONError(t *testing.T) {
	f := newCrossTenantSessionFixture(t)
	status, header, data := f.doWithHeader(t, http.MethodGet, "/api/web/v1/dataset/export?startTime=2099-01-01T00:00:00Z", f.tokenA, "")
	if status != http.StatusOK || !strings.HasPrefix(header.Get("Content-Type"), "application/json") || bizErrorCode(t, data) != bizCodeDataNotExists {
		t.Fatalf("status=%d content-type=%s body=%s", status, header.Get("Content-Type"), data)
	}
}

func TestDatasetExportInlinesImages(t *testing.T) {
	f := newCrossTenantSessionFixture(t)
	f.seedImages(t)
	f.objectStore.objects["images/up.png"] = []byte("up")

	images, done := f.exportImages(t)
	if !done || len(images) != 1 || len(images[0]) != 3 {
		t.Fatalf("done=%v images=%v", done, images)
	}
	// unprocessable 的原图不作预览，但导出照常内联
	if images[0][0] != "data:image/png;base64,dXA=" || images[0][1] != "data:image/png;base64,cG5n" || images[0][2] != "data:image/png;base64,Ymln" {
		t.Fatalf("images=%v", images[0])
	}
}

func TestDatasetExportMissingBlobStillCompletes(t *testing.T) {
	f := newCrossTenantSessionFixture(t)
	fx := f.seedImages(t)
	if err := f.db.Where("sha256 = ?", fx.uploadedSHA).Delete(&dbmodel.Blob{}).Error; err != nil {
		t.Fatalf("delete blob: %v", err)
	}
	images, done := f.exportImages(t)
	if !done || len(images) != 1 || len(images[0]) != 2 {
		t.Fatalf("done=%v images=%v", done, images)
	}
}

func TestDatasetExportEndsWithSizeErrorEvent(t *testing.T) {
	f := newCrossTenantSessionFixture(t)
	msg := &dbmodel.Message{CheckSum: "dataset-oversized", Message: &vo.UnifiedMessage{
		Role: enum.RoleUser,
		Content: &vo.UnifiedContent{Parts: []*vo.UnifiedContentPart{
			{Type: enum.ContentPartTypeText, Text: strings.Repeat("猫", 256<<10)},
		}},
	}}
	if err := f.db.Create(msg).Error; err != nil {
		t.Fatalf("create message: %v", err)
	}
	refs := make([]uint, 44)
	for i := range refs {
		refs[i] = msg.ID
	}
	oversized := &dbmodel.Session{APIKeyName: sharedKeyName, APIKeyID: f.keyA.ID, MessageIDs: refs}
	if err := f.db.Create(oversized).Error; err != nil {
		t.Fatalf("create session: %v", err)
	}

	status, header, data := f.doWithHeader(t, http.MethodGet, "/api/web/v1/dataset/export", f.tokenA, "")
	if status != http.StatusOK || header.Get("X-Total-Sessions") != "2" {
		t.Fatalf("status=%d total=%q", status, header.Get("X-Total-Sessions"))
	}
	event, tail, found := strings.Cut(string(data), "\n\n")
	line, ok := strings.CutPrefix(event, "data: ")
	var first exportedConversation
	if !found || !ok || sonic.UnmarshalString(line, &first) != nil {
		t.Fatal("expected one complete conversation before the oversized session")
	}
	want := `data: {"error":"session_too_large","sessionId":"` + strconv.FormatUint(uint64(oversized.ID), 10) + `"}` + "\n\n"
	if tail != want {
		t.Fatalf("expected a terminal size error event, got %q", tail)
	}
}
