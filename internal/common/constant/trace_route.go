package constant

const (
	TraceAPIPrefix          = "/api/"
	TraceGooglePrefix       = TraceAPIPrefix + "google/v1beta"
	TraceGoogleInteractions = TraceGooglePrefix + "/interactions"
	TraceGoogleModels       = TraceGooglePrefix + "/models/"
	TraceGoogleCountSuffix  = ":counttokens"
	TracePlaygroundChat     = WebAPIPrefix + "/playground/chat"
)
