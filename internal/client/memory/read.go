package memory

import (
	"context"
	"io"
	"strings"

	"github.com/hcd233/aris-maas/internal/client/api"
	"github.com/hcd233/aris-maas/internal/client/config"
	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/hcd233/aris-maas/internal/common/enum"
	"github.com/hcd233/aris-maas/internal/common/memoryview"
	"github.com/hcd233/aris-maas/internal/dto"
)

type Options struct {
	Group, Action, Argument, Project, Kind, Status, Cursor string
	Limit                                                  int
	Version                                                int64
	JSON, HasVersion                                       bool
}
type Session struct {
	Client   *api.Client
	Paths    config.Paths
	Host     string
	Identity memoryview.Identity
}

func Connect(ctx context.Context, o Options) (Session, error) {
	if o.Group == constant.CLIMemoryGroup && strings.TrimSpace(o.Project) == constant.EmptyString {
		return Session{}, Failure(constant.MemoryProjectRequired)
	}
	paths, err := config.DefaultPaths()
	if err != nil {
		return Session{}, Failure(constant.MemoryNotConfigured)
	}
	cfg, err := config.NewStore(paths).Load(ctx)
	if err != nil {
		return Session{}, Failure(constant.MemoryNotConfigured)
	}
	c, me, err := ResolveClient(ctx, cfg, nil)
	if err != nil {
		return Session{}, err
	}
	return Session{c, paths, cfg.Host, me}, nil
}

func Read(ctx context.Context, o Options, out io.Writer) error {
	if o.Action == constant.MemoryActionList && (o.Limit < constant.MemoryMinimumLimit || o.Limit > constant.MemoryPageMax) {
		return Failure(constant.MemoryInvalidLimit)
	}
	if o.HasVersion && o.Version <= constant.MemoryUnsetVersion {
		return Failure(constant.MemoryInvalidVersion)
	}
	s, err := Connect(ctx, o)
	if err != nil {
		return err
	}
	c := s.Client
	var result Result
	switch o.Group + constant.MemorySeparator + o.Action {
	case constant.MemoryProjectList:
		result, err = c.MemoryListProjects(ctx, &dto.MemoryListProjectsReq{Limit: o.Limit, Cursor: o.Cursor})
	case constant.MemoryProjectGet:
		result, err = c.MemoryGetProject(ctx, &dto.MemoryGetProjectReq{Name: o.Argument})
	case constant.MemoryPreferenceGet:
		result, err = c.MemoryGetPreference(ctx, &dto.MemoryGetPreferenceReq{})
	case constant.MemoryQuota:
		result, err = c.MemoryQuota(ctx, &dto.MemoryQuotaReq{Project: o.Project})
	case constant.MemoryList:
		result, err = c.MemoryList(ctx, &dto.MemoryListReq{Project: o.Project, Limit: o.Limit, Cursor: o.Cursor, Kind: enum.MemoryKind(o.Kind), Status: enum.TaskStatus(o.Status)})
	case constant.MemoryGet:
		result, err = c.MemoryGet(ctx, &dto.MemoryGetReq{Project: o.Project, ID: o.Argument, ExpectedVersion: o.Version})
	default:
		return Failure(constant.MemoryInvalidCommand)
	}
	if err != nil {
		return err
	}
	return WriteResult(out, result, o.JSON)
}
