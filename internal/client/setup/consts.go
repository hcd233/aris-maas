package setup

import "github.com/hcd233/aris-mass/internal/common/constant"

const (
	connectStep = iota + 1
	apiKeyStep
	saveStep
	totalSteps = saveStep
)

const (
	initFormat      = "# %s\n\n- %s\n"
	defaultRoot     = ""
	noAPIKey        = ""
	noDetail        = ""
	apiKeyEnv       = "ARIS_API_KEY"
	memoryKeyEnv    = "ARIS_MEMORY_API_KEY"
	maxAttempts     = 5
	lastAttempt     = maxAttempts - 1
	emptyInput      = ""
	blankLine       = ""
	schemeSeparator = "://"
	httpPrefix      = constant.HTTPSchemeHTTP + schemeSeparator
	httpsPrefix     = constant.ArisClientSchemeHTTPS + schemeSeparator
	pathSeparator   = "/"
	hostPlaceholder = "https://aris.example.com"
)

const (
	msgTerminalRequired = "setup.terminalRequired"
	msgConnectTitle     = "setup.connectTitle"
	msgHostPrompt       = "setup.hostPrompt"
	msgHostRequired     = "setup.hostRequired"
	msgHostScheme       = "setup.hostScheme"
	msgConnecting       = "setup.connecting"
	msgRetryConnection  = "setup.retryConnection"
	msgCheckAddress     = "setup.checkAddress"
	msgKeyTitle         = "setup.keyTitle"
	msgKeyPrompt        = "setup.keyPrompt"
	msgKeyRequired      = "setup.keyRequired"
	msgKeepKey          = "setup.keepKey"
	msgValidatingKey    = "setup.validatingKey"
	msgKeyFailure       = "setup.keyFailure"
	msgRetryKey         = "setup.retryKey"
	msgCheckKey         = "setup.checkKey"
	msgContinue         = "setup.continue"
	msgCancel           = "setup.cancel"
	msgCanceled         = "setup.canceled"
	msgFormFailed       = "setup.formFailed"
	msgSaveTitle        = "setup.saveTitle"
	msgSaving           = "setup.saving"
	msgDone             = "setup.done"
	msgConfigFile       = "setup.configFile"
	msgNextStep         = "setup.nextStep"
)

const (
	msgInitRequired   = "setup.initRequired"
	msgInitHint       = "setup.initHint"
	msgInteractiveKey = "setup.interactiveKey"
	msgMemoryCheck    = "setup.memoryCheck"
)

const (
	msgMemoryKeyTitle = "setup.memoryKeyTitle"
)
