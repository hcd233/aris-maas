package memory

import (
	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/hcd233/aris-maas/internal/common/ierr"
	view "github.com/hcd233/aris-maas/internal/common/memoryview"
)

// CreationRecord 仅包含首次写入的标识和当前归属，不能包含正文。
type CreationRecord struct {
	Project string
	ID      string
	Version int64
	Deleted bool
}

func RequiredProject(name string) (string, error) {
	normalized, err := ProjectName(name)
	if err != nil {
		return "", Fail(ierr.ErrBadRequest, constant.MemoryProjectRequired)
	}
	return normalized, nil
}

func Fail(s *ierr.InternalError, reason string) error {
	return ierr.Wrap(s, &view.Failure{Reason: reason}, "memory")
}
