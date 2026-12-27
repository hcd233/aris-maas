package memory_test

import (
	"testing"

	"github.com/hcd233/aris-mass/internal/application/apikey/command"
	"github.com/hcd233/aris-mass/internal/application/apikey/port"
	repo "github.com/hcd233/aris-mass/internal/infrastructure/repository"
)

func TestMemoryAccessOwnerOnly(t *testing.T) {
	t.Parallel()
	db := databaseFor(t)
	a, b := actor(t, db, "off"), actor(t, db, "off")
	h := command.NewUpdateMemoryAccessHandler(repo.NewMemoryAccessWriter(db))
	cmd := port.UpdateMemoryAccessCommand{RequesterID: b.UserID, KeyID: a.KeyID, Access: "write"}
	if h.Handle(t.Context(), cmd) == nil {
		t.Fatal("cross-account edit")
	}
	cmd.RequesterID = a.UserID
	cmd.Access = "unknown"
	if h.Handle(t.Context(), cmd) == nil {
		t.Fatal("unknown access")
	}
	cmd.Access = "read"
	must(t, h.Handle(t.Context(), cmd))
	me, e := repo.NewMemoryStore(db).Identity(t.Context(), a)
	must(t, e)
	if me.MemoryAccess != "read" {
		t.Fatal(me)
	}
}
