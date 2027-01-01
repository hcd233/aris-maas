package memory

import (
	"context"

	view "github.com/hcd233/aris-maas/internal/common/memoryview"
)

type Store interface {
	CreationLookup
	EntryReader
	EntryWriter
	Projects
	Preferences
	IdentityReader
}

type EntryReader interface {
	List(context.Context, view.Actor, string, view.Filter) (view.EntryPage, error)
	Get(context.Context, view.Actor, string, string, *int64) (view.Entry, error)
	Quota(context.Context, view.Actor, string) (view.QuotaReport, error)
}

type CreationLookup interface {
	LookupCreation(context.Context, view.Actor, string, string) (*CreationRecord, error)
}

type EntryWriter interface {
	Publish(context.Context, view.Actor, string, view.PublishInput) (view.Entry, error)
	Update(context.Context, view.Actor, string, string, int64, view.EntryPatch) (view.Entry, error)
	Delete(context.Context, view.Actor, string, string, int64) error
}

type Projects interface {
	CreateProject(context.Context, view.Actor, string, view.Project) (view.Project, error)
	ListProjects(context.Context, view.Actor, view.Page) (view.ProjectPage, error)
	GetProject(context.Context, view.Actor, string) (view.Project, error)
	UpdateProject(context.Context, view.Actor, string, int64, view.ProjectPatch) (view.Project, error)
	DeleteProject(context.Context, view.Actor, string, int64) error
}

type Preferences interface {
	GetPreference(context.Context, view.Actor) (view.Preference, error)
	PutPreference(context.Context, view.Actor, string, int64) (view.Preference, error)
	ClearPreference(context.Context, view.Actor, int64) (view.Preference, error)
}

type IdentityReader interface {
	Identity(context.Context, view.Actor) (view.Identity, error)
}
