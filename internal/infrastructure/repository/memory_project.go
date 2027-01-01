package repository

import (
	"context"
	"encoding/base64"
	"errors"
	"time"

	"github.com/bytedance/sonic"
	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/hcd233/aris-maas/internal/common/enum"
	"github.com/hcd233/aris-maas/internal/common/ierr"
	m "github.com/hcd233/aris-maas/internal/common/memoryview"
	rules "github.com/hcd233/aris-maas/internal/domain/memory"
	dbm "github.com/hcd233/aris-maas/internal/infrastructure/database/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func staleMemory() error    { return rules.Fail(ierr.ErrResourceLocked, constant.MemoryVersionConflict) }
func missingProject() error { return rules.Fail(ierr.ErrDataNotExists, constant.MemoryProjectNotFound) }
func viewProject(project dbm.MemoryProject) m.Project {
	return m.Project{
		Name: project.Name, Description: project.Description,
		Version: project.Version, UpdatedAt: project.UpdatedAt.UTC(),
	}
}

func projectRow(tx *gorm.DB, actor m.Actor, name string, write bool) (dbm.MemoryProject, error) {
	var project dbm.MemoryProject
	name, err := rules.RequiredProject(name)
	if err != nil {
		return project, err
	}
	q := tx.Where(constant.MemoryActiveProjectByName, actor.UserID, name)
	strength := constant.MemoryShareLock
	if write {
		strength = constant.DBLockStrengthUpdate
	}
	err = q.Clauses(clause.Locking{Strength: strength}).Take(&project).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return project, missingProject()
	}
	return project, err
}

func bumpProject(tx *gorm.DB, project *dbm.MemoryProject) error {
	if err := tx.Raw(constant.MemoryNextProjectVersion).Scan(&project.Version).Error; err != nil {
		return err
	}
	project.UpdatedAt = time.Now().UTC().Truncate(time.Microsecond)
	if project.ID == 0 {
		return nil
	}
	return tx.Model(project).
		Select(constant.FieldName, constant.FieldDescription, constant.MemoryVersionField, constant.FieldUpdatedAt, constant.FieldDeletedAt, constant.MemoryRequestDigestField).
		UpdateColumns(project).Error
}

func (s *memoryStore) CreateProject(
	ctx context.Context, actor m.Actor, requestID string, input m.Project,
) (m.Project, error) {
	var out m.Project
	input, err := rules.NormalizeProject(input.Name, input.Description)
	if err != nil {
		return out, err
	}
	err = s.withAccess(ctx, actor, func(tx *gorm.DB) error {
		if err := lockCreation(tx, requestID); err != nil {
			return err
		}
		digest, digestErr := memoryDigest(input)
		if digestErr != nil {
			return digestErr
		}
		var project dbm.MemoryProject
		err := tx.Where(constant.MemoryByCreationRequest, actor.UserID, requestID).Take(&project).Error
		if err == nil {
			if project.DeletedAt != 0 || project.Name != input.Name || project.RequestDigest != digest {
				return staleMemory()
			}
			// 重放只提供初次写入的版本，不能替另一设备确认后续修改。
			out = input
			out.Version, out.UpdatedAt = project.CreatedVersion, project.CreatedAt.UTC()
			return nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		project = dbm.MemoryProject{
			UserID: actor.UserID, Name: input.Name, Description: input.Description,
			RequestID: requestID, RequestDigest: digest,
		}
		if err := bumpProject(tx, &project); err != nil {
			return err
		}
		project.CreatedVersion, project.CreatedAt = project.Version, project.UpdatedAt
		r := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&project)
		if r.Error != nil {
			return r.Error
		}
		if r.RowsAffected == 0 {
			return rules.Fail(ierr.ErrDataExists, constant.MemoryProjectNameConflict)
		}
		out = viewProject(project)
		return nil
	})
	return out, err
}

func (s *memoryStore) GetProject(
	ctx context.Context, actor m.Actor, name string,
) (m.Project, error) {
	var out m.Project
	err := s.withAccess(ctx, actor, func(tx *gorm.DB) error {
		project, err := projectRow(tx, actor, name, false)
		if err != nil {
			return err
		}
		out = viewProject(project)
		return nil
	})
	return out, err
}

func (s *memoryStore) UpdateProject(
	ctx context.Context, actor m.Actor, name string, version int64, patch m.ProjectPatch,
) (m.Project, error) {
	var out m.Project
	if patch.NewName == nil && patch.Description == nil {
		return out, ierr.ErrBadRequest
	}
	err := s.withAccess(ctx, actor, func(tx *gorm.DB) error {
		project, err := projectRow(tx, actor, name, true)
		if err != nil {
			return err
		}
		if project.Version != version {
			return staleMemory()
		}
		nextName, description := project.Name, project.Description
		if patch.NewName != nil {
			nextName = *patch.NewName
		}
		if patch.Description != nil {
			description = *patch.Description
		}
		normalized, err := rules.NormalizeProject(nextName, description)
		if err != nil {
			return err
		}
		if normalized.Name != project.Name || normalized.Description != project.Description {
			project.Name, project.Description = normalized.Name, normalized.Description
			if err := bumpProject(tx, &project); err != nil {
				state, ok := errors.AsType[interface {
					error
					SQLState() string
				}](err)
				if errors.Is(err, gorm.ErrDuplicatedKey) || ok && state.SQLState() == constant.MemorySQLUniqueViolation {
					return rules.Fail(ierr.ErrDataExists, constant.MemoryProjectNameConflict)
				}
				return err
			}
		}
		out = viewProject(project)
		return nil
	})
	return out, err
}

func (s *memoryStore) DeleteProject(ctx context.Context, actor m.Actor, name string, version int64) error {
	return s.withAccess(ctx, actor, func(tx *gorm.DB) error {
		project, err := projectRow(tx, actor, name, true)
		if err != nil {
			return err
		}
		if project.Version != version {
			return staleMemory()
		}
		project.DeletedAt = time.Now().Unix()
		project.Name, project.Description, project.RequestDigest = "", "", ""
		err = tx.Model(&dbm.ProjectMemory{}).
			Where(constant.MemoryActiveProjectEntries, actor.UserID, project.ID).
			Select(constant.FieldDeletedAt, constant.MemoryTitleField, constant.MemoryBodyField, constant.FieldDescription, constant.MemoryRequestDigestField).
			UpdateColumns(&dbm.ProjectMemory{BaseModel: dbm.BaseModel{DeletedAt: project.DeletedAt}}).Error
		if err != nil {
			return err
		}
		return bumpProject(tx, &project)
	})
}

type directoryCursor struct {
	Owner   uint            `json:"owner"`
	Project uint            `json:"project"`
	Kind    enum.MemoryKind `json:"kind"`
	Status  enum.TaskStatus `json:"status"`
	Time    time.Time       `json:"time"`
	ID      uint            `json:"id"`
}

func (c directoryCursor) next(id uint, updated time.Time) (*string, error) {
	c.ID = id
	c.Time = updated.UTC()
	b, err := sonic.Marshal(c)
	if err != nil {
		return nil, ierr.ErrDTOMarshal
	}
	cursor := base64.RawURLEncoding.EncodeToString(b)
	return &cursor, nil
}

func (c directoryCursor) query(tx *gorm.DB, page m.Page) (*gorm.DB, int, error) {
	size := page.Limit
	if size == 0 {
		size = constant.MemoryPageDefault
	}
	if size < 1 || size > constant.MemoryPageMax {
		return nil, 0, ierr.ErrBadRequest
	}
	if page.Cursor != "" {
		var prev directoryCursor
		b, err := base64.RawURLEncoding.DecodeString(page.Cursor)
		if err != nil || sonic.Unmarshal(b, &prev) != nil || prev.ID == 0 ||
			prev.Owner != c.Owner || prev.Project != c.Project || prev.Kind != c.Kind || prev.Status != c.Status {
			return nil, 0, rules.Fail(ierr.ErrBadRequest, constant.MemoryInvalidCursor)
		}
		tx = tx.Where(constant.MemoryAfterDirectoryCursor, prev.Time, prev.Time, prev.ID)
	}
	return tx.Where(constant.MemoryActiveByOwner, c.Owner).Order(constant.MemoryDirectoryOrder).Limit(size + 1), size, nil
}

func (s *memoryStore) ListProjects(
	ctx context.Context, actor m.Actor, page m.Page,
) (m.ProjectPage, error) {
	var out m.ProjectPage
	err := s.withAccess(ctx, actor, func(tx *gorm.DB) error {
		c := directoryCursor{Owner: actor.UserID}
		q, n, err := c.query(tx, page)
		if err != nil {
			return err
		}
		var projects []dbm.MemoryProject
		if err := q.Select(constant.MemoryProjectColumns).Find(&projects).Error; err != nil {
			return err
		}
		out.Items = make([]m.Project, 0, len(projects))
		if len(projects) > n {
			out.NextCursor, err = c.next(projects[n-1].ID, projects[n-1].UpdatedAt)
			if err != nil {
				return err
			}
			projects = projects[:n]
		}
		for _, project := range projects {
			out.Items = append(out.Items, viewProject(project))
		}
		return nil
	})
	return out, err
}
