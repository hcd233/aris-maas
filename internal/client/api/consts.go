package api

import (
	"time"
)

const (
	clientModelsListMaxBodyBytes = 1 << 20
	arisClientHTTPTimeout        = 5 * time.Second
	agentPollTimeout             = 25 * time.Second
	agentMaxResponseBytes        = 1 << 20
	agentDeviceHeader            = "X-Aris-Device"
	agentDeviceBytes             = 32
	agentURLSuffixes             = "?#"
	agentIPv4Loopback            = "127.0.0.1"
)

const (
	unsetTimeout       = 0
	unavailableLatency = 0
	pathSeparator      = "/"
	emptyField         = ""
	minIntervalSeconds = 1
	firstAckSeq        = 1
	firstByteIndex     = 0
	singleTraceHeader  = 1
	traceIDLength      = 36
	traceIDVersion     = 4
	overflowProbeBytes = 1

	msgInvalidAgentOrigin = "api.invalidAgentOrigin"
	msgInvalidAgentKey    = "api.invalidAgentKey"
	msgAgentFailure       = "api.agentFailure"
	msgAgentRejected      = "api.agentRejected"

	msgHealthCheck   = "api.healthCheck"
	msgListModels    = "api.listModels"
	msgCheckKey      = "api.checkKey"
	msgCreateRequest = "api.createRequest"
	msgSendRequest   = "api.sendRequest"
	msgRejected      = "api.rejected"
	msgListRejected  = "api.listRejected"
	msgReadModels    = "api.readModels"
	msgDecodeModels  = "api.decodeModels"
)

const (
	emptyLength            = 0
	querySeparator         = "?"
	contentTypeHeader      = "Content-Type"
	jsonContentType        = "application/json"
	memoryHTTPError        = "http_error"
	memoryInvalidResponse  = "invalid_response"
	memoryUnauthorizedCode = 10001
	memoryUnauthorized     = "unauthorized"
	memoryDeniedCode       = 10002
	memoryDenied           = "permission_denied"
	memoryRequestFailed    = "request_failed"
	operationQuery         = "type"
	projectQuery           = "project"
	requestIDQuery         = "requestId"
	unsetQueryValue        = 0
	limitQuery             = "limit"
	cursorQuery            = "cursor"
	nameQuery              = "name"
	expectedVersionQuery   = "expectedVersion"
	decimalBase            = 10
	kindQuery              = "kind"
	statusQuery            = "status"
	entryIDQuery           = "id"
)
