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
	return o.Action == constant.MemoryActionDelete || o.Action == constant.MemoryActionClear
}

func Write(ctx context.Context, o WriteOptions, out io.Writer) error {
	return ExecuteWrite(ctx, o, nil, out)
}

// 先检查本地参数，再读管道、申请终端或请求凭据。
func (o *WriteOptions) prepare() error {
	if o.Group == constant.CLIProjectGroup {
		o.Project = o.Argument
	}
	o.Project = strings.TrimSpace(o.Project)
	if o.Group != constant.CLIPreferenceGroup && o.Project == constant.EmptyString {
		return Failure(constant.MemoryProjectRequired)
	}
	create := o.Action == constant.MemoryActionPublish || o.Action == constant.MemoryActionCreate
	if !create && (!o.HasVersion || o.Version < constant.MemoryUnsetVersion || o.Version == constant.MemoryUnsetVersion && o.Action != constant.MemoryActionSet) {
		return Failure(constant.MemoryVersionRequired)
	}
	if o.Action == constant.MemoryActionPublish {
		switch enum.MemoryKind(o.Kind) {
		case enum.MemoryKnowledge, enum.MemoryExperience, enum.MemoryTask:
		default:
			return Failure(constant.MemoryInvalidKind)
		}
	}
	if o.isDestructive() && !o.Yes && !o.DryRun && !o.Interactive {
		return Failure(constant.MemoryConfirmationRequired)
	}
	if o.Interactive {
		if o.Yes || o.DryRun || o.JSON {
			return Failure(constant.MemoryConflictingInput)
		}
		return nil
	}
	if o.TextInput != nil {
		if o.Action == constant.MemoryActionPublish &&
			(strings.TrimSpace(o.Title) == constant.EmptyString || strings.TrimSpace(o.Description) == constant.EmptyString) {
			return Failure(constant.MemoryInvalidText)
		}
		data, err := io.ReadAll(io.LimitReader(o.TextInput, constant.MemoryStdinLimit+constant.MemoryOverflowByte))
		if err != nil || len(data) > constant.MemoryStdinLimit {
			return Failure(constant.MemoryInvalidText)
		}
		o.Text, o.HasText = string(data), true
	}
	return o.validateFields()
}

func (o *WriteOptions) validateFields() error {
	switch o.Group + constant.MemorySeparator + o.Action {
	case constant.MemoryProjectCreate:
		project, err := rules.NormalizeProject(o.Project, o.Description)
		if err != nil {
			return Failure(constant.MemoryInvalidProject)
		}
		o.Project, o.Description = project.Name, project.Description
	case constant.MemoryProjectUpdate:
		if !o.HasName && !o.HasDescription {
			return Failure(constant.MemoryEmptyPatch)
		}
	case constant.MemoryPublish:
		text, err := rules.NormalizeText(m.Text{Title: o.Title, Description: o.Description, Body: o.Text})
		if err != nil {
			return Failure(constant.MemoryInvalidText)
		}
		o.Title, o.Description, o.Text = text.Title, text.Description, text.Body
	case constant.MemoryUpdate:
		if !o.HasTitle && !o.HasDescription && !o.HasText && !o.HasStatus {
			return Failure(constant.MemoryEmptyPatch)
		}
		if o.HasText && strings.TrimSpace(o.Text) == constant.EmptyString {
			return Failure(constant.MemoryInvalidText)
		}
	case constant.MemoryPreferenceSet:
		if _, err := rules.NormalizePreference(o.Text); err != nil {
			return Failure(constant.MemoryInvalidPreference)
		}
	}
	return nil
}

func ExecuteWrite(ctx context.Context, o WriteOptions, tty io.ReadWriter, out io.Writer) (err error) {
	if err := o.prepare(); err != nil {
		return err
	}
	if o.Interactive && tty == nil {
		file, e := os.OpenFile(constant.ArisClientDevTTYPath, os.O_RDWR, constant.ClientExistingFileMode)
		if e != nil {
			return Failure(constant.MemoryTerminalRequired)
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
	if o.Action == constant.MemoryActionPublish || o.Action == constant.MemoryActionCreate {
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
	create := pending.RequestID != constant.EmptyString
	p := Preview{
		Host: s.Host, UserID: s.Identity.UserID, Project: o.Project,
		Action: o.Group + constant.MemorySeparator + o.Action, ID: o.Argument, Version: o.Version,
	}
	switch o.Group {
	case constant.CLIProjectGroup:
		e = o.projectPreview(ctx, s.Client, &p)
	case constant.CLIPreferenceGroup:
		e = o.preferencePreview(ctx, s.Client, &p)
	case constant.CLIMemoryGroup:
		e = o.entryPreview(ctx, s.Client, &p)
	default:
		return Failure(constant.MemoryInvalidCommand)
	}
	if e != nil {
		return e
	}
	if o.DryRun {
		return writeDeletionPreview(out, p, o.JSON)
	}
	if pending.ProjectVersion != constant.MemoryUnsetVersion && pending.ProjectVersion != p.Version {
		if e := pending.clear(s); e != nil {
			return e
		}
		return Failure(constant.MemoryVersionConflict)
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
	if o.Action == constant.MemoryActionCreate {
		return p.projectFields(name, description)
	}
	old, e := c.MemoryGetProject(ctx, &dto.MemoryGetProjectReq{Name: o.Project})
	if e != nil {
		return e
	}
	if old.Name != o.Project {
		return Failure(constant.MemoryInvalidResponse)
	}
	if old.Version != o.Version {
		return Failure(constant.MemoryVersionConflict)
	}
	p.Before = m.Text{Title: old.Name, Description: old.Description}
	if o.Action == constant.MemoryActionDelete {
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
		return Failure(constant.MemoryInvalidProject)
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
		return Failure(constant.MemoryVersionConflict)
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
		return Failure(constant.MemoryVersionConflict)
	}
	p.Before.Body = old.Body
	if o.Action == constant.MemoryActionSet {
		p.After.Body, e = rules.NormalizePreference(o.Text)
		if e != nil {
			return Failure(constant.MemoryInvalidPreference)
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
	case constant.MemoryActionPublish:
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
			return Failure(constant.MemoryInvalidResponse)
		}
		if old.Version != o.Version {
			return Failure(constant.MemoryVersionConflict)
		}
		p.Kind, p.OldStatus, p.Before = old.Kind, old.Status, old.Text()
		if o.Action == constant.MemoryActionDelete {
			return nil
		}
		before = &p.Before
		if e := o.applyEntryPatch(p); e != nil {
			return e
		}
	}
	p.After, e = rules.NormalizeText(p.After)
	if e != nil {
		return Failure(constant.MemoryInvalidText)
	}
	for _, part := range p.Quota {
		if part.Limit.Kind == p.Kind {
			_, e = rules.CheckQuota(p.Kind, part.Used, before, &p.After)
			if v, ok := errors.AsType[*m.QuotaViolation](e); ok {
				return &api.MemoryError{MemoryDiagnostic: &dto.MemoryDiagnostic{Reason: constant.MemoryQuotaExceeded, QuotaViolation: v}}
			}
			return e
		}
	}
	return Failure(constant.MemoryInvalidKind)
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
			return Failure(constant.MemoryInvalidStatus)
		}
	}
	return nil
}

func (o WriteOptions) send(ctx context.Context, c *api.Client, p Preview, id string) (Result, error) {
	t := p.After
	switch p.Action {
	case constant.MemoryProjectCreate:
		body := &dto.MemoryCreateProjectReqBody{RequestID: id, Name: t.Title, Description: t.Description}
		return c.MemoryCreateProject(ctx, &dto.MemoryCreateProjectReq{Body: body})
	case constant.MemoryProjectUpdate:
		b := &dto.MemoryUpdateProjectReqBody{ExpectedVersion: o.Version}
		if o.HasName {
			b.NewName = &t.Title
		}
		if o.HasDescription {
			b.Description = &t.Description
		}
		return c.MemoryUpdateProject(ctx, &dto.MemoryUpdateProjectReq{Name: o.Project, Body: b})
	case constant.MemoryProjectDelete:
		return c.MemoryDeleteProject(ctx, &dto.MemoryDeleteProjectReq{Name: o.Project, ExpectedVersion: o.Version})
	case constant.MemoryPreferenceSet:
		body := &dto.MemoryPutPreferenceReqBody{Body: t.Body, ExpectedVersion: o.Version}
		return c.MemoryPutPreference(ctx, &dto.MemoryPutPreferenceReq{Body: body})
	case constant.MemoryPreferenceClear:
		return c.MemoryClearPreference(ctx, &dto.MemoryClearPreferenceReq{ExpectedVersion: o.Version})
	case constant.MemoryPublish:
		body := &dto.MemoryPublishReqBody{
			RequestID: id, ExpectedProjectVersion: p.Version, Kind: p.Kind,
			Title: t.Title, Description: t.Description, Body: t.Body,
		}
		return c.MemoryPublish(ctx, &dto.MemoryPublishReq{Project: o.Project, Body: body})
	case constant.MemoryUpdate:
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
	case constant.MemoryDelete:
		return c.MemoryDelete(ctx, &dto.MemoryDeleteReq{Project: o.Project, ID: o.Argument, ExpectedVersion: o.Version})
	}
	return nil, Failure(constant.MemoryInvalidCommand)
}
