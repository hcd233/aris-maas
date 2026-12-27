package repository

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/hcd233/aris-mass/internal/common/enum"
	"github.com/hcd233/aris-mass/internal/common/ierr"
	m "github.com/hcd233/aris-mass/internal/common/memoryview"
	rules "github.com/hcd233/aris-mass/internal/domain/memory"
	dbm "github.com/hcd233/aris-mass/internal/infrastructure/database/model"
	"gorm.io/gorm"
)

func scopedMemory(tx *gorm.DB, p dbm.MemoryProject) *gorm.DB {
	return tx.Model(&dbm.ProjectMemory{}).Where(activeProjectEntries, p.UserID, p.ID)
}

func usedMemory(tx *gorm.DB, p dbm.MemoryProject, k enum.MemoryKind) (m.Usage, error) {
	var u m.Usage
	err := scopedMemory(tx, p).Where(byMemoryKind, k).Select(memoryUsageProjection).Scan(&u).Error
	return u, err
}

func (s *memoryStore) Quota(ctx context.Context, a m.Actor, name string) (out m.QuotaReport, err error) {
	err = s.withAccess(ctx, a, enum.MemoryRead, func(tx *gorm.DB) error {
		p, e := projectRow(tx, a, name, false)
		if e != nil {
			return e
		}
		out.ProjectVersion = p.Version
		for _, l := range rules.Limits() {
			u, e := usedMemory(tx, p, l.Kind)
			if e != nil {
				return e
			}
			out.Partitions = append(out.Partitions, m.Partition{Limit: l, Used: u, Remaining: m.Usage{Count: l.Count - u.Count, Chars: l.Chars - u.Chars}})
		}
		return nil
	})
	return
}

func entryView(x dbm.ProjectMemory) m.Entry {
	return m.Entry{EntryMeta: m.EntryMeta{ID: entryID(x.ID), Kind: x.Kind, Title: x.Title, Description: x.Description, Status: x.TaskStatus, UpdatedAt: x.UpdatedAt.UTC(), Version: x.Version}, Body: x.Body}
}

func checkMemoryUsage(tx *gorm.DB, p dbm.MemoryProject, k enum.MemoryKind, before, after *m.Text) error {
	u, e := usedMemory(tx, p, k)
	if e != nil {
		return e
	}
	_, e = rules.CheckQuota(k, u, before, after)
	return e
}

func (s *memoryStore) Publish(ctx context.Context, a m.Actor, name string, input m.PublishInput) (out m.Entry, err error) {
	input.Text, err = rules.NormalizeText(input.Text)
	if err != nil {
		return
	}
	err = s.withAccess(ctx, a, enum.MemoryWrite, func(tx *gorm.DB) error {
		if e := lockCreation(tx, input.RequestID); e != nil {
			return e
		}
		p, e := projectRow(tx, a, name, true)
		if e != nil {
			return e
		}
		var x dbm.ProjectMemory
		digest, digestErr := memoryDigest(input)
		if digestErr != nil {
			return digestErr
		}
		e = tx.Where(byCreationRequest, a.UserID, input.RequestID).Take(&x).Error
		if e == nil {
			if x.ProjectID != p.ID || x.DeletedAt != 0 || digest != x.RequestDigest {
				return staleMemory()
			}
			original := newEntry(a, p, input, digest)
			original.ID, original.UpdatedAt = x.ID, x.CreatedAt
			out = entryView(original)
			return nil
		}
		if !errors.Is(e, gorm.ErrRecordNotFound) {
			return e
		}
		if p.Version != input.ExpectedProjectVersion {
			return staleMemory()
		}
		if e := checkMemoryUsage(tx, p, input.Kind, nil, &input.Text); e != nil {
			return e
		}
		x = newEntry(a, p, input, digest)
		x.CreatedAt = time.Now().UTC().Truncate(time.Microsecond)
		x.UpdatedAt = x.CreatedAt
		if e := tx.Create(&x).Error; e != nil {
			return e
		}
		out = entryView(x)
		return bumpProject(tx, &p)
	})
	return
}

func newEntry(a m.Actor, p dbm.MemoryProject, input m.PublishInput, digest string) dbm.ProjectMemory {
	x := dbm.ProjectMemory{UserID: a.UserID, ProjectID: p.ID, RequestID: input.RequestID, RequestDigest: digest, Kind: input.Kind, Title: input.Text.Title, Description: input.Text.Description, Body: input.Text.Body, Version: initialEntryVersion}
	if x.Kind == enum.MemoryTask {
		x.TaskStatus = enum.TaskActive
	}
	return x
}

func entryRow(tx *gorm.DB, p dbm.MemoryProject, id string) (dbm.ProjectMemory, error) {
	var x dbm.ProjectMemory
	n, err := strconv.ParseUint(strings.TrimPrefix(id, "m"), 10, 0)
	if err != nil || n == 0 || id != entryID(uint(n)) {
		return x, ierr.ErrBadRequest
	}
	err = scopedMemory(tx, p).Where(memoryByID, n).Take(&x).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return x, rules.Fail(ierr.ErrDataNotExists, memoryNotFound)
	}
	return x, err
}

func (s *memoryStore) Update(ctx context.Context, a m.Actor, name, id string, v int64, patch m.EntryPatch) (m.Entry, error) {
	if patch == (m.EntryPatch{}) {
		return m.Entry{}, ierr.ErrBadRequest
	}
	return s.edit(ctx, a, name, id, v, &patch)
}

func (s *memoryStore) Delete(ctx context.Context, a m.Actor, name, id string, v int64) error {
	_, e := s.edit(ctx, a, name, id, v, nil)
	return e
}

func applyEntryPatch(x dbm.ProjectMemory, patch m.EntryPatch) (dbm.ProjectMemory, error) {
	t := entryView(x).Text()
	if patch.Title != nil {
		t.Title = *patch.Title
	}
	if patch.Description != nil {
		t.Description = *patch.Description
	}
	if patch.Body != nil {
		t.Body = *patch.Body
	}
	t, e := rules.NormalizeText(t)
	if e != nil {
		return x, e
	}
	x.Title, x.Description, x.Body = t.Title, t.Description, t.Body
	if patch.Status != nil {
		if x.Kind != enum.MemoryTask || (*patch.Status != enum.TaskActive && *patch.Status != enum.TaskDone) {
			return x, ierr.ErrBadRequest
		}
		x.TaskStatus = *patch.Status
	}
	return x, nil
}

func (s *memoryStore) edit(ctx context.Context, a m.Actor, name, id string, v int64, patch *m.EntryPatch) (out m.Entry, err error) {
	err = s.withAccess(ctx, a, enum.MemoryWrite, func(tx *gorm.DB) error {
		p, e := projectRow(tx, a, name, true)
		if e != nil {
			return e
		}
		x, e := entryRow(tx, p, id)
		if e != nil {
			return e
		}
		if x.Version != v {
			return staleMemory()
		}
		if patch == nil {
			x.DeletedAt = time.Now().Unix()
			x.Title, x.Description, x.Body, x.RequestDigest = "", "", "", ""
		} else {
			next, e := applyEntryPatch(x, *patch)
			if e != nil {
				return e
			}
			if next == x {
				out = entryView(x)
				return nil
			}
			old, t := entryView(x).Text(), entryView(next).Text()
			if e := checkMemoryUsage(tx, p, x.Kind, &old, &t); e != nil {
				return e
			}
			x = next
		}
		x.Version++
		x.UpdatedAt = time.Now().UTC().Truncate(time.Microsecond)
		if e := scopedMemory(tx, p).Where(memoryByID, x.ID).Select(versionField, updatedAtField, titleField, descriptionField, bodyField, taskStatusField, deletedAtField, requestDigestField).UpdateColumns(&x).Error; e != nil {
			return e
		}
		out = entryView(x)
		return bumpProject(tx, &p)
	})
	return
}
