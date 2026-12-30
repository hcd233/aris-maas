package memory

import (
	"bufio"
	"context"
	"errors"
	"io"
	"os"
	"strings"

	"github.com/hcd233/aris-mass/internal/client/api"
	"github.com/hcd233/aris-mass/internal/common/constant"
	"github.com/hcd233/aris-mass/internal/common/enum"
	m "github.com/hcd233/aris-mass/internal/common/memoryview"
	rules "github.com/hcd233/aris-mass/internal/domain/memory"
	"github.com/hcd233/aris-mass/internal/dto"
)

type WriteOptions struct {
	Options
	Title, Description, Text, NewName                                       string
	HasTitle, HasDescription, HasText, HasName, HasStatus, Interactive, Yes bool
}

func (o WriteOptions) needsTerminal() bool {
	destructive := o.Action == actionDelete || o.Action == actionClear
	return o.Interactive || (destructive && !o.Yes)
}

func Write(ctx context.Context, o WriteOptions, out io.Writer) (err error) {
	if !o.needsTerminal() {
		return ExecuteWrite(ctx, o, nil, out)
	}
	tty, e := os.OpenFile(constant.ArisClientDevTTYPath, os.O_RDWR, existingFileMode)
	if e != nil {
		return Failure(terminalRequired)
	}
	defer func() { err = errors.Join(err, tty.Close()) }()
	return ExecuteWrite(ctx, o, tty, out)
}

func ExecuteWrite(ctx context.Context, o WriteOptions, tty io.ReadWriter, out io.Writer) error {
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
	s, e := Connect(ctx, o.Options)
	if e != nil {
		return e
	}
	var pending Pending
	if create {
		var receipt *dto.MemoryCreationRsp
		pending, receipt, e = s.recover(ctx, o.Group, o.Project)
		if e != nil {
			return e
		}
		if receipt != nil {
			return WriteResult(out, receipt, o.JSON)
		}
	}
	return o.confirmWrite(ctx, s, pending, create, tty, out)
}

func (o WriteOptions) confirmWrite(ctx context.Context, s Session, pending Pending, create bool, tty io.ReadWriter, out io.Writer) error {
	var e error
	var in *bufio.Reader
	if o.needsTerminal() {
		if tty == nil {
			return Failure(terminalRequired)
		}
		in = bufio.NewReader(tty)
	}
	if o.Interactive {
		if e := o.input(in, tty); e != nil {
			return e
		}
	}
	p := Preview{Host: s.Host, UserID: s.Identity.UserID, Project: o.Project, Action: o.Group + separator + o.Action, ID: o.Argument, Version: o.Version}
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
	if create {
		e = pending.finish(s, e)
	}
	if e != nil {
		return e
	}
	return WriteResult(out, result, o.JSON)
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
	if old.Version != o.Version {
		return Failure(versionConflict)
	}
	p.Before = m.Text{Title: old.Name, Description: old.Description}
	if o.Action == actionDelete {
		return o.deletionQuota(ctx, c, p)
	}

	if !o.HasName && !o.HasDescription {
		return Failure(emptyPatch)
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
			var v *m.QuotaViolation
			if errors.As(e, &v) {
				return &api.MemoryError{MemoryDiagnostic: &dto.MemoryDiagnostic{Reason: quotaExceeded, QuotaViolation: v}}
			}
			return e
		}
	}
	return Failure(invalidKind)
}

func (o WriteOptions) applyEntryPatch(p *Preview) error {
	if !o.HasTitle && !o.HasDescription && !o.HasText && !o.HasStatus {
		return Failure(emptyPatch)
	}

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
		if p.Kind != enum.MemoryTask || p.Status != enum.TaskActive && p.Status != enum.TaskDone {
			return Failure(invalidStatus)
		}
	}
	return nil
}

func (o WriteOptions) send(ctx context.Context, c *api.Client, p Preview, id string) (Result, error) {
	t := p.After
	switch p.Action {
	case projectCreate:
		return c.MemoryCreateProject(ctx, &dto.MemoryCreateProjectReq{Body: &dto.MemoryCreateProjectReqBody{RequestID: id, Name: t.Title, Description: t.Description}})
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
		return c.MemoryPutPreference(ctx, &dto.MemoryPutPreferenceReq{Body: &dto.MemoryPutPreferenceReqBody{Body: t.Body, ExpectedVersion: o.Version}})
	case preferenceClear:
		return c.MemoryClearPreference(ctx, &dto.MemoryClearPreferenceReq{ExpectedVersion: o.Version})
	case memoryPublish:
		return c.MemoryPublish(ctx, &dto.MemoryPublishReq{Project: o.Project, Body: &dto.MemoryPublishReqBody{RequestID: id, ExpectedProjectVersion: p.Version, Kind: p.Kind, Title: t.Title, Description: t.Description, Body: t.Body}})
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
