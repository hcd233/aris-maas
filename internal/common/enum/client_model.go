package enum

const (
	ClientModelModelsStepIndex = iota
	ClientModelHarnessStepIndex
	ClientModelProtocolStepIndex
)

const (
	ClientModelCodexRoot = iota
	ClientModelCodexOther
	ClientModelCodexProfile
	ClientModelCodexMemories
	ClientModelCodexProvider
)

const (
	ClientModelModelsStage = iota + 1
	ClientModelHarnessStage
	ClientModelConnectionStage
	ClientModelProtocolStage
	ClientModelReviewStage
	ClientModelFinishedStage
)
