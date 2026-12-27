package memory

import (
	"github.com/hcd233/aris-mass/internal/common/ierr"
	view "github.com/hcd233/aris-mass/internal/common/memoryview"
)

func Fail(s *ierr.InternalError, reason string) error {
	return ierr.Wrap(s, &view.Failure{Reason: reason}, "memory")
}
