package repository

import (
	"context"
	"encoding/base64"
	"errors"
	"time"

	"github.com/bytedance/sonic"
	"github.com/hcd233/aris-mass/internal/common/constant"
	"github.com/hcd233/aris-mass/internal/common/enum"
	"github.com/hcd233/aris-mass/internal/common/ierr"
	m "github.com/hcd233/aris-mass/internal/common/memoryview"
	rules "github.com/hcd233/aris-mass/internal/domain/memory"
	dbm "github.com/hcd233/aris-mass/internal/infrastructure/database/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func staleMemory() error    { return rules.Fail(ierr.ErrResourceLocked, versionConflict) }
func missingProject() error { return rules.Fail(ierr.ErrDataNotExists, projectNotFound) }
func viewProject(p dbm.MemoryProject) m.Project {
	return m.Project{Name: p.Name, Description: p.Description, Version: p.Version, UpdatedAt: p.UpdatedAt.UTC()}
}

func projectRow(tx *gorm.DB, a m.Actor, name string, write bool) (dbm.MemoryProject, error) {
	var p dbm.MemoryProject
	name, err := rules.ProjectName(name)
	if err != nil {
		return p, rules.Fail(ierr.ErrBadRequest, projectRequired)
	}
	q := tx.Where(activeProjectByName, a.UserID, name)
	strength := shareLock
	if write {
		strength = updateLock
	}
	err = q.Clauses(clause.Locking{Strength: strength}).Take(&p).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return p, missingProject()
	}
	return p, err
}

func bumpProject(tx *gorm.DB, p *dbm.MemoryProject) error {
	if err := tx.Raw(nextProjectVersion).Scan(&p.Version).Error; err != nil {
		return err
	}
	p.UpdatedAt = time.Now().UTC().Truncate(time.Microsecond)
	if p.ID == 0 {
		return nil
	}
	return tx.Model(p).Select(nameField, descriptionField, versionField, updatedAtField, deletedAtField, requestDigestField).UpdateColumns(p).Error
}

func (s *memoryStore) CreateProject(ctx context.Context, a m.Actor, requestID string, in m.Project) (out m.Project, err error) {
	in, err = rules.NormalizeProject(in.Name, in.Description)
	if err != nil {
		return
	}
	err = s.withAccess(ctx, a, enum.MemoryWrite, func(tx *gorm.DB) error {
		if e := lockCreation(tx, requestID); e != nil {
			return e
		}
		digest, digestErr := memoryDigest(in)
		if digestErr != nil {
			return digestErr
		}
		var p dbm.MemoryProject
		e := tx.Where(byCreationRequest, a.UserID, requestID).Take(&p).Error
		if e == nil {
			if p.DeletedAt != 0 || p.Name != in.Name || p.RequestDigest != digest {
				return staleMemory()
			}
			// 重放只提供初次写入的版本，不能替另一设备确认后续修改。
			out = in
			out.Version, out.UpdatedAt = p.CreatedVersion, p.CreatedAt.UTC()
			return nil
		}
		if !errors.Is(e, gorm.ErrRecordNotFound) {
			return e
		}
		p = dbm.MemoryProject{UserID: a.UserID, Name: in.Name, Description: in.Description, RequestID: requestID, RequestDigest: digest}
		if e := bumpProject(tx, &p); e != nil {
			return e
		}
		p.CreatedVersion, p.CreatedAt = p.Version, p.UpdatedAt
		r := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&p)
		if r.Error != nil {
			return r.Error
		}
		if r.RowsAffected == 0 {
			return rules.Fail(ierr.ErrDataExists, projectNameConflict)
		}
		out = viewProject(p)
		return nil
	})
	return
}

func (s *memoryStore) GetProject(ctx context.Context, a m.Actor, name string) (out m.Project, err error) {
	err = s.withAccess(ctx, a, enum.MemoryRead, func(tx *gorm.DB) error { p, e := projectRow(tx, a, name, false); out = viewProject(p); return e })
	return
}

func (s *memoryStore) UpdateProject(ctx context.Context, a m.Actor, name string, v int64, patch m.ProjectPatch) (out m.Project, err error) {
	if patch.NewName == nil && patch.Description == nil {
		return out, ierr.ErrBadRequest
	}
	err = s.withAccess(ctx, a, enum.MemoryWrite, func(tx *gorm.DB) error {
		p, e := projectRow(tx, a, name, true)
		if e != nil {
			return e
		}
		if p.Version != v {
			return staleMemory()
		}
		n, d := p.Name, p.Description
		if patch.NewName != nil {
			n = *patch.NewName
		}
		if patch.Description != nil {
			d = *patch.Description
		}
		normalized, e := rules.NormalizeProject(n, d)
		if e != nil {
			return e
		}
		if normalized.Name != p.Name || normalized.Description != p.Description {
			p.Name, p.Description = normalized.Name, normalized.Description
			if e := bumpProject(tx, &p); e != nil {
				var state interface{ SQLState() string }
				if errors.Is(e, gorm.ErrDuplicatedKey) || errors.As(e, &state) && state.SQLState() == sqlUniqueViolation {
					return rules.Fail(ierr.ErrDataExists, projectNameConflict)
				}
				return e
			}
		}
		out = viewProject(p)
		return nil
	})
	return
}

func (s *memoryStore) DeleteProject(ctx context.Context, a m.Actor, name string, v int64) error {
	return s.withAccess(ctx, a, enum.MemoryWrite, func(tx *gorm.DB) error {
		p, e := projectRow(tx, a, name, true)
		if e != nil {
			return e
		}
		if p.Version != v {
			return staleMemory()
		}
		p.DeletedAt = time.Now().Unix()
		p.Name, p.Description, p.RequestDigest = "", "", ""
		if e := tx.Model(&dbm.ProjectMemory{}).Where(activeProjectEntries, a.UserID, p.ID).Select(deletedAtField, titleField, bodyField, descriptionField, requestDigestField).UpdateColumns(&dbm.ProjectMemory{BaseModel: dbm.BaseModel{DeletedAt: p.DeletedAt}}).Error; e != nil {
			return e
		}
		return bumpProject(tx, &p)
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
	b, e := sonic.Marshal(c)
	if e != nil {
		return nil, ierr.ErrDTOMarshal
	}
	v := base64.RawURLEncoding.EncodeToString(b)
	return &v, nil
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
		b, e := base64.RawURLEncoding.DecodeString(page.Cursor)
		if e != nil || sonic.Unmarshal(b, &prev) != nil || prev.Owner != c.Owner || prev.Project != c.Project || prev.Kind != c.Kind || prev.Status != c.Status || prev.ID == 0 {
			return nil, 0, rules.Fail(ierr.ErrBadRequest, invalidCursor)
		}
		tx = tx.Where(afterDirectoryCursor, prev.Time, prev.Time, prev.ID)
	}
	return tx.Where(activeByOwner, c.Owner).Order(directoryOrder).Limit(size + 1), size, nil
}

func (s *memoryStore) ListProjects(ctx context.Context, a m.Actor, page m.Page) (out m.ProjectPage, err error) {
	err = s.withAccess(ctx, a, enum.MemoryRead, func(tx *gorm.DB) error {
		c := directoryCursor{Owner: a.UserID}
		q, n, e := c.query(tx, page)
		if e != nil {
			return e
		}
		var ps []dbm.MemoryProject
		if e := q.Select(projectColumns).Find(&ps).Error; e != nil {
			return e
		}
		out.Items = make([]m.Project, 0, len(ps))
		if len(ps) > n {
			out.NextCursor, e = c.next(ps[n-1].ID, ps[n-1].UpdatedAt)
			if e != nil {
				return e
			}
			ps = ps[:n]
		}
		for _, p := range ps {
			out.Items = append(out.Items, viewProject(p))
		}
		return nil
	})
	return
}
