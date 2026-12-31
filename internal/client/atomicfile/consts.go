package atomicfile

const (
	hiddenPrefix     = "."
	temporaryPattern = ".tmp-*"
)

const (
	msgCreateTemp    = "atomicfile.createTemp"
	msgSecureTemp    = "atomicfile.secureTemp"
	msgWriteTemp     = "atomicfile.writeTemp"
	msgSyncTemp      = "atomicfile.syncTemp"
	msgCloseTemp     = "atomicfile.closeTemp"
	msgReplaceTarget = "atomicfile.replaceTarget"
)
