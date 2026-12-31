package dao

import (
	dbmodel "github.com/hcd233/aris-maas/internal/infrastructure/database/model"
)

// ProxyAPIKeyDAO 代理API密钥DAO
type ProxyAPIKeyDAO struct {
	baseDAO[dbmodel.ProxyAPIKey]
}
