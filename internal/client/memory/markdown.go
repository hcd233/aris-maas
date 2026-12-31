package memory

import (
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/hcd233/aris-maas/internal/client/i18n"
	"github.com/hcd233/aris-maas/internal/client/ui"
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
	return markdown{lines: []string{titlePrefix + i18n.T(key), emptyText}}
}

func (d *markdown) field(key, value string) {
	if value != emptyText {
		d.add(fmt.Sprintf(fieldFormat, i18n.T(key), ui.Code(value)))
	}
}

func (d *markdown) stamp(version int64, updated time.Time) {
	d.field(msgVersion, strconv.FormatInt(version, decimalBase))
	if !updated.IsZero() {
		d.field(msgUpdatedAt, updated.Format(time.RFC3339Nano))
	}
}

func (d *markdown) page(empty bool, next *string) {
	if empty {
		d.add(i18n.T(msgEmpty))
	}
	if next != nil {
		d.add(emptyText)
		d.field(msgCursor, *next)
	}
}

// 正文保留换行。缩进成代码块，避免内嵌标题、围栏或终端控制序列改变预览结构。
func (d *markdown) body(heading, body string) {
	if body == emptyText {
		return
	}
	safe := strings.Map(func(r rune) rune {
		if (unicode.IsControl(r) || unicode.In(r, unicode.Cf, unicode.Zp, unicode.Zl)) && r != '\n' && r != '\t' {
			return skipRune
		}
		return r
	}, body)
	d.add(sectionPrefix+i18n.T(heading), emptyText, indent+strings.ReplaceAll(safe, lineFeed, lineFeed+indent))
}

func (d *markdown) entry(item memoryview.EntryMeta) {
	d.field(msgID, item.ID)
	d.field(msgKind, string(item.Kind))
	d.field(msgStatus, string(item.Status))
	d.field(msgTitle, item.Title)
	d.field(msgDescription, item.Description)
	d.stamp(item.Version, item.UpdatedAt)
}

func (d *markdown) quotas(parts []memoryview.Partition) {
	d.add(emptyText, i18n.T(msgQuotaTable), quotaRule)
	for _, p := range parts {
		d.add(fmt.Sprintf(
			quotaRow,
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
		d = heading(msgProjects)
		for _, p := range r.Items {
			d.add(sectionPrefix+ui.Code(p.Name), emptyText)
			d.field(msgDescription, p.Description)
			d.stamp(p.Version, p.UpdatedAt)
		}
		d.page(len(r.Items) == emptyCount, r.NextCursor)
	case *dto.MemoryGetProjectRsp:
		d = heading(msgProject)
		d.field(msgProject, r.Name)
		d.field(msgDescription, r.Description)
		d.stamp(r.Version, r.UpdatedAt)
	case *dto.MemoryGetPreferenceRsp:
		d = heading(msgPreference)
		d.stamp(r.Version, r.UpdatedAt)
		d.field(msgCharacters, fmt.Sprintf(ratioFormat, r.UsedChars, r.MaxChars))
		d.body(msgBody, r.Body)
	case *dto.MemoryQuotaRsp:
		d = heading(msgQuota)
		d.field(msgProjectVersion, strconv.FormatInt(r.ProjectVersion, decimalBase))
		d.quotas(r.Partitions)
	case *dto.MemoryListRsp:
		d = heading(msgMemories)
		d.field(msgProject, r.Project)
		for _, item := range r.Items {
			d.add(emptyText)
			d.entry(item)
		}
		d.page(len(r.Items) == emptyCount, r.NextCursor)
	case *dto.MemoryGetRsp:
		d = heading(msgMemory)
		d.field(msgProject, r.Project)
		d.entry(r.EntryMeta)
		d.body(msgBody, r.Body)
	case *dto.MemoryCreationRsp:
		d = heading(msgReceipt)
		d.field(msgID, r.ID)
		d.field(msgStatus, r.State)
		d.field(msgVersion, strconv.FormatInt(r.Version, decimalBase))
	case *dto.MemoryCreateProjectRsp:
		d = heading(msgCreated)
		d.field(msgProject, r.Name)
		d.stamp(r.Version, r.UpdatedAt)
	case *dto.MemoryUpdateProjectRsp:
		d = heading(msgUpdated)
		d.field(msgProject, r.Name)
		d.stamp(r.Version, r.UpdatedAt)
	case *dto.MemoryDeleteProjectRsp:
		d = heading(msgDeleted)
	case *dto.MemoryPublishRsp:
		d = heading(msgPublished)
		d.field(msgProject, r.Project)
		d.field(msgID, r.ID)
		d.stamp(r.Version, r.UpdatedAt)
	case *dto.MemoryUpdateRsp:
		d = heading(msgEdited)
		d.field(msgProject, r.Project)
		d.field(msgID, r.ID)
		d.stamp(r.Version, r.UpdatedAt)
	case *dto.MemoryDeleteRsp:
		d = heading(msgRemoved)
	case *dto.MemoryPutPreferenceRsp:
		d = heading(msgSet)
		d.stamp(r.Version, r.UpdatedAt)
	case *dto.MemoryClearPreferenceRsp:
		d = heading(msgCleared)
		d.stamp(r.Version, r.UpdatedAt)
	default:
		return markdown{}, Failure(invalidResponse)
	}
	return d, nil
}

func (d markdown) String() string {
	return strings.Join(d.lines, lineFeed)
}
