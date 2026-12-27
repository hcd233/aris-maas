package memory

import (
	"context"
	"io"
	"strings"

	"github.com/hcd233/aris-mass/internal/client/api"
	"github.com/hcd233/aris-mass/internal/client/config"
	"github.com/hcd233/aris-mass/internal/common/constant"
	"github.com/hcd233/aris-mass/internal/common/enum"
	"github.com/hcd233/aris-mass/internal/common/memoryview"
	"github.com/hcd233/aris-mass/internal/dto"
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
	if o.Group == memoryGroup && strings.TrimSpace(o.Project) == emptyText {
		return Session{}, Failure(projectRequired)
	}
	paths, err := config.DefaultPaths()
	if err != nil {
		return Session{}, Failure(notConfigured)
	}
	cfg, err := config.NewStore(paths).Load(ctx)
	if err != nil {
		return Session{}, Failure(notConfigured)
	}
	c, me, err := ResolveClient(ctx, cfg, nil)
	if err != nil {
		return Session{}, err
	}
	if me.MemoryAccess == enum.MemoryOff {
		return Session{}, Failure(permissionDenied)
	}
	return Session{c, paths, cfg.Host, me}, nil
}

func Read(ctx context.Context, o Options, out io.Writer) error {
	if o.Action == actionList && (o.Limit < minimumLimit || o.Limit > constant.MemoryPageMax) {
		return Failure(invalidLimit)
	}
	if o.HasVersion && o.Version <= unsetVersion {
		return Failure(invalidVersion)
	}
	s, err := Connect(ctx, o)
	if err != nil {
		return err
	}
	c := s.Client
	var result Result
	switch o.Group + separator + o.Action {
	case projectList:
		result, err = c.MemoryListProjects(ctx, &dto.MemoryListProjectsReq{Limit: o.Limit, Cursor: o.Cursor})
	case projectGet:
		result, err = c.MemoryGetProject(ctx, &dto.MemoryGetProjectReq{Name: o.Argument})
	case preferenceGet:
		result, err = c.MemoryGetPreference(ctx, &dto.MemoryGetPreferenceReq{})
	case memoryQuota:
		result, err = c.MemoryQuota(ctx, &dto.MemoryQuotaReq{Project: o.Project})
	case memoryList:
		result, err = c.MemoryList(ctx, &dto.MemoryListReq{Project: o.Project, Limit: o.Limit, Cursor: o.Cursor, Kind: enum.MemoryKind(o.Kind), Status: enum.TaskStatus(o.Status)})
	case memoryGet:
		result, err = c.MemoryGet(ctx, &dto.MemoryGetReq{Project: o.Project, ID: o.Argument, ExpectedVersion: o.Version})
	default:
		return Failure(invalidCommand)
	}
	if err != nil {
		return err
	}
	return WriteResult(out, result, o.JSON)
}
