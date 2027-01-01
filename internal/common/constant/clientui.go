package constant

const (
	ClientDropRune       = -1
	ClientUIJSONIndent   = "  "
	ClientUISpaceRune    = ' '
	ClientUIBacktick     = "`"
	ClientUINoTicks      = 0
	ClientUIFencePadding = 1
	ClientUIPipe         = "|"
	ClientUIEscapedPipe  = "\\|"
)

const ClientUINoHost = ""

const (
	ClientUIColorPrimaryLight = "#C15F3C"
	ClientUIColorPrimaryDark  = "#D97757"
	ClientUIColorSuccessLight = "#3E7C4F"
	ClientUIColorSuccessDark  = "#6FBF73"
	ClientUIColorWarningLight = "#B8860B"
	ClientUIColorWarningDark  = "#E5C07B"
	ClientUIColorErrorLight   = "#B3372F"
	ClientUIColorErrorDark    = "#E06C75"
	ClientUIColorMutedLight   = "#8A8A8A"
	ClientUIColorMutedDark    = "#6E6E6E"

	ClientUIIconOK      = "✓"
	ClientUIIconFail    = "✗"
	ClientUIIconWarn    = "!"
	ClientUIIconSection = "◆"

	ClientUIProgressUnknown = -1
	ClientUIProgressFull    = 100
	ClientUIProgressWidth   = 20
)

const (
	ClientUIErrorSeparator  = ": "
	ClientUITraceIDPrefix   = " traceID="
	ClientUIRowGap          = " "
	ClientUIRowDetailPrefix = " · "

	ClientUIStepFormat             = "[%d/%d]"
	ClientUIPanelVerticalPadding   = 0
	ClientUIPanelHorizontalPadding = 1
	ClientUIExistingTTYMode        = 0
	ClientUICompletionBufferSize   = 1
	ClientUIUnknownTotal           = 0
	ClientUIProgressFilled         = "="
	ClientUIProgressRemaining      = "-"
	ClientUIProgressFormat         = "[%s] %3d%% %s"
)
