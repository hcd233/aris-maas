package update

import (
	"time"
)

const (
	// arisClientReleaseBaseURL release 资产源；与 install_aris_client.sh.tmpl 的 gh_base 同源
	arisClientReleaseBaseURL = "https://github.com/hcd233/aris-maas/releases/latest/download"
	// arisClientReleaseDownloadSegment 重定向地址中携带 tag 的路径段：releases/download/<tag>/<asset>
	arisClientReleaseDownloadSegment = "download"
	// arisClientEnvValueTrueList 环境变量视为真值的取值（大小写不敏感）
	arisClientEnvValueTrueList = "1,true,yes,on"
	// arisClientEnvValueSeparator 真值列表分隔符
	arisClientEnvValueSeparator = ","
	// arisClientUpdateProbeTimeout aris update 解析最新 tag 的超时（显式命令容忍慢网络）
	arisClientUpdateProbeTimeout = 30 * time.Second
	// arisClientUpdateNoticeWait 命令结束后等待提示的最长时间
	arisClientUpdateNoticeWait = 400 * time.Millisecond
	// arisClientUpdateDownloadTimeout 下载、校验与替换的整体超时
	arisClientUpdateDownloadTimeout = 5 * time.Minute
	// arisClientUpdateMaxRedirects 更新源重定向跳数上限（默认 10 跳）
	arisClientUpdateMaxRedirects = 10
	// arisClientLoopbackHost 允许 http 更新的本地主机名（mirror/测试）
	arisClientLoopbackHost = "localhost"
	// arisClientUpdateProbePattern 目标目录可写性预检临时文件模板
	arisClientUpdateProbePattern = ".aris-update-probe-*"
	// arisClientVersionPrefixV 版本 tag 的 v 前缀
	arisClientVersionPrefixV = "v"

	arisClientOSDarwin  = "darwin"
	arisClientOSLinux   = "linux"
	arisClientArchAMD64 = "amd64"
	arisClientArchARM64 = "arm64"
)

const (
	skillsAsset             = "aris-skills.tar.gz"
	skillsLatest            = "latest"
	skillsVersionPattern    = `^v\d+\.\d+\.\d+$`
	latestDownloadPath      = "/releases/latest/download"
	releaseDownloadPath     = "/releases/download/"
	maxSkillsArchiveBytes   = 4 << 20
	maxSkillsChecksumBytes  = 4 << 10
	msgInvalidSkillsVersion = "update.invalidSkillsVersion"
)

const (
	updateHeading     = "# "
	versionParts      = 3
	versionSeparator  = "."
	minVersionPart    = 0
	versionsEqual     = 0
	noVersion         = ""
	unsetEnv          = ""
	noCommands        = 0
	agentCommand      = "agent"
	logsCommand       = "logs"
	checkResultBuffer = 1

	noAsset            = ""
	defaultBinaryPath  = ""
	unsetSource        = ""
	schemeSeparator    = "://"
	pathSeparator      = "/"
	lastRequestOffset  = 1
	firstPathSegment   = 0
	tagOffset          = 1
	lineBreak          = "\n"
	noDigest           = ""
	emptyLineFields    = 0
	fieldsWithFilename = 2
	digestField        = 0
	filenameField      = 1
	binaryFileMarker   = "*"
	overflowProbeBytes = 1
	noBytes            = 0
)

const (
	msgAvailable           = "update.available"
	msgUpToDate            = "update.upToDate"
	msgUpdated             = "update.updated"
	msgDownloading         = "update.downloading"
	msgUnknownVersion      = "update.unknownVersion"
	msgInvalidChecksum     = "update.invalidChecksum"
	msgInvalidChecksumFile = "update.invalidChecksumFile"
	msgMissingBinary       = "update.missingBinary"
	msgUnsupportedPlatform = "update.unsupportedPlatform"
	msgRedirectLimit       = "update.redirectLimit"
	msgInsecureSource      = "update.insecureSource"
	msgAssetRejected       = "update.assetRejected"
	msgArchiveTooLarge     = "update.archiveTooLarge"
	msgBinaryTooLarge      = "update.binaryTooLarge"
	msgCreateProbe         = "update.createProbe"
	msgProbeFailed         = "update.probeFailed"
	msgCreateDownload      = "update.createDownload"
	msgDownloadFailed      = "update.downloadFailed"
	msgReadFailed          = "update.readFailed"
	msgOpenArchive         = "update.openArchive"
	msgReadArchive         = "update.readArchive"
	msgExtractFailed       = "update.extractFailed"
	msgReadOnly            = "update.readOnly"
	msgParseSource         = "update.parseSource"
)
