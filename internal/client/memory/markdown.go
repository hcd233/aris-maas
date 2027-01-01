package memory

import (
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/hcd233/aris-maas/internal/client/i18n"
	"github.com/hcd233/aris-maas/internal/client/ui"
	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/hcd233/aris-maas/internal/common/memoryview"
	"github.com/hcd233/aris-maas/internal/dto"
)

type markdown struct {
	lines []string
}

func (d *markdown) add(lines ...string) {
	d.lines = append(d.lines, lines...)
}

func heading(key string) markdown {
	return markdown{lines: []string{constant.MemoryTitlePrefix + i18n.T(key), constant.EmptyString}}
}

func (d *markdown) field(key, value string) {
	if value != constant.EmptyString {
		d.add(fmt.Sprintf(constant.MemoryFieldFormat, i18n.T(key), ui.Code(value)))
	}
}

func (d *markdown) stamp(version int64, updated time.Time) {
	d.field(constant.MemoryMsgVersion, strconv.FormatInt(version, constant.DecimalBase))
	if !updated.IsZero() {
		d.field(constant.MemoryMsgUpdatedAt, updated.Format(time.RFC3339Nano))
	}
}

func (d *markdown) page(empty bool, next *string) {
	if empty {
		d.add(i18n.T(constant.MemoryMsgEmpty))
	}
	if next != nil {
		d.add(constant.EmptyString)
		d.field(constant.MemoryMsgCursor, *next)
	}
}

// 正文保留换行。缩进成代码块，避免内嵌标题、围栏或终端控制序列改变预览结构。
func (d *markdown) body(heading, body string) {
	if body == constant.EmptyString {
		return
	}
	safe := strings.Map(func(r rune) rune {
		if (unicode.IsControl(r) || unicode.In(r, unicode.Cf, unicode.Zp, unicode.Zl)) && r != '\n' && r != '\t' {
			return constant.MemorySkipRune
		}
		return r
	}, body)
	d.add(
		constant.MemorySectionPrefix+i18n.T(heading),
		constant.EmptyString,
		constant.MemoryIndent+strings.ReplaceAll(safe, constant.NewlineLF, constant.NewlineLF+constant.MemoryIndent),
	)
}

func (d *markdown) entry(item memoryview.EntryMeta) {
	d.field(constant.MemoryMsgID, item.ID)
	d.field(constant.MemoryMsgKind, string(item.Kind))
	d.field(constant.MemoryMsgStatus, string(item.Status))
	d.field(constant.MemoryMsgTitle, item.Title)
	d.field(constant.MemoryMsgDescription, item.Description)
	d.stamp(item.Version, item.UpdatedAt)
}

func (d *markdown) quotas(parts []memoryview.Partition) {
	d.add(constant.EmptyString, i18n.T(constant.MemoryMsgQuotaTable), constant.MemoryQuotaRule)
	for _, p := range parts {
		d.add(fmt.Sprintf(
			constant.MemoryQuotaRow,
			ui.Code(string(p.Limit.Kind)),
			p.Used.Count,
			p.Limit.Count,
			p.Remaining.Count,
			p.Limit.PerItem,
		))
	}
}

func resultMarkdown(result Result) (markdown, error) {
	var d markdown
	switch r := result.(type) {
	case *dto.MemoryListProjectsRsp:
		d = heading(constant.MemoryMsgProjects)
		for _, p := range r.Items {
			d.add(constant.MemorySectionPrefix+ui.Code(p.Name), constant.EmptyString)
			d.field(constant.MemoryMsgDescription, p.Description)
			d.stamp(p.Version, p.UpdatedAt)
		}
		d.page(len(r.Items) == constant.MemoryEmptyCount, r.NextCursor)
	case *dto.MemoryGetProjectRsp:
		d = heading(constant.MemoryMsgProject)
		d.field(constant.MemoryMsgProject, r.Name)
		d.field(constant.MemoryMsgDescription, r.Description)
		d.stamp(r.Version, r.UpdatedAt)
	case *dto.MemoryGetPreferenceRsp:
		d = heading(constant.MemoryMsgPreference)
		d.stamp(r.Version, r.UpdatedAt)
		d.field(constant.MemoryMsgCharacters, fmt.Sprintf(constant.MemoryRatioFormat, r.UsedChars, r.MaxChars))
		d.body(constant.MemoryMsgBody, r.Body)
	case *dto.MemoryQuotaRsp:
		d = heading(constant.MemoryMsgQuota)
		d.field(constant.MemoryMsgProjectVersion, strconv.FormatInt(r.ProjectVersion, constant.DecimalBase))
		d.quotas(r.Partitions)
	case *dto.MemoryListRsp:
		d = heading(constant.MemoryMsgMemories)
		d.field(constant.MemoryMsgProject, r.Project)
		for _, item := range r.Items {
			d.add(constant.EmptyString)
			d.entry(item)
		}
		d.page(len(r.Items) == constant.MemoryEmptyCount, r.NextCursor)
	case *dto.MemoryGetRsp:
		d = heading(constant.MemoryMsgMemory)
		d.field(constant.MemoryMsgProject, r.Project)
		d.entry(r.EntryMeta)
		d.body(constant.MemoryMsgBody, r.Body)
	case *dto.MemoryCreationRsp:
		d = heading(constant.MemoryMsgReceipt)
		d.field(constant.MemoryMsgID, r.ID)
		d.field(constant.MemoryMsgStatus, string(r.State))
		d.field(constant.MemoryMsgVersion, strconv.FormatInt(r.Version, constant.DecimalBase))
	case *dto.MemoryCreateProjectRsp:
		d = heading(constant.MemoryMsgCreated)
		d.field(constant.MemoryMsgProject, r.Name)
		d.stamp(r.Version, r.UpdatedAt)
	case *dto.MemoryUpdateProjectRsp:
		d = heading(constant.MemoryMsgUpdated)
		d.field(constant.MemoryMsgProject, r.Name)
		d.stamp(r.Version, r.UpdatedAt)
	case *dto.MemoryDeleteProjectRsp:
		d = heading(constant.MemoryMsgDeleted)
	case *dto.MemoryPublishRsp:
		d = heading(constant.MemoryMsgPublished)
		d.field(constant.MemoryMsgProject, r.Project)
		d.field(constant.MemoryMsgID, r.ID)
		d.stamp(r.Version, r.UpdatedAt)
	case *dto.MemoryUpdateRsp:
		d = heading(constant.MemoryMsgEdited)
		d.field(constant.MemoryMsgProject, r.Project)
		d.field(constant.MemoryMsgID, r.ID)
		d.stamp(r.Version, r.UpdatedAt)
	case *dto.MemoryDeleteRsp:
		d = heading(constant.MemoryMsgRemoved)
	case *dto.MemoryPutPreferenceRsp:
		d = heading(constant.MemoryMsgSet)
		d.stamp(r.Version, r.UpdatedAt)
	case *dto.MemoryClearPreferenceRsp:
		d = heading(constant.MemoryMsgCleared)
		d.stamp(r.Version, r.UpdatedAt)
	default:
		return markdown{}, Failure(constant.MemoryInvalidResponse)
	}
	return d, nil
}

func (d markdown) String() string {
	return strings.Join(d.lines, constant.NewlineLF)
}
