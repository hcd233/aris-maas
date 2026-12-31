package dao

import dbmodel "github.com/hcd233/aris-maas/internal/infrastructure/database/model"

// ModelDAO Model表DAO
type ModelDAO struct {
	baseDAO[dbmodel.Model]
}
