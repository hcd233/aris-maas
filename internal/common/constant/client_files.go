package constant

const ClientExistingFileMode = 0

const (
	ClientNoPermissions = 0
	ClientIgnoredMode   = 0
	ClientSingleLink    = 1
)

const ClientExecutableBits = 0o111

const (
	ClientPrivateDirMode  = 0o700
	ClientPrivateFileMode = 0o600
)

const (
	AtomicFileHiddenPrefix     = "."
	AtomicFileTemporaryPattern = ".tmp-*"
)

const ExecutableUnresolvedPath = ""
