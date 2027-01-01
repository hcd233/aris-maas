package model

import (
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"

	"github.com/samber/lo"

	"github.com/hcd233/aris-maas/internal/client/api"
	"github.com/hcd233/aris-maas/internal/client/i18n"
	"github.com/hcd233/aris-maas/internal/client/ui"
	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/hcd233/aris-maas/internal/common/ierr"
)

func (o *ExportOptions) resolveTarget() (Target, error) {
	if o.Interactive {
		selected := o.Target != constant.EmptyString || o.Protocol != constant.ClientModelUnsetProtocol || len(o.Models)+len(o.Providers) != constant.ClientEmptyLength
		if selected || o.Yes || o.DryRun {
			return nil, ierr.New(ierr.ErrValidation, i18n.T(constant.ModelMsgExportConflict))
		}
		return nil, nil
	}
	if o.Target == constant.EmptyString || len(o.Models) == constant.ClientEmptyLength {
		return nil, ierr.New(ierr.ErrValidation, i18n.T(constant.ModelMsgExportRequired))
	}
	target, found := lo.Find(Targets(), func(t Target) bool { return t.Key() == o.Target })
	if !found {
		return nil, ierr.New(ierr.ErrValidation, i18n.T(constant.ModelMsgUnknownTarget))
	}
	if o.Protocol != constant.ClientModelUnsetProtocol && !slices.Contains((Connection{key: o.Target}).protocols(), o.Protocol) {
		return nil, ierr.New(ierr.ErrValidation, i18n.T(constant.ModelMsgUnsupportedProtocol))
	}
	// 这两个工具只写默认模型或固定档位，不能把超出的模型也报告为已导出。
	o.Models = lo.Uniq(o.Models)
	var limit int
	switch o.Target {
	case constant.ClientModelTargetCodex:
		limit = constant.ClientModelSingleChoice
	case constant.ClientModelTargetClaudeCode:
		limit = len(constant.ClaudeTierOrder)
	}
	if limit > constant.ClientEmptyLength && len(o.Models) > limit {
		return nil, ierr.Newf(
			ierr.ErrValidation,
			i18n.T(constant.ModelMsgExportCapacity),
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
		if !ok || alias == constant.EmptyString {
			aliases := strings.Join(slices.Sorted(maps.Keys(byAlias)), constant.CommaSpaceSeparator)
			return ExportPlan{}, ierr.Newf(ierr.ErrValidation, i18n.T(constant.ModelMsgExportUnknownAlias), ui.Code(aliases))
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
			return slices.Contains(o.Providers, c.Path+constant.ClientModelProviderSeparator+c.ID)
		})
		switch {
		case explicit:
			matched++
		case len(group) == constant.ClientModelSingleChoice && !group[constant.ClientFirstIndex].requiresChoice:
			c = group[constant.ClientFirstIndex]
		default:
			options := lo.Map(group, func(c Connection, _ int) string {
				return ui.Code(c.Path + constant.ClientModelProviderSeparator + c.ID)
			})
			return ExportPlan{}, ierr.Newf(
				ierr.ErrValidation,
				i18n.T(constant.ModelMsgExportChooseProvider),
				strings.Join(options, constant.CommaSpaceSeparator),
			)
		}
		if !o.DryRun && !o.Yes && c.Changes(plan.Models, plan.Protocol).NeedsReview() {
			return ExportPlan{}, ierr.New(ierr.ErrValidation, i18n.T(constant.ModelMsgExportReview))
		}
		plan.Connections = append(plan.Connections, c)
	}
	if matched != len(o.Providers) {
		return ExportPlan{}, ierr.New(ierr.ErrValidation, i18n.T(constant.ModelMsgExportUnknownProvider))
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
		if c.key == constant.ClientModelTargetDSH {
			entry.CredentialsPath = dshCredentialsPath(c.Path)
		}
		if c.key != constant.ClientModelTargetClaudeCode {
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
	title := i18n.T(constant.ModelMsgExportSuccess)
	if o.DryRun {
		title = i18n.T(constant.ModelMsgExportPreview)
	}
	lines := []string{
		constant.ClientModelExportHeading + title + constant.ClientSpace + ui.Code(result.Target),
		constant.EmptyString,
		constant.ClientModelExportItem + i18n.T(constant.ModelMsgColumnModel) + constant.ClientSpace + ui.Code(strings.Join(result.Models, constant.CommaSpaceSeparator)),
	}
	for _, c := range result.Connections {
		lines = append(lines, constant.ClientModelExportItem+i18n.T(constant.ModelMsgConfigPrefix)+ui.Code(c.Path))
		if c.CredentialsPath != constant.EmptyString {
			lines = append(lines, constant.ClientModelExportItem+i18n.T(constant.ModelMsgConfigPrefix)+ui.Code(c.CredentialsPath))
		}
		if c.Provider != constant.EmptyString {
			lines = append(lines, constant.ClientModelExportItem+i18n.T(constant.ModelMsgProviderPrefix)+ui.Code(c.Provider))
		}
		protocol := ui.Code(c.Protocol)
		if c.Previous != constant.EmptyString {
			protocol = ui.Code(c.Previous) + constant.ClientModelProtocolArrow + protocol
		}
		lines = append(lines, constant.ClientModelExportItem+i18n.T(constant.ModelMsgProtocolPrefix)+protocol)
		if len(c.Affected) != constant.ClientEmptyLength {
			affected := strings.Join(c.Affected, constant.CommaSpaceSeparator)
			lines = append(lines, constant.ClientModelExportItem+i18n.T(constant.ModelMsgExportAffected)+ui.Code(affected))
		}
		if len(c.Removed) != constant.ClientEmptyLength {
			removed := strings.Join(c.Removed, constant.CommaSpaceSeparator)
			lines = append(lines, constant.ClientModelExportItem+i18n.T(constant.ModelMsgExportRemoved)+ui.Code(removed))
		}
	}
	for _, path := range backups {
		lines = append(lines, constant.ClientModelExportItem+i18n.T(constant.ModelMsgBackupPrefix)+ui.Code(path))
	}
	_, err := fmt.Fprintln(out, strings.Join(lines, constant.NewlineLF))
	return err
}
