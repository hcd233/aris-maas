package enum

const (
	ClientSetupConnectStep = iota + 1
	ClientSetupAPIKeyStep
	ClientSetupSaveStep
	ClientSetupTotalSteps = ClientSetupSaveStep
)
