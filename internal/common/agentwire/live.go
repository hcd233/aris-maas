package agentwire

import "github.com/hcd233/aris-maas/internal/common/constant"

// LiveQuery 为空时只订阅账号清单，提供目标时四项必须齐全。
type LiveQuery struct {
	MachineID   string `query:"machineId"`
	Harness     string `query:"harness"`
	WorkspaceID string `query:"workspaceId"`
	SessionID   string `query:"sessionId"`
}

type WatchInput struct {
	BootID  string `json:"bootId"`
	Version string `json:"version,omitempty"`
}

type WatchTarget struct {
	Target      Target `json:"target"`
	WatchID     string `json:"watchId"`
	RemainingMs int64  `json:"remainingMs"`
	LastSeq     int64  `json:"lastSeq"`
}

type WatchResult struct {
	WaitedMs int64         `json:"waitedMs"`
	Version  string        `json:"version"`
	Targets  []WatchTarget `json:"targets"`
}

// LiveWindow 是可独立替换的原生历史页，不依赖此前的任务帧。
type LiveWindow struct {
	HistoryRequired  bool      `json:"historyRequired,omitempty"`
	State            string    `json:"state"`
	Messages         []Message `json:"messages"`
	Before           *string   `json:"before" nullable:"true"`
	ActiveMessageIDs []string  `json:"activeMessageIds"`
}

type LiveUpdate struct {
	Target  Target `json:"target"`
	WatchID string `json:"watchId"`
	Seq     int64  `json:"seq"`
	LiveWindow
}

type LiveInput struct {
	BootID string `json:"bootId"`
	LiveUpdate
}

type LiveResult struct {
	AckSeq int64 `json:"ackSeq"`
}

type LiveFrame struct {
	Type string `json:"type"`
	*LiveUpdate
}

func (in *WatchInput) UnmarshalJSON(data []byte) error {
	type body WatchInput
	return decodeStrict(data, (*body)(in))
}

func (in *LiveInput) UnmarshalJSON(data []byte) error {
	type body LiveInput
	return decodeStrict(data, (*body)(in), constant.AgentLiveSeqField)
}
