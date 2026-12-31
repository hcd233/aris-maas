package activity

import "time"

const (
	batchInterval     = 100 * time.Millisecond
	historyWindow     = 10 * time.Second
	heartbeatInterval = 5 * time.Second
	maxSubscribers    = 8
	maxEvents         = 2048
	maxTasks          = 1024
	eventStart        = "start"
	eventPhase        = "phase"
	eventPulse        = "pulse"
	eventEnd          = "end"
	eventRoute        = "route"
	maxRouteLen       = 160
	frameSnapshot     = "snapshot"
	frameBatch        = "batch"
	frameHeartbeat    = "heartbeat"
)
