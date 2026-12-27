// Package port defines the memory operations and inputs exposed to handlers.
package port

import m "github.com/hcd233/aris-mass/internal/domain/memory"

type Service interface{ m.Store }
