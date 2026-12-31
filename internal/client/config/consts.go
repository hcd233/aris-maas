package config

const (
	// arisClientLegacyConfigDirName 旧版客户端配置目录名，仅用于兼容读取。
	arisClientLegacyConfigDirName = "trace"
)

const (
	noConfigSource       = ""
	emptyConfigBytes     = 0
	privateDirectoryMode = 0o700
	privateFileMode      = 0o600
)

const (
	msgResolveHome        = "config.resolveHome"
	msgReadConfig         = "config.readConfig"
	msgReadLegacy         = "config.readLegacy"
	msgDecodeClientConfig = "config.decodeClientConfig"
	msgEncodeConfig       = "config.encodeConfig"
	msgCreateDirectory    = "config.createDirectory"
	msgSecureDirectory    = "config.secureDirectory"
)
