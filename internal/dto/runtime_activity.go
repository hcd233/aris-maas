package dto

// RuntimeActivityStreamReq 订阅当前实例的活动，无查询参数。
type RuntimeActivityStreamReq struct{}

// RuntimeTraceCaptureReq 录制请求。
type RuntimeTraceCaptureReq struct {
	Body *RuntimeTraceCaptureReqBody `json:"body"`
}

// RuntimeTraceCaptureReqBody 仅允许录制当前实况所连接的进程。
type RuntimeTraceCaptureReqBody struct {
	DurationMs     int    `json:"durationMs,omitempty" default:"3000" minimum:"1000" maximum:"5000" doc:"录制时长（毫秒）"`
	ExpectedBootID string `json:"expectedBootId" format:"uuid" doc:"实况快照中的进程启动标识"`
	RequestID      string `json:"requestId" format:"uuid" doc:"本次点击的唯一标识"`
}

// RuntimeTraceCaptureRsp 仅返回当前录制中脱敏的状态区间。
type RuntimeTraceCaptureRsp struct {
	CommonRsp
	Pod        string                `json:"pod" doc:"实例名"`
	BootID     string                `json:"bootId" doc:"进程启动标识"`
	CaptureID  string                `json:"captureId" doc:"本次录制标识"`
	DurationUs int64                 `json:"durationUs" doc:"实际录制时长（微秒）"`
	Truncated  bool                  `json:"truncated" doc:"是否达到采集或响应上限"`
	Segments   []RuntimeTraceSegment `json:"segments" doc:"调度片段"`
}

// RuntimeTraceSegment Go 调度区间，业务关联只在已标注时返回。
type RuntimeTraceSegment struct {
	GoID         string `json:"goId" doc:"协程编号"`
	State        string `json:"state" doc:"调度状态"`
	StartUs      int64  `json:"startUs" doc:"相对录制起点的开始时间（微秒）"`
	EndUs        int64  `json:"endUs" doc:"相对录制起点的结束时间（微秒）"`
	Reason       string `json:"reason,omitempty" doc:"等待类别"`
	Op           string `json:"op,omitempty" doc:"业务操作"`
	Route        string `json:"route,omitempty" doc:"路由模板标签（含方法，不含参数值与查询串）"`
	TaskID       string `json:"taskId,omitempty" doc:"任务编号"`
	ParentTaskID string `json:"parentTaskId,omitempty" doc:"父任务编号"`
}
