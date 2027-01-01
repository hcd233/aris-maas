package memory

import (
	"bufio"
	"context"
	"errors"
	"io"
	"os"
	"strings"

	"github.com/hcd233/aris-maas/internal/client/api"
	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/hcd233/aris-maas/internal/common/enum"
	m "github.com/hcd233/aris-maas/internal/common/memoryview"
	rules "github.com/hcd233/aris-maas/internal/domain/memory"
	"github.com/hcd233/aris-maas/internal/dto"
)

type WriteOptions struct {
	Options
	Title, Description, Text, NewName                     string
	HasTitle, HasDescription, HasText, HasName, HasStatus bool
	Interactive, Yes, DryRun                              bool
	TextInput                                             io.Reader
}

func (o WriteOptions) isDestructive() bool {
	return o.Action == actionDelete || o.Action == actionClear
}

func Write(ctx context.Context, o WriteOptions, out io.Writer) error {
	return ExecuteWrite(ctx, o, nil, out)
}

// 先检查本地参数，再读管道、申请终端或请求凭据。
func (o *WriteOptions) prepare() error {
	if o.Group == projectGroup {
		o.Project = o.Argument
	}
	o.Project = strings.TrimSpace(o.Project)
	if o.Group != preferenceGroup && o.Project == emptyText {
		return Failure(projectRequired)
	}
	create := o.Action == actionPublish || o.Action == actionCreate
	if !create && (!o.HasVersion || o.Version < unsetVersion || o.Version == unsetVersion && o.Action != actionSet) {
		return Failure(versionRequired)
	}
	if o.Action == actionPublish {
		switch enum.MemoryKind(o.Kind) {
		case enum.MemoryKnowledge, enum.MemoryExperience, enum.MemoryTask:
		default:
			return Failure(invalidKind)
		}
	}
	if o.isDestructive() && !o.Yes && !o.DryRun && !o.Interactive {
		return Failure(confirmationRequired)
	}
	if o.Interactive {
		if o.Yes || o.DryRun || o.JSON {
			return Failure(conflictingInput)
		}
		return nil
	}
	if o.TextInput != nil {
		if o.Action == actionPublish &&
			(strings.TrimSpace(o.Title) == emptyText || strings.TrimSpace(o.Description) == emptyText) {
			return Failure(invalidText)
		}
		data, err := io.ReadAll(io.LimitReader(o.TextInput, stdinLimit+overflowByte))
		if err != nil || len(data) > stdinLimit {
			return Failure(invalidText)
		}
		o.Text, o.HasText = string(data), true
	}
	return o.validateFields()
}

func (o *WriteOptions) validateFields() error {
	switch o.Group + separator + o.Action {
	case projectCreate:
		project, err := rules.NormalizeProject(o.Project, o.Description)
		if err != nil {
			return Failure(invalidProject)
		}
		o.Project, o.Description = project.Name, project.Description
	case projectUpdate:
		if !o.HasName && !o.HasDescription {
			return Failure(emptyPatch)
		}
	case memoryPublish:
		text, err := rules.NormalizeText(m.Text{Title: o.Title, Description: o.Description, Body: o.Text})
		if err != nil {
			return Failure(invalidText)
		}
		o.Title, o.Description, o.Text = text.Title, text.Description, text.Body
	case memoryUpdate:
		if !o.HasTitle && !o.HasDescription && !o.HasText && !o.HasStatus {
			return Failure(emptyPatch)
		}
		if o.HasText && strings.TrimSpace(o.Text) == emptyText {
			return Failure(invalidText)
		}
	case preferenceSet:
		if _, err := rules.NormalizePreference(o.Text); err != nil {
			return Failure(invalidPreference)
		}
	}
	return nil
}

func ExecuteWrite(ctx context.Context, o WriteOptions, tty io.ReadWriter, out io.Writer) (err error) {
	if err := o.prepare(); err != nil {
		return err
	}
	if o.Interactive && tty == nil {
		file, e := os.OpenFile(constant.ArisClientDevTTYPath, os.O_RDWR, existingFileMode)
		if e != nil {
			return Failure(terminalRequired)
		}
		defer func() { err = errors.Join(err, file.Close()) }()
		tty = file
	}
	s, e := Connect(ctx, o.Options)
	if e != nil {
		return e
	}
	var in *bufio.Reader
	if o.Interactive {
		in = bufio.NewReader(tty)
	}
	if o.Interactive && !o.isDestructive() {
		if err := o.input(in, tty); err != nil {
			return err
		}
		if err := o.validateFields(); err != nil {
			return err
		}
	}
	var pending Pending
	if o.Action == actionPublish || o.Action == actionCreate {
		var receipt *dto.MemoryCreationRsp
		pending, receipt, e = s.recover(ctx, o)
		if e != nil {
			return e
		}
		if receipt != nil {
			return pending.finish(s, WriteResult(out, receipt, o.JSON))
		}
	}
	return o.confirmWrite(ctx, s, pending, in, tty, out)
}

func (o WriteOptions) confirmWrite(
	ctx context.Context, s Session, pending Pending, in *bufio.Reader, tty io.Writer, out io.Writer,
) error {
	var e error
	create := pending.RequestID != emptyText
	p := Preview{
		Host: s.Host, UserID: s.Identity.UserID, Project: o.Project,
		Action: o.Group + separator + o.Action, ID: o.Argument, Version: o.Version,
	}
	switch o.Group {
	case projectGroup:
		e = o.projectPreview(ctx, s.Client, &p)
	case preferenceGroup:
		e = o.preferencePreview(ctx, s.Client, &p)
	case memoryGroup:
		e = o.entryPreview(ctx, s.Client, &p)
	default:
		return Failure(invalidCommand)
	}
	if e != nil {
		return e
	}
	if o.DryRun {
		return writeDeletionPreview(out, p, o.JSON)
	}
	if pending.ProjectVersion != unsetVersion && pending.ProjectVersion != p.Version {
		if e := pending.clear(s); e != nil {
			return e
		}
		return Failure(versionConflict)
	}
	if in != nil {
		if e := confirm(ctx, in, tty, p); e != nil {
			return e
		}
	}
	if create {
		pending.ProjectVersion = p.Version
		if e := pending.save(s); e != nil {
			return e
		}
	}
	result, e := o.send(ctx, s.Client, p, pending.RequestID)
	if e == nil {
		e = WriteResult(out, result, o.JSON)
	}
	if create {
		// 输出失败仍需保留请求凭证，让重试只取回执。
		return pending.finish(s, e)
	}
	return e
}

func (o WriteOptions) projectPreview(ctx context.Context, c *api.Client, p *Preview) error {
	name, description := o.Project, o.Description
	if o.Action == actionCreate {
		return p.projectFields(name, description)
	}
	old, e := c.MemoryGetProject(ctx, &dto.MemoryGetProjectReq{Name: o.Project})
	if e != nil {
		return e
	}
	if old.Name != o.Project {
		return Failure(invalidResponse)
	}
	if old.Version != o.Version {
		return Failure(versionConflict)
	}
	p.Before = m.Text{Title: old.Name, Description: old.Description}
	if o.Action == actionDelete {
		return o.deletionQuota(ctx, c, p)
	}

	if o.HasName {
		name = o.NewName
	}
	if !o.HasDescription {
		description = old.Description
	}
	return p.projectFields(name, description)
}
func (p *Preview) projectFields(name, description string) error {
	v, e := rules.NormalizeProject(name, description)
	if e != nil {
		return Failure(invalidProject)
	}
	p.After = m.Text{Title: v.Name, Description: v.Description}
	return nil
}

func (o WriteOptions) deletionQuota(ctx context.Context, c *api.Client, p *Preview) error {
	q, e := c.MemoryQuota(ctx, &dto.MemoryQuotaReq{Project: o.Project})
	if e != nil {
		return e
	}
	if q.ProjectVersion != o.Version {
		return Failure(versionConflict)
	}
	p.Quota = q.Partitions
	return nil
}

func (o WriteOptions) preferencePreview(ctx context.Context, c *api.Client, p *Preview) error {
	old, e := c.MemoryGetPreference(ctx, &dto.MemoryGetPreferenceReq{})
	if e != nil {
		return e
	}
	if old.Version != o.Version {
		return Failure(versionConflict)
	}
	p.Before.Body = old.Body
	if o.Action == actionSet {
		p.After.Body, e = rules.NormalizePreference(o.Text)
		if e != nil {
			return Failure(invalidPreference)
		}
	}
	return nil
}

func (o WriteOptions) entryPreview(ctx context.Context, c *api.Client, p *Preview) error {
	q, e := c.MemoryQuota(ctx, &dto.MemoryQuotaReq{Project: o.Project})
	if e != nil {
		return e
	}
	p.Quota = q.Partitions
	var before *m.Text
	switch o.Action {
	case actionPublish:
		p.Version = q.ProjectVersion
		p.Kind = enum.MemoryKind(o.Kind)
		p.After = m.Text{Title: o.Title, Description: o.Description, Body: o.Text}
		if p.Kind == enum.MemoryTask {
			p.Status = enum.TaskActive
		}
	default:
		old, e := c.MemoryGet(ctx, &dto.MemoryGetReq{Project: o.Project, ID: o.Argument, ExpectedVersion: o.Version})
		if e != nil {
			return e
		}
		if old.ID != o.Argument || old.Project != o.Project {
			return Failure(invalidResponse)
		}
		if old.Version != o.Version {
			return Failure(versionConflict)
		}
		p.Kind, p.OldStatus, p.Before = old.Kind, old.Status, old.Text()
		if o.Action == actionDelete {
			return nil
		}
		before = &p.Before
		if e := o.applyEntryPatch(p); e != nil {
			return e
		}
	}
	p.After, e = rules.NormalizeText(p.After)
	if e != nil {
		return Failure(invalidText)
	}
	for _, part := range p.Quota {
		if part.Limit.Kind == p.Kind {
			_, e = rules.CheckQuota(p.Kind, part.Used, before, &p.After)
			if v, ok := errors.AsType[*m.QuotaViolation](e); ok {
				return &api.MemoryError{MemoryDiagnostic: &dto.MemoryDiagnostic{Reason: quotaExceeded, QuotaViolation: v}}
			}
			return e
		}
	}
	return Failure(invalidKind)
}

func (o WriteOptions) applyEntryPatch(p *Preview) error {
	p.After = p.Before
	p.Status = p.OldStatus
	if o.HasTitle {
		p.After.Title = o.Title
	}
	if o.HasDescription {
		p.After.Description = o.Description
	}
	if o.HasText {
		p.After.Body = o.Text
	}
	if o.HasStatus {
		p.Status = enum.TaskStatus(o.Status)
		if !rules.ValidTaskStatus(p.Kind, p.Status) {
			return Failure(invalidStatus)
		}
	}
	return nil
}

func (o WriteOptions) send(ctx context.Context, c *api.Client, p Preview, id string) (Result, error) {
	t := p.After
	switch p.Action {
	case projectCreate:
		body := &dto.MemoryCreateProjectReqBody{RequestID: id, Name: t.Title, Description: t.Description}
		return c.MemoryCreateProject(ctx, &dto.MemoryCreateProjectReq{Body: body})
	case projectUpdate:
		b := &dto.MemoryUpdateProjectReqBody{ExpectedVersion: o.Version}
		if o.HasName {
			b.NewName = &t.Title
		}
		if o.HasDescription {
			b.Description = &t.Description
		}
		return c.MemoryUpdateProject(ctx, &dto.MemoryUpdateProjectReq{Name: o.Project, Body: b})
	case projectDelete:
		return c.MemoryDeleteProject(ctx, &dto.MemoryDeleteProjectReq{Name: o.Project, ExpectedVersion: o.Version})
	case preferenceSet:
		body := &dto.MemoryPutPreferenceReqBody{Body: t.Body, ExpectedVersion: o.Version}
		return c.MemoryPutPreference(ctx, &dto.MemoryPutPreferenceReq{Body: body})
	case preferenceClear:
		return c.MemoryClearPreference(ctx, &dto.MemoryClearPreferenceReq{ExpectedVersion: o.Version})
	case memoryPublish:
		body := &dto.MemoryPublishReqBody{
			RequestID: id, ExpectedProjectVersion: p.Version, Kind: p.Kind,
			Title: t.Title, Description: t.Description, Body: t.Body,
		}
		return c.MemoryPublish(ctx, &dto.MemoryPublishReq{Project: o.Project, Body: body})
	case memoryUpdate:
		b := &dto.MemoryUpdateReqBody{ExpectedVersion: o.Version}
		if o.HasTitle {
			b.Title = &t.Title
		}
		if o.HasDescription {
			b.Description = &t.Description
		}
		if o.HasText {
			b.Body = &t.Body
		}
		if o.HasStatus {
			b.Status = &p.Status
		}
		return c.MemoryUpdate(ctx, &dto.MemoryUpdateReq{Project: o.Project, ID: o.Argument, Body: b})
	case memoryDelete:
		return c.MemoryDelete(ctx, &dto.MemoryDeleteReq{Project: o.Project, ID: o.Argument, ExpectedVersion: o.Version})
	}
	return nil, Failure(invalidCommand)
}
