package agent

import (
	"os/user"

	"github.com/hcd233/aris-maas/internal/common/constant"
)

// accountHome 从系统账户读取主目录。os.UserHomeDir 与配置路径都依赖 HOME，无法识别临时目录。
func accountHome() (string, error) {
	account, err := user.Current()
	if err != nil {
		return constant.EmptyString, err
	}
	return account.HomeDir, nil
}
