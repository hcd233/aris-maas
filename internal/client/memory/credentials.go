// Package memory runs the CLI's personal and project memory commands.
package memory

import (
	"context"
	"net/http"

	"github.com/hcd233/aris-maas/internal/client/api"
	"github.com/hcd233/aris-maas/internal/client/config"
	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/hcd233/aris-maas/internal/common/ierr"
	"github.com/hcd233/aris-maas/internal/common/memoryview"
	"github.com/hcd233/aris-maas/internal/dto"
)

func ResolveClient(ctx context.Context, cfg config.Config, hc *http.Client) (*api.Client, memoryview.Identity, error) {
	var zero memoryview.Identity
	if cfg.Host == constant.EmptyString || cfg.APIKey == constant.EmptyString {
		return nil, zero, Failure(constant.MemoryNotConfigured)
	}
	client := api.New(cfg.Host, cfg.APIKey, hc)
	main, e := client.MemoryIdentity(ctx, &dto.MemoryIdentityReq{})
	if e != nil {
		return nil, zero, e
	}
	if main.UserID == constant.MemoryMissingUserID {
		return nil, zero, ierr.ErrUnauthorized
	}
	if cfg.MemoryAPIKey == constant.EmptyString {
		return client, main.Identity, nil
	}
	client = api.New(cfg.Host, cfg.MemoryAPIKey, hc)
	other, e := client.MemoryIdentity(ctx, &dto.MemoryIdentityReq{})
	if e != nil {
		return nil, zero, e
	}
	if other.UserID != main.UserID {
		return nil, zero, Failure(constant.MemoryAccountMismatch)
	}
	return client, other.Identity, nil
}

func Failure(reason string) error {
	return &api.MemoryError{MemoryDiagnostic: &dto.MemoryDiagnostic{Reason: reason}}
}
