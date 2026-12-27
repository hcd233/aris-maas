// Package memory runs the CLI's personal and project memory commands.
package memory

import (
	"context"
	"net/http"

	"github.com/hcd233/aris-mass/internal/client/api"
	"github.com/hcd233/aris-mass/internal/client/config"
	"github.com/hcd233/aris-mass/internal/common/ierr"
	"github.com/hcd233/aris-mass/internal/common/memoryview"
	"github.com/hcd233/aris-mass/internal/dto"
)

func ResolveClient(ctx context.Context, cfg config.Config, hc *http.Client) (*api.Client, memoryview.Identity, error) {
	var zero memoryview.Identity
	if cfg.Host == emptyText || cfg.APIKey == emptyText {
		return nil, zero, Failure(notConfigured)
	}
	client := api.New(cfg.Host, cfg.APIKey, hc)
	main, e := client.MemoryIdentity(ctx, &dto.MemoryIdentityReq{})
	if e != nil {
		return nil, zero, e
	}
	if main.UserID == missingUserID || !main.MemoryAccess.Valid() {
		return nil, zero, ierr.ErrUnauthorized
	}
	if cfg.MemoryAPIKey == emptyText {
		return client, main.Identity, nil
	}
	client = api.New(cfg.Host, cfg.MemoryAPIKey, hc)
	other, e := client.MemoryIdentity(ctx, &dto.MemoryIdentityReq{})
	if e != nil {
		return nil, zero, e
	}
	if other.UserID != main.UserID || !other.MemoryAccess.Valid() {
		return nil, zero, Failure(accountMismatch)
	}
	return client, other.Identity, nil
}

func Failure(reason string) error {
	return &api.MemoryError{MemoryDiagnostic: &dto.MemoryDiagnostic{Reason: reason}}
}
