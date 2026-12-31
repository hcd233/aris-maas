package model

import (
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"

	"github.com/samber/lo"

	"github.com/hcd233/aris-mass/internal/client/api"
	"github.com/hcd233/aris-mass/internal/client/i18n"
	"github.com/hcd233/aris-mass/internal/client/ui"
	"github.com/hcd233/aris-mass/internal/common/constant"
	"github.com/hcd233/aris-mass/internal/common/ierr"
)

func (o *ExportOptions) resolveTarget() (Target, error) {
	if o.Interactive {
		selected := o.Target != emptyText || o.Protocol != unsetProtocol || len(o.Models)+len(o.Providers) != emptyLength
		if selected || o.Yes || o.DryRun {
			return nil, ierr.New(ierr.ErrValidation, i18n.T(msgExportConflict))
		}
		return nil, nil
	}
	if o.Target == emptyText || len(o.Models) == emptyLength {
		return nil, ierr.New(ierr.ErrValidation, i18n.T(msgExportRequired))
	}
	target, found := lo.Find(Targets(), func(t Target) bool { return t.Key() == o.Target })
	if !found {
		return nil, ierr.New(ierr.ErrValidation, i18n.T(msgUnknownTarget))
	}
	if o.Protocol != unsetProtocol && !slices.Contains((Connection{key: o.Target}).protocols(), o.Protocol) {
		return nil, ierr.New(ierr.ErrValidation, i18n.T(msgUnsupportedProtocol))
	}
	// 这两个工具只写默认模型或固定档位，不能把超出的模型也报告为已导出。
	o.Models = lo.Uniq(o.Models)
	var limit int
	switch o.Target {
	case clientModelTargetCodex:
		limit = singleChoice
	case clientModelTargetClaudeCode:
		limit = len(constant.ClaudeTierOrder)
	}
	if limit > emptyLength && len(o.Models) > limit {
		return nil, ierr.Newf(
			ierr.ErrValidation,
			i18n.T(msgExportCapacity),
			target.Label(),
			limit,
		)
	}
	return target, nil
}

func connectionGroups(choices []Connection) [][]Connection {
	return lo.PartitionBy(choices, func(c Connection) string { return c.Path })
}

func (o ExportOptions) plan(target Target, home, host string, models []api.ClientModel) (ExportPlan, error) {
	byAlias := lo.KeyBy(models, func(m api.ClientModel) string { return m.Alias })
	plan := ExportPlan{Protocol: o.Protocol}
	for _, alias := range o.Models {
		m, ok := byAlias[alias]
		if !ok || alias == emptyText {
			aliases := strings.Join(slices.Sorted(maps.Keys(byAlias)), constant.CommaSpaceSeparator)
			return ExportPlan{}, ierr.Newf(ierr.ErrValidation, i18n.T(msgExportUnknownAlias), ui.Code(aliases))
		}
		plan.Models = append(plan.Models, m)
	}
	choices, err := InspectTarget(target, home, host)
	if err != nil {
		return ExportPlan{}, err
	}
	var matched int
	for _, group := range connectionGroups(choices) {
		c, explicit := lo.Find(group, func(c Connection) bool {
			return slices.Contains(o.Providers, c.Path+providerSeparator+c.ID)
		})
		switch {
		case explicit:
			matched++
		case len(group) == singleChoice && !group[firstIndex].requiresChoice:
			c = group[firstIndex]
		default:
			options := lo.Map(group, func(c Connection, _ int) string { return ui.Code(c.Path + providerSeparator + c.ID) })
			return ExportPlan{}, ierr.Newf(
				ierr.ErrValidation,
				i18n.T(msgExportChooseProvider),
				strings.Join(options, constant.CommaSpaceSeparator),
			)
		}
		if !o.DryRun && !o.Yes && c.Changes(plan.Models, plan.Protocol).NeedsReview() {
			return ExportPlan{}, ierr.New(ierr.ErrValidation, i18n.T(msgExportReview))
		}
		plan.Connections = append(plan.Connections, c)
	}
	if matched != len(o.Providers) {
		return ExportPlan{}, ierr.New(ierr.ErrValidation, i18n.T(msgExportUnknownProvider))
	}
	return plan, nil
}

type exportConnection struct {
	Path            string   `json:"path"`
	CredentialsPath string   `json:"credentialsPath,omitempty"`
	Provider        string   `json:"provider,omitempty"`
	Protocol        string   `json:"protocol"`
	Previous        string   `json:"previousProtocol,omitempty"`
	Affected        []string `json:"affected,omitempty"`
	Removed         []string `json:"removed,omitempty"`
}

type exportResult struct {
	Target      string             `json:"target"`
	Models      []string           `json:"models"`
	DryRun      bool               `json:"dryRun"`
	Connections []exportConnection `json:"connections"`
	Backups     []string           `json:"backups"`
}

func (o ExportOptions) writeResult(out io.Writer, plan ExportPlan, backups []string) error {
	result := exportResult{
		Target: o.Target, DryRun: o.DryRun, Backups: backups,
		Models: lo.Map(plan.Models, func(m api.ClientModel, _ int) string { return m.Alias }),
	}
	for _, c := range plan.Connections {
		change := c.Changes(plan.Models, plan.Protocol)
		entry := exportConnection{Path: c.Path, Protocol: change.Protocol, Affected: change.Affected, Removed: change.Removed}
		if c.key == clientModelTargetDSH {
			entry.CredentialsPath = dshCredentialsPath(c.Path)
		}
		if c.key != clientModelTargetClaudeCode {
			entry.Provider = c.ID
		}
		if change.switched {
			entry.Previous = c.Current
		}
		result.Connections = append(result.Connections, entry)
	}
	if o.JSON {
		return ui.JSONEncoder(out).Encode(result)
	}
	title := i18n.T(msgExportSuccess)
	if o.DryRun {
		title = i18n.T(msgExportPreview)
	}
	lines := []string{
		exportHeading + title + space + ui.Code(result.Target),
		emptyText,
		exportItem + i18n.T(msgColumnModel) + space + ui.Code(strings.Join(result.Models, constant.CommaSpaceSeparator)),
	}
	for _, c := range result.Connections {
		lines = append(lines, exportItem+i18n.T(msgConfigPrefix)+ui.Code(c.Path))
		if c.CredentialsPath != emptyText {
			lines = append(lines, exportItem+i18n.T(msgConfigPrefix)+ui.Code(c.CredentialsPath))
		}
		if c.Provider != emptyText {
			lines = append(lines, exportItem+i18n.T(msgProviderPrefix)+ui.Code(c.Provider))
		}
		protocol := ui.Code(c.Protocol)
		if c.Previous != emptyText {
			protocol = ui.Code(c.Previous) + protocolArrow + protocol
		}
		lines = append(lines, exportItem+i18n.T(msgProtocolPrefix)+protocol)
		if len(c.Affected) != emptyLength {
			affected := strings.Join(c.Affected, constant.CommaSpaceSeparator)
			lines = append(lines, exportItem+i18n.T(msgExportAffected)+ui.Code(affected))
		}
		if len(c.Removed) != emptyLength {
			removed := strings.Join(c.Removed, constant.CommaSpaceSeparator)
			lines = append(lines, exportItem+i18n.T(msgExportRemoved)+ui.Code(removed))
		}
	}
	for _, path := range backups {
		lines = append(lines, exportItem+i18n.T(msgBackupPrefix)+ui.Code(path))
	}
	_, err := fmt.Fprintln(out, strings.Join(lines, clientModelLF))
	return err
}
