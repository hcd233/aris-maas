package agentwire

import (
	"github.com/hcd233/aris-maas/internal/common/constant"
	"slices"
)

// LinuxDistro 只接受已知发行版 ID，不把主机提供的任意文本传给其他终端。
func LinuxDistro(id string) string {
	if id == constant.AgentSUSELeap || id == constant.AgentSUSETumbleweed {
		return constant.AgentSUSE
	}
	if slices.Contains(constant.AgentLinuxDistros, id) {
		return id
	}
	return constant.EmptyString
}
