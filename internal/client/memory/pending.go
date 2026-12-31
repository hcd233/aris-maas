package memory

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"

	"github.com/bytedance/sonic"
	"github.com/google/uuid"
	"github.com/hcd233/aris-maas/internal/client/api"
	"github.com/hcd233/aris-maas/internal/client/atomicfile"
	"github.com/hcd233/aris-maas/internal/common/ierr"
	"github.com/hcd233/aris-maas/internal/dto"
)

var entryIDPattern = regexp.MustCompile(entryPattern)

type Pending struct {
	Host           string `json:"Host"`
	Project        string `json:"Project"`
	Operation      string `json:"Operation"`
	RequestID      string `json:"RequestID"`
	UserID         uint   `json:"UserID"`
	ProjectVersion int64  `json:"ProjectVersion"`
}

func (p Pending) path(s Session) string {
	return filepath.Join(s.Paths.Root, pendingPrefix+p.RequestID+pendingSuffix)
}

func (p Pending) save(s Session) error {
	b, e := sonic.Marshal(p)
	if e != nil {
		return ierr.ErrDTOMarshal
	}
	return atomicfile.Write(p.path(s), b, privateFile)
}

func (p Pending) clear(s Session) error {
	if e := os.Remove(p.path(s)); e != nil && !errors.Is(e, os.ErrNotExist) {
		return Failure(recoveryFailed)
	}
	return nil
}

func (s Session) recover(ctx context.Context, op, project string) (pending Pending, receipt *dto.MemoryCreationRsp, err error) {
	root, e := os.OpenRoot(s.Paths.Root)
	if e != nil {
		return Pending{}, nil, Failure(recoveryFailed)
	}
	defer func() {
		if closeErr := root.Close(); closeErr != nil && err == nil {
			err = Failure(recoveryFailed)
		}
	}()
	files, e := fs.Glob(root.FS(), pendingPattern)
	if e != nil {
		return Pending{}, nil, Failure(recoveryFailed)
	}
	for _, path := range files {
		var p Pending
		b, e := root.ReadFile(path)
		if e != nil || sonic.Unmarshal(b, &p) != nil || uuid.Validate(p.RequestID) != nil || filepath.Base(p.path(s)) != path {
			return Pending{}, nil, Failure(recoveryFailed)
		}
		if p.Host != s.Host || p.UserID != s.Identity.UserID || p.Project != project || p.Operation != op {
			continue
		}
		receipt, e := s.Client.MemoryCreation(ctx, &dto.MemoryCreationReq{Project: project, Type: op, RequestID: p.RequestID})
		if e != nil {
			return p, nil, e
		}
		switch receipt.State {
		case stateCreated:
			if !p.matches(receipt) {
				return p, nil, Failure(recoveryFailed)
			}
			return p, receipt, nil
		case stateDeleted, stateRenamed:
			if e := p.clear(s); e != nil {
				return p, nil, e
			}
			return p, nil, Failure(projectChanged)
		case stateAbsent:
			return p, nil, nil
		default:
			return p, nil, Failure(recoveryFailed)
		}
	}
	return Pending{Host: s.Host, UserID: s.Identity.UserID, Project: project, Operation: op, RequestID: uuid.NewString()}, nil, nil
}

func (p Pending) matches(r *dto.MemoryCreationRsp) bool {
	if r.Version <= unsetVersion {
		return false
	}
	if p.Operation == projectGroup {
		return r.ID == p.Project
	}
	return p.Operation == memoryGroup && entryIDPattern.MatchString(r.ID)
}

func (p Pending) finish(s Session, err error) error {
	var failure *api.MemoryError
	if err != nil {
		if !errors.As(err, &failure) {
			return err
		}
		switch failure.Reason {
		case outputFailed, httpError, invalidResponse, requestFailed:
			return err
		}
	}
	if e := p.clear(s); e != nil {
		return e
	}
	return err
}
