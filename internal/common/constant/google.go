package constant

const (
	GoogleFileSearch         = "file_search"
	GooglePreviousID         = "previousinteractionid"
	GoogleContinuation       = "continuationtoken"
	GoogleWebhookConfig      = "webhookconfig"
	GoogleWebhookURI         = "webhookuri"
	GoogleWebhook            = "webhook"
	GoogleAgent              = "agent"
	GoogleAgentConfig        = "agentconfig"
	GoogleEnvironment        = "environment"
	GoogleEnvironmentID      = "environmentid"
	GoogleBackground         = "background"
	GoogleFalse              = "false"
	GoogleCountRequest       = "generateContentRequest"
	GoogleCountRequestSnake  = "generate_content_request"
	GoogleModelPrefix        = "models/"
	GoogleCachedContent      = "cachedContent"
	GoogleCachedContentSnake = "cached_content"
)

const (
	GoogleDone              = "completed"
	GoogleNeedsAction       = "requires_action"
	GoogleNeedsContinuation = "requires_continuation"
	GoogleFailed            = "failed"
	GoogleCanceled          = "cancelled" //nolint:misspell // Google wire spelling.
	GoogleIncomplete        = "incomplete"
	GoogleErrorEvent        = "error"
	GoogleCompletedEvent    = "interaction.completed"
	GoogleDeltaSuffix       = ".delta"
	GoogleDataPrefix        = "data:"
)

const GoogleIncompleteMessage = "Google interaction did not complete"

const GoogleAuditBufferLimit = 16 << 20

const GoogleInteractionsPath = "/interactions"
