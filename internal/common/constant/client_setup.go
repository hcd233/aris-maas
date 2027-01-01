package constant

const (
	ClientSetupInitFormat  = "# %s\n\n- %s\n"
	ClientSetupDefaultRoot = ""
	ClientSetupNoAPIKey    = ""

	ClientSetupAPIKeyEnv    = "ARIS_API_KEY"
	ClientSetupMemoryKeyEnv = "ARIS_MEMORY_API_KEY"
	ClientSetupMaxAttempts  = 5
	ClientSetupLastAttempt  = ClientSetupMaxAttempts - 1
	ClientSetupEmptyInput   = ""

	ClientSetupHTTPPrefix  = HTTPSchemeHTTP + URLSchemeSeparator
	ClientSetupHTTPSPrefix = ArisClientSchemeHTTPS + URLSchemeSeparator

	ClientSetupHostPlaceholder = "https://aris.example.com"
)
