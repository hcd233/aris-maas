package constant

import "time"

const (
	ClientModelsListMaxBodyBytes = 1 << 20
	ArisClientHTTPTimeout        = 5 * time.Second
)

const (
	ClientAPIUnsetTimeout       = 0
	ClientAPIUnavailableLatency = 0

	ClientAPIMinIntervalSeconds = 1
	ClientAPIFirstAckSeq        = 1
	ClientAPIFirstByteIndex     = 0
	ClientAPISingleTraceHeader  = 1
	ClientAPITraceIDLength      = 36
	ClientAPITraceIDVersion     = 4
)

const (
	ClientAPIQuerySeparator       = "?"
	ClientAPIOperationQuery       = "type"
	ClientAPIProjectQuery         = "project"
	ClientAPIRequestIDQuery       = "requestId"
	ClientAPIUnsetQueryValue      = 0
	ClientAPILimitQuery           = "limit"
	ClientAPICursorQuery          = "cursor"
	ClientAPINameQuery            = "name"
	ClientAPIExpectedVersionQuery = "expectedVersion"

	ClientAPIKindQuery    = "kind"
	ClientAPIStatusQuery  = "status"
	ClientAPIEntryIDQuery = "id"
)
