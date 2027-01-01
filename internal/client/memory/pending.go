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
	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/hcd233/aris-maas/internal/common/enum"
	"github.com/hcd233/aris-maas/internal/common/ierr"
	"github.com/hcd233/aris-maas/internal/dto"
)

var entryIDPattern = regexp.MustCompile(constant.MemoryEntryPattern)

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
	return filepath.Join(s.Paths.Root, constant.MemoryPendingPrefix+p.RequestID+constant.MemoryPendingSuffix)
}

func (p Pending) save(s Session) error {
	b, e := sonic.Marshal(p)
	if e != nil {
		return ierr.ErrDTOMarshal
	}
	return atomicfile.Write(p.path(s), b, constant.ClientPrivateFileMode)
}

func (p Pending) clear(s Session) error {
	if e := os.Remove(p.path(s)); e != nil && !errors.Is(e, os.ErrNotExist) {
		return Failure(constant.MemoryRecoveryFailed)
	}
	return nil
}

// 校验后的字段不含 NUL，分隔符能保留字段边界，未决文件不保存草稿。
func (o WriteOptions) contentDigest() string {
	fields := []string{o.Kind, o.Title, o.Description, o.Text}
	if o.Group == constant.CLIProjectGroup {
		fields = []string{o.Project, o.Description}
	}
	sum := sha256.Sum256([]byte(strings.Join(fields, constant.ClientDigestSeparator)))
	return hex.EncodeToString(sum[:])
}

func (s Session) loadPending(o WriteOptions, digest string) (pending Pending, err error) {
	root, e := os.OpenRoot(s.Paths.Root)
	if e != nil {
		return Pending{}, Failure(constant.MemoryRecoveryFailed)
	}
	defer func() {
		if closeErr := root.Close(); closeErr != nil && err == nil {
			err = Failure(constant.MemoryRecoveryFailed)
		}
	}()
	files, e := fs.Glob(root.FS(), constant.MemoryPendingPattern)
	if e != nil {
		return Pending{}, Failure(constant.MemoryRecoveryFailed)
	}
	for _, path := range files {
		var p Pending
		b, e := root.ReadFile(path)
		if e != nil || sonic.Unmarshal(b, &p) != nil ||
			uuid.Validate(p.RequestID) != nil || filepath.Base(p.path(s)) != path {
			return Pending{}, Failure(constant.MemoryRecoveryFailed)
		}
		if p.Host != s.Host || p.UserID != s.Identity.UserID || p.Project != o.Project || p.Operation != o.Group {
			continue
		}
		if p.ContentDigest == digest {
			return p, nil
		}
		// 多个请求并发中断时，先找完全匹配的凭证，再处理同一项目下的其他凭证。
		if pending.RequestID == constant.EmptyString {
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
	if p.RequestID == constant.EmptyString {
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
	case enum.MemoryCreationCreated:
		if !p.matches(receipt) {
			return p, nil, Failure(constant.MemoryRecoveryFailed)
		}
		if p.ContentDigest == digest {
			return p, receipt, nil
		}
	case enum.MemoryCreationDeleted, enum.MemoryCreationRenamed:
		if err := p.clear(s); err != nil {
			return p, nil, err
		}
		return p, nil, Failure(constant.MemoryProjectChanged)
	case enum.MemoryCreationAbsent:
		if p.ContentDigest == digest {
			return p, nil, nil
		}
	default:
		return p, nil, Failure(constant.MemoryRecoveryFailed)
	}

	// 旧请求已查明，但本次内容不同，或旧版凭证缺少摘要。
	if err := p.clear(s); err != nil {
		return p, nil, err
	}
	return p, nil, &api.MemoryError{
		MemoryDiagnostic: &dto.MemoryDiagnostic{Reason: constant.MemoryPendingMismatch},
		PreviousReceipt:  &receipt.Receipt,
	}
}

func (p Pending) matches(r *dto.MemoryCreationRsp) bool {
	if r.Version <= constant.MemoryUnsetVersion {
		return false
	}
	if p.Operation == constant.CLIProjectGroup {
		return r.ID == p.Project
	}
	return p.Operation == constant.CLIMemoryGroup && entryIDPattern.MatchString(r.ID)
}

func (p Pending) finish(s Session, err error) error {
	if err != nil {
		failure, ok := errors.AsType[*api.MemoryError](err)
		if !ok {
			return err
		}
		switch failure.Reason {
		case constant.MemoryOutputFailed, constant.MemoryHTTPError, constant.MemoryInvalidResponse, constant.MemoryRequestFailed:
			return err
		}
	}
	if e := p.clear(s); e != nil {
		return e
	}
	return err
}
