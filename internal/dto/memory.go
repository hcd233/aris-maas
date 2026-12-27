package dto

import (
	"time"

	"github.com/hcd233/aris-mass/internal/common/enum"
	m "github.com/hcd233/aris-mass/internal/common/memoryview"
)

type MemoryDiagnostic struct {
	Reason string `json:"reason" doc:"Machine-readable reason"`
	*m.QuotaViolation
}
type MemoryResult struct {
	CommonRsp
	Diagnostic *MemoryDiagnostic `json:"diagnostic,omitempty" doc:"Safe error context"`
}

func (r MemoryResult) Result() MemoryResult { return r }

type MemoryWriteStamp struct {
	Version   int64     `json:"version" doc:"Committed version"`
	UpdatedAt time.Time `json:"updatedAt" doc:"Server update time"`
}

type MemoryIdentityReq struct{}

type MemoryIdentityRsp struct {
	MemoryResult
	m.Identity
	// v0.3.6 客户端缺少此字段会拒绝连接。仅兼容旧响应，不参与鉴权。
	LegacyAccess string `json:"memoryAccess,omitempty" deprecated:"true" doc:"Compatibility with CLI v0.3.6"`
}
type MemoryCreationReq struct {
	Type      string `query:"type" doc:"Type"`
	Project   string `query:"project" doc:"Project"`
	RequestID string `query:"requestId" doc:"RequestID"`
}

type MemoryCreationRsp struct {
	MemoryResult
	m.Receipt
}
type MemoryCreateProjectReq struct {
	Body *MemoryCreateProjectReqBody `json:"body" doc:"Published input"`
}
type MemoryCreateProjectReqBody struct {
	RequestID   string `json:"requestId" doc:"RequestID"`
	Name        string `json:"name" doc:"Name"`
	Description string `json:"description" doc:"Description"`
}
type MemoryCreateProjectRsp struct {
	MemoryResult
	MemoryWriteStamp
	Name string `json:"name" doc:"Project name"`
}
type MemoryListProjectsReq struct {
	Limit  int    `query:"limit" doc:"Limit"`
	Cursor string `query:"cursor" doc:"Cursor"`
}

type MemoryListProjectsRsp struct {
	MemoryResult
	m.ProjectPage
}
type MemoryGetProjectReq struct {
	Name string `query:"name" doc:"Name"`
}

type MemoryGetProjectRsp struct {
	MemoryResult
	m.Project
}
type MemoryUpdateProjectReq struct {
	Name string                      `query:"name" doc:"Name"`
	Body *MemoryUpdateProjectReqBody `json:"body" doc:"Published input"`
}
type MemoryUpdateProjectReqBody struct {
	NewName         *string `json:"newName,omitempty" doc:"NewName"`
	Description     *string `json:"description,omitempty" doc:"Description"`
	ExpectedVersion int64   `json:"expectedVersion" doc:"ExpectedVersion"`
}
type MemoryUpdateProjectRsp struct {
	MemoryResult
	MemoryWriteStamp
	Name string `json:"name" doc:"Project name"`
}
type MemoryDeleteProjectReq struct {
	Name            string `query:"name" doc:"Name"`
	ExpectedVersion int64  `query:"expectedVersion" doc:"ExpectedVersion"`
}

type MemoryDeleteProjectRsp struct{ MemoryResult }
type MemoryGetPreferenceReq struct {
}

type MemoryGetPreferenceRsp struct {
	MemoryResult
	m.Preference
	UsedChars int `json:"usedChars" doc:"Preference length"`
	MaxChars  int `json:"maxChars" doc:"Preference limit"`
}
type MemoryPutPreferenceReq struct {
	Body *MemoryPutPreferenceReqBody `json:"body" doc:"Published input"`
}
type MemoryPutPreferenceReqBody struct {
	Body            string `json:"body" doc:"Body"`
	ExpectedVersion int64  `json:"expectedVersion" doc:"ExpectedVersion"`
}
type MemoryPutPreferenceRsp struct {
	MemoryResult
	MemoryWriteStamp
}
type MemoryClearPreferenceReq struct {
	ExpectedVersion int64 `query:"expectedVersion" doc:"ExpectedVersion"`
}

type MemoryClearPreferenceRsp struct {
	MemoryResult
	MemoryWriteStamp
}
type MemoryQuotaReq struct {
	Project string `query:"project" doc:"Project"`
}

type MemoryQuotaRsp struct {
	MemoryResult
	m.QuotaReport
}
type MemoryListReq struct {
	Project string          `query:"project" doc:"Project"`
	Limit   int             `query:"limit" doc:"Limit"`
	Cursor  string          `query:"cursor" doc:"Cursor"`
	Kind    enum.MemoryKind `query:"kind" doc:"Kind"`
	Status  enum.TaskStatus `query:"status" doc:"Status"`
}

type MemoryListRsp struct {
	MemoryResult
	m.EntryPage
}
type MemoryGetReq struct {
	Project         string `query:"project" doc:"Project"`
	ID              string `query:"id" doc:"ID"`
	ExpectedVersion int64  `query:"expectedVersion" doc:"ExpectedVersion"`
}

type MemoryGetRsp struct {
	MemoryResult
	m.Entry
	Project string `json:"project" doc:"Project name"`
}
type MemoryPublishReq struct {
	Project string                `query:"project" doc:"Project"`
	Body    *MemoryPublishReqBody `json:"body" doc:"Published input"`
}
type MemoryPublishReqBody struct {
	RequestID              string          `json:"requestId" doc:"RequestID"`
	ExpectedProjectVersion int64           `json:"expectedProjectVersion" doc:"ExpectedProjectVersion"`
	Kind                   enum.MemoryKind `json:"kind" doc:"Kind"`
	Title                  string          `json:"title" doc:"Title"`
	Description            string          `json:"description" doc:"Description"`
	Body                   string          `json:"body" doc:"Body"`
}
type MemoryPublishRsp struct {
	MemoryResult
	MemoryWriteStamp
	ID      string `json:"id" doc:"Memory ID"`
	Project string `json:"project" doc:"Project name"`
}
type MemoryUpdateReq struct {
	Project string               `query:"project" doc:"Project"`
	ID      string               `query:"id" doc:"ID"`
	Body    *MemoryUpdateReqBody `json:"body" doc:"Published input"`
}
type MemoryUpdateReqBody struct {
	Title           *string          `json:"title,omitempty" doc:"Title"`
	Description     *string          `json:"description,omitempty" doc:"Description"`
	Body            *string          `json:"body,omitempty" doc:"Body"`
	Status          *enum.TaskStatus `json:"status,omitempty" doc:"Status"`
	ExpectedVersion int64            `json:"expectedVersion" doc:"ExpectedVersion"`
}
type MemoryUpdateRsp struct {
	MemoryResult
	MemoryWriteStamp
	ID      string `json:"id" doc:"Memory ID"`
	Project string `json:"project" doc:"Project name"`
}
type MemoryDeleteReq struct {
	Project         string `query:"project" doc:"Project"`
	ID              string `query:"id" doc:"ID"`
	ExpectedVersion int64  `query:"expectedVersion" doc:"ExpectedVersion"`
}

type MemoryDeleteRsp struct{ MemoryResult }
