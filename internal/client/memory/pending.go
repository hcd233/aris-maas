package memory

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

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
	ContentDigest  string `json:"ContentDigest,omitempty"`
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

// 校验后的字段不含 NUL，分隔符能保留字段边界，未决文件不保存草稿。
func (o WriteOptions) contentDigest() string {
	fields := []string{o.Kind, o.Title, o.Description, o.Text}
	if o.Group == projectGroup {
		fields = []string{o.Project, o.Description}
	}
	sum := sha256.Sum256([]byte(strings.Join(fields, digestSeparator)))
	return hex.EncodeToString(sum[:])
}

func (s Session) loadPending(o WriteOptions, digest string) (pending Pending, err error) {
	root, e := os.OpenRoot(s.Paths.Root)
	if e != nil {
		return Pending{}, Failure(recoveryFailed)
	}
	defer func() {
		if closeErr := root.Close(); closeErr != nil && err == nil {
			err = Failure(recoveryFailed)
		}
	}()
	files, e := fs.Glob(root.FS(), pendingPattern)
	if e != nil {
		return Pending{}, Failure(recoveryFailed)
	}
	for _, path := range files {
		var p Pending
		b, e := root.ReadFile(path)
		if e != nil || sonic.Unmarshal(b, &p) != nil ||
			uuid.Validate(p.RequestID) != nil || filepath.Base(p.path(s)) != path {
			return Pending{}, Failure(recoveryFailed)
		}
		if p.Host != s.Host || p.UserID != s.Identity.UserID || p.Project != o.Project || p.Operation != o.Group {
			continue
		}
		if p.ContentDigest == digest {
			return p, nil
		}
		// 多个请求并发中断时，先找完全匹配的凭证，再处理同一项目下的其他凭证。
		if pending.RequestID == emptyText {
			pending = p
		}
	}
	return pending, nil
}

func (s Session) recover(ctx context.Context, o WriteOptions) (Pending, *dto.MemoryCreationRsp, error) {
	digest := o.contentDigest()
	p, err := s.loadPending(o, digest)
	if err != nil {
		return p, nil, err
	}
	if p.RequestID == emptyText {
		return Pending{
			Host: s.Host, UserID: s.Identity.UserID, Project: o.Project, Operation: o.Group,
			RequestID: uuid.NewString(), ContentDigest: digest,
		}, nil, nil
	}
	receipt, err := s.Client.MemoryCreation(ctx, &dto.MemoryCreationReq{
		Project: p.Project, Type: p.Operation, RequestID: p.RequestID,
	})
	if err != nil {
		return p, nil, err
	}
	switch receipt.State {
	case stateCreated:
		if !p.matches(receipt) {
			return p, nil, Failure(recoveryFailed)
		}
		if p.ContentDigest == digest {
			return p, receipt, nil
		}
	case stateDeleted, stateRenamed:
		if err := p.clear(s); err != nil {
			return p, nil, err
		}
		return p, nil, Failure(projectChanged)
	case stateAbsent:
		if p.ContentDigest == digest {
			return p, nil, nil
		}
	default:
		return p, nil, Failure(recoveryFailed)
	}

	// 旧请求已查明，但本次内容不同，或旧版凭证缺少摘要。
	if err := p.clear(s); err != nil {
		return p, nil, err
	}
	return p, nil, &api.MemoryError{
		MemoryDiagnostic: &dto.MemoryDiagnostic{Reason: pendingMismatch},
		PreviousReceipt:  &receipt.Receipt,
	}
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
	if err != nil {
		failure, ok := errors.AsType[*api.MemoryError](err)
		if !ok {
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
