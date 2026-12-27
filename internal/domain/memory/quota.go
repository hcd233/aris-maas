package memory

import (
	"github.com/hcd233/aris-mass/internal/common/enum"
	"github.com/hcd233/aris-mass/internal/common/ierr"
	view "github.com/hcd233/aris-mass/internal/common/memoryview"
)

func Limits() []view.Limit {
	return []view.Limit{
		{Kind: enum.MemoryKnowledge, Usage: view.Usage{Count: knowledgeCount, Chars: standardTotalChars}, PerItem: knowledgeItemChars},
		{Kind: enum.MemoryTask, Usage: view.Usage{Count: taskCount, Chars: standardTotalChars}, PerItem: taskItemChars},
		{Kind: enum.MemoryExperience, Usage: view.Usage{Count: experienceCount, Chars: experienceTotalChars}, PerItem: experienceItemChars},
	}
}

type quotaDimension struct {
	dim                string
	used, total, limit int
}

func CheckQuota(kind enum.MemoryKind, u view.Usage, before, after *view.Text) (view.Usage, error) {
	for _, l := range Limits() {
		if kind != l.Kind {
			continue
		}
		next := u
		if before != nil {
			next.Count--
			next.Chars -= before.Chars()
		}
		if after != nil {
			next.Count++
			next.Chars += after.Chars()
		}
		item := 0
		if after != nil {
			item = after.Chars()
		}
		for _, c := range []quotaDimension{
			{itemDimension, 0, item, l.PerItem}, {countDimension, u.Count, next.Count, l.Count}, {totalDimension, u.Chars, next.Chars, l.Chars},
		} {
			if c.total > c.limit {
				return u, ierr.Wrap(ierr.ErrQuotaExceeded, &view.QuotaViolation{Kind: kind, Dimension: c.dim, Used: c.used, Delta: c.total - c.used, Limit: c.limit, Remaining: c.limit - c.used, OverBy: c.total - c.limit}, "quota_exceeded")
			}
		}
		return next, nil
	}
	return u, ierr.New(ierr.ErrBadRequest, "invalid kind")
}
