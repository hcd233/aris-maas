package memory

import (
	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/hcd233/aris-maas/internal/common/enum"
	"github.com/hcd233/aris-maas/internal/common/ierr"
	view "github.com/hcd233/aris-maas/internal/common/memoryview"
)

func Limits() []view.Limit {
	return []view.Limit{
		{Kind: enum.MemoryKnowledge, Usage: view.Usage{Count: constant.MemoryKnowledgeCount}, PerItem: constant.MemoryKnowledgeItemChars},
		{Kind: enum.MemoryTask, Usage: view.Usage{Count: constant.MemoryTaskCount}, PerItem: constant.MemoryTaskItemChars},
		{Kind: enum.MemoryExperience, Usage: view.Usage{Count: constant.MemoryExperienceCount}, PerItem: constant.MemoryExperienceItemChars},
	}
}

type quotaDimension struct {
	dim                string
	used, total, limit int
}

func CheckQuota(kind enum.MemoryKind, u view.Usage, before, after *view.Text) (view.Usage, error) {
	for _, limit := range Limits() {
		if kind != limit.Kind {
			continue
		}
		next := u
		if before != nil {
			next.Count--
		}
		if after != nil {
			next.Count++
		}
		item := 0
		if after != nil {
			item = after.Chars()
		}
		for _, c := range []quotaDimension{
			{constant.MemoryItemDimension, 0, item, limit.PerItem},
			{constant.MemoryCountDimension, u.Count, next.Count, limit.Count},
		} {
			if c.total > c.limit {
				violation := &view.QuotaViolation{
					Kind: kind, Dimension: c.dim,
					Used: c.used, Delta: c.total - c.used,
					Limit: c.limit, Remaining: c.limit - c.used, OverBy: c.total - c.limit,
				}
				return u, ierr.Wrap(ierr.ErrQuotaExceeded, violation, "quota_exceeded")
			}
		}
		return next, nil
	}
	return u, ierr.New(ierr.ErrBadRequest, "invalid kind")
}
