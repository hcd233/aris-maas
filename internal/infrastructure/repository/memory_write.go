package repository

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/hcd233/aris-maas/internal/common/enum"
	"github.com/hcd233/aris-maas/internal/common/ierr"
	m "github.com/hcd233/aris-maas/internal/common/memoryview"
	rules "github.com/hcd233/aris-maas/internal/domain/memory"
	dbm "github.com/hcd233/aris-maas/internal/infrastructure/database/model"
	"gorm.io/gorm"
)

func scopedMemory(tx *gorm.DB, project dbm.MemoryProject) *gorm.DB {
	return tx.Model(&dbm.ProjectMemory{}).Where(constant.MemoryActiveProjectEntries, project.UserID, project.ID)
}

func usedMemory(tx *gorm.DB, project dbm.MemoryProject, kind enum.MemoryKind) (m.Usage, error) {
	var usage m.Usage
	err := scopedMemory(tx, project).Where(constant.MemoryByMemoryKind, kind).Select(constant.MemoryUsageProjection).Scan(&usage).Error
	return usage, err
}

func (s *memoryStore) Quota(
	ctx context.Context, actor m.Actor, name string,
) (m.QuotaReport, error) {
	var out m.QuotaReport
	err := s.withAccess(ctx, actor, func(tx *gorm.DB) error {
		project, err := projectRow(tx, actor, name, false)
		if err != nil {
			return err
		}
		out.ProjectVersion = project.Version
		for _, limit := range rules.Limits() {
			usage, err := usedMemory(tx, project, limit.Kind)
			if err != nil {
				return err
			}
			out.Partitions = append(out.Partitions, m.Partition{
				Limit: limit, Used: usage, Remaining: m.Usage{Count: limit.Count - usage.Count},
			})
		}
		return nil
	})
	return out, err
}

func entryView(entry dbm.ProjectMemory) m.Entry {
	return m.Entry{
		EntryMeta: m.EntryMeta{
			ID: entryID(entry.ID), Kind: entry.Kind, Title: entry.Title,
			Description: entry.Description, Status: entry.TaskStatus,
			UpdatedAt: entry.UpdatedAt.UTC(), Version: entry.Version,
		},
		Body: entry.Body,
	}
}

func checkMemoryUsage(tx *gorm.DB, project dbm.MemoryProject, kind enum.MemoryKind, before, after *m.Text) error {
	usage, err := usedMemory(tx, project, kind)
	if err != nil {
		return err
	}
	_, err = rules.CheckQuota(kind, usage, before, after)
	return err
}

func (s *memoryStore) Publish(
	ctx context.Context, actor m.Actor, name string, input m.PublishInput,
) (m.Entry, error) {
	var out m.Entry
	text, err := rules.NormalizeText(input.Text)
	if err != nil {
		return out, err
	}
	input.Text = text
	err = s.withAccess(ctx, actor, func(tx *gorm.DB) error {
		if err := lockCreation(tx, input.RequestID); err != nil {
			return err
		}
		project, err := projectRow(tx, actor, name, true)
		if err != nil {
			return err
		}
		var entry dbm.ProjectMemory
		digest, digestErr := memoryDigest(input)
		if digestErr != nil {
			return digestErr
		}
		err = tx.Where(constant.MemoryByCreationRequest, actor.UserID, input.RequestID).Take(&entry).Error
		if err == nil {
			if entry.ProjectID != project.ID || entry.DeletedAt != 0 || digest != entry.RequestDigest {
				return staleMemory()
			}
			original := newEntry(actor, project, input, digest)
			original.ID, original.UpdatedAt = entry.ID, entry.CreatedAt
			out = entryView(original)
			return nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		if project.Version != input.ExpectedProjectVersion {
			return staleMemory()
		}
		if err := checkMemoryUsage(tx, project, input.Kind, nil, &input.Text); err != nil {
			return err
		}
		entry = newEntry(actor, project, input, digest)
		entry.CreatedAt = time.Now().UTC().Truncate(time.Microsecond)
		entry.UpdatedAt = entry.CreatedAt
		if err := tx.Create(&entry).Error; err != nil {
			return err
		}
		out = entryView(entry)
		return bumpProject(tx, &project)
	})
	return out, err
}

func newEntry(actor m.Actor, project dbm.MemoryProject, input m.PublishInput, digest string) dbm.ProjectMemory {
	entry := dbm.ProjectMemory{
		UserID: actor.UserID, ProjectID: project.ID,
		RequestID: input.RequestID, RequestDigest: digest, Kind: input.Kind,
		Title: input.Text.Title, Description: input.Text.Description, Body: input.Text.Body,
		Version: constant.MemoryInitialEntryVersion,
	}
	if entry.Kind == enum.MemoryTask {
		entry.TaskStatus = enum.TaskActive
	}
	return entry
}

func entryRow(tx *gorm.DB, project dbm.MemoryProject, id string) (dbm.ProjectMemory, error) {
	var entry dbm.ProjectMemory
	n, err := strconv.ParseUint(strings.TrimPrefix(id, "m"), 10, 0)
	if err != nil || n == 0 || id != entryID(uint(n)) {
		return entry, ierr.ErrBadRequest
	}
	err = scopedMemory(tx, project).Where(constant.MemoryByID, n).Take(&entry).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return entry, rules.Fail(ierr.ErrDataNotExists, constant.MemoryNotFound)
	}
	return entry, err
}

func (s *memoryStore) Update(
	ctx context.Context, actor m.Actor, name, id string, version int64, patch m.EntryPatch,
) (m.Entry, error) {
	if patch == (m.EntryPatch{}) {
		return m.Entry{}, ierr.ErrBadRequest
	}
	return s.edit(ctx, actor, name, id, version, &patch)
}

func (s *memoryStore) Delete(ctx context.Context, actor m.Actor, name, id string, version int64) error {
	_, err := s.edit(ctx, actor, name, id, version, nil)
	return err
}

func (s *memoryStore) edit(
	ctx context.Context, actor m.Actor, name, id string, version int64, patch *m.EntryPatch,
) (m.Entry, error) {
	var out m.Entry
	err := s.withAccess(ctx, actor, func(tx *gorm.DB) error {
		project, err := projectRow(tx, actor, name, true)
		if err != nil {
			return err
		}
		entry, err := entryRow(tx, project, id)
		if err != nil {
			return err
		}
		if entry.Version != version {
			return staleMemory()
		}
		if patch == nil {
			entry.DeletedAt = time.Now().Unix()
			entry.Title, entry.Description, entry.Body, entry.RequestDigest = "", "", "", ""
		} else {
			before := entryView(entry)
			next, err := rules.ApplyEntryPatch(before, *patch)
			if err != nil {
				return err
			}
			if next == before {
				out = before
				return nil
			}
			old, updated := before.Text(), next.Text()
			if err := checkMemoryUsage(tx, project, entry.Kind, &old, &updated); err != nil {
				return err
			}
			entry.Title, entry.Description = next.Title, next.Description
			entry.Body, entry.TaskStatus = next.Body, next.Status
		}
		entry.Version++
		entry.UpdatedAt = time.Now().UTC().Truncate(time.Microsecond)
		err = scopedMemory(tx, project).Where(constant.MemoryByID, entry.ID).
			Select(constant.MemoryVersionField, constant.FieldUpdatedAt, constant.MemoryTitleField, constant.FieldDescription, constant.MemoryBodyField,
				constant.MemoryTaskStatusField, constant.FieldDeletedAt, constant.MemoryRequestDigestField).
			UpdateColumns(&entry).Error
		if err != nil {
			return err
		}
		out = entryView(entry)
		return bumpProject(tx, &project)
	})
	return out, err
}
