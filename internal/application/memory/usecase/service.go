// Package usecase exposes the authorized memory store to the API.
package usecase

import (
	"github.com/hcd233/aris-mass/internal/application/memory/port"
	"github.com/hcd233/aris-mass/internal/domain/memory"
)

func NewService(store memory.Store) port.Service { return store }
