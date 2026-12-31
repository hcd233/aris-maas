package memory_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/bytedance/sonic"
	"github.com/hcd233/aris-maas/internal/client/api"
	"github.com/hcd233/aris-maas/internal/client/memory"
	"github.com/hcd233/aris-maas/internal/common/enum"
	m "github.com/hcd233/aris-maas/internal/common/memoryview"
	"github.com/hcd233/aris-maas/internal/dto"
)

func TestMemoryResultFormats(t *testing.T) {
	t.Parallel()
	stamp := dto.MemoryWriteStamp{Version: 42}
	for _, tc := range []struct {
		value memory.Result
		want  string
	}{
		{&dto.MemoryGetRsp{Project: "demo", Entry: m.Entry{Body: "note\n# next\x1b[31m"}}, "note\n    # next"},
		{&dto.MemoryQuotaRsp{QuotaReport: m.QuotaReport{Partitions: []m.Partition{{Limit: m.Limit{Kind: enum.MemoryKnowledge, PerItem: 12345}}}}}, "12345"},
		{&dto.MemoryGetProjectRsp{Project: m.Project{Name: "demo"}}, "demo"},
		{&dto.MemoryCreateProjectRsp{Name: "demo", MemoryWriteStamp: stamp}, "42"},
		{&dto.MemoryUpdateProjectRsp{Name: "demo", MemoryWriteStamp: stamp}, "demo"},
		{&dto.MemoryCreationRsp{Receipt: m.Receipt{ID: "m3", State: "created", Version: 42}}, "m3"},
		{&dto.MemoryPublishRsp{ID: "m4", MemoryWriteStamp: stamp}, "m4"},
		{&dto.MemoryUpdateRsp{ID: "m5", MemoryWriteStamp: stamp}, "m5"},
		{&dto.MemoryPutPreferenceRsp{MemoryWriteStamp: stamp}, "42"},
		{&dto.MemoryClearPreferenceRsp{MemoryWriteStamp: stamp}, "42"},
		{&dto.MemoryDeleteRsp{}, "#"},
		{&dto.MemoryDeleteProjectRsp{}, "#"},
	} {
		var out bytes.Buffer
		if err := memory.WriteResult(&out, tc.value, false); err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(out.String(), "#") || !strings.Contains(out.String(), tc.want) || strings.Contains(out.String(), "\x1b") {
			t.Errorf("%T missing Markdown or unsafe output %q", tc.value, out.String())
		}
		out.Reset()
		if err := memory.WriteResult(&out, tc.value, true); err != nil {
			t.Fatal(err)
		}
		want, err := sonic.MarshalIndent(tc.value, "", "  ")
		if err != nil || out.String() != string(want)+"\n" {
			t.Errorf("%T unexpected JSON %q: %v", tc.value, out.String(), err)
		}
	}
}

func TestMemoryQuotaDiagnostics(t *testing.T) {
	t.Parallel()
	err := &api.MemoryError{TraceID: "trace", MemoryDiagnostic: &dto.MemoryDiagnostic{
		Reason: "quota_exceeded", QuotaViolation: &m.QuotaViolation{Kind: enum.MemoryTask, Dimension: "count", Used: 10, Limit: 10, Delta: 5, OverBy: 5},
	}}
	md := memory.Message(err, false, "example")
	if !strings.Contains(md, "trace") || !strings.Contains(md, "count") || !strings.Contains(md, "5") || sonic.Valid([]byte(md)) {
		t.Fatalf("invalid Markdown diagnostic: %s", md)
	}
	data := memory.Message(err, true, "example")
	if !sonic.Valid([]byte(data)) || !strings.Contains(data, "\n  \"overBy\": 5") {
		t.Fatalf("invalid JSON diagnostic: %s", data)
	}
}
