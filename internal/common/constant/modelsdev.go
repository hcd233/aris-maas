package constant

import "time"

const (
	ModelsDevCatalogLoadTimeout = 30 * time.Second

	ModelsDevModelsField      = "models"
	ModelsDevCostField        = "cost"
	ModelsDevTextField        = "text"
	ModelsDevMultipliersField = "multipliers"
	ModelsDevInputField       = "input"
	ModelsDevOutputField      = "output"
	ModelsDevUnitField        = "unit"
	ModelsDevPriceField       = "price"
	ModelsDevCacheField       = "cache"
	ModelsDevReasoningField   = "reasoning"
	ModelsDevOverridesField   = "overrides"
	ModelsDevFactorField      = "factor"
	ModelsDevWhenField        = "when"
	ModelsDevContextField     = "context"
	ModelsDevEqualsField      = "equals"
	ModelsDevInField          = "in"

	ModelsDevExponentMarkers = "eE"
	ModelsDevNonZeroDigits   = "123456789"

	ModelsDevCache5m          = "5m"
	ModelsDevCache1h          = "1h"
	ModelsDevCache30m         = "30m"
	ModelsDevCache12h         = "12h"
	ModelsDevCachePair1h      = "5m+1h"
	ModelsDevCachePair12h     = "30m+12h"
	ModelsDevScalarWrite      = "number"
	ModelsDevGreaterThan      = "gt"
	ModelsDevAtLeast          = "gte"
	ModelsDevBatchField       = "batch"
	ModelsDevServiceTierField = "service_tier"
	ModelsDevRegionField      = "region"
	ModelsDevGlobalRegion     = "global"
	ModelsDevNegatedField     = "not"
	ModelsDevAudioCost        = "audio"
	ModelsDevImageCost        = "image"
	ModelsDevVideoCost        = "video"
	ModelsDevSearchCost       = "web_search"
	ModelsDevTrueLiteral      = "true"
	ModelsDevPDFMIME          = "application/pdf"
)

const ModelsDevMaxSafeInteger int64 = 1<<53 - 1
