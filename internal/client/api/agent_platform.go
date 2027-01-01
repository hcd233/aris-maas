package api

import (
	"bufio"
	"errors"
	"io"
	"os"
	"runtime"
	"strings"

	wire "github.com/hcd233/aris-maas/internal/common/agentwire"
	"github.com/hcd233/aris-maas/internal/common/constant"
)

func AgentDistro() string {
	if runtime.GOOS != constant.AgentLinux {
		return constant.EmptyString
	}
	f, err := os.Open(constant.AgentReleaseFile)
	if errors.Is(err, os.ErrNotExist) {
		f, err = os.Open(constant.AgentReleaseFallback)
	}
	if err != nil {
		return constant.EmptyString
	}
	defer f.Close() //nolint:errcheck // 系统标识文件只读。
	return ParseAgentDistro(f)
}

// ParseAgentDistro 只解析静态 ID，不执行 os-release 中的 shell 表达式。
func ParseAgentDistro(r io.Reader) string {
	scanner := bufio.NewScanner(io.LimitReader(r, constant.AgentReleaseLimit))
	for scanner.Scan() {
		id, ok := strings.CutPrefix(strings.TrimSpace(scanner.Text()), constant.AgentReleaseID)
		if !ok {
			continue
		}
		for _, quote := range []string{constant.AgentDoubleQuote, constant.AgentSingleQuote} {
			if inner, has := strings.CutPrefix(id, quote); has {
				value, closed := strings.CutSuffix(inner, quote)
				if !closed {
					return constant.EmptyString
				}
				id = value
				break
			}
		}
		return wire.LinuxDistro(id)
	}
	return constant.EmptyString
}
