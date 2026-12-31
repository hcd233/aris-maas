package dao

import (
	"github.com/hcd233/aris-maas/internal/infrastructure/database/model"
)

// UserDAO 用户DAO
type UserDAO struct {
	baseDAO[model.User]
}
