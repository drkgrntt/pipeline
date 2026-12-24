package contacts_test

import (
	"errors"
	"testing"

	"github.com/google/uuid"

	"pipeline/internal/activities"
	"pipeline/internal/apperr"
	"pipeline/internal/contacts"
	"pipeline/internal/leads"
	"pipeline/internal/links"
	"pipeline/internal/testutil"
)

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

func TestArchivedContactsLeaveListsAndPickersButKeepTheirPage(t *testing.T) {
	db := testutil.NewDB(t)
	ctx := testutil.OrgContext(t, db)
	keep := must(contacts.Create(ctx, db, contacts.Input{Name: "Keep"}))
	old := must(contacts.Create(ctx, db, contacts.Input{Name: "Old"}))

	if err := contacts.Archive(ctx, db, old, true); err != nil {
		t.Fatal(err)
	}
	active, _, _ := contacts.List(ctx, db, contacts.Filter{})
	if len(active) != 1 || active[0].ID != keep {
		t.Errorf("active list: %v", active)
	}
	gone, _, _ := contacts.List(ctx, db, contacts.Filter{Archived: true})
	if len(gone) != 1 || gone[0].ID != old {
		t.Errorf("archived list: %v", gone)
	}
	if opts := must(contacts.Options(ctx, db)); len(opts) != 1 || opts[0].ID != keep {
		t.Errorf("options: %v", opts)
	}
	if c := must(contacts.Get(ctx, db, old)); !c.Archived || c.Name != "Old" {
		t.Errorf("archived page: %+v", c)
	}
	if err := contacts.Archive(ctx, db, old, false); err != nil {
		t.Fatal(err)
	}
	if active, _, _ := contacts.List(ctx, db, contacts.Filter{}); len(active) != 2 {
		t.Errorf("after restore: %v", active)
	}
}

func TestArchiveOrDeleteUnknownContact(t *testing.T) {
	db := testutil.NewDB(t)
	ctx := testutil.OrgContext(t, db)
	if err := contacts.Archive(ctx, db, uuid.New(), true); !errors.Is(err, apperr.ErrNotFound) {
		t.Errorf("archive: %v", err)
	}
	if err := contacts.Delete(ctx, db, uuid.New()); !errors.Is(err, apperr.ErrNotFound) {
		t.Errorf("delete: %v", err)
	}
}

func TestDeleteAnEmptyContact(t *testing.T) {
	db := testutil.NewDB(t)
	ctx := testutil.OrgContext(t, db)
	id := must(contacts.Create(ctx, db, contacts.Input{Name: "Empty"}))
	if err := contacts.Delete(ctx, db, id); err != nil {
		t.Fatal(err)
	}
	if _, err := contacts.Get(ctx, db, id); !errors.Is(err, apperr.ErrNotFound) {
		t.Errorf("after delete: %v", err)
	}
}

func TestDeleteRefusesAContactWithSomethingAttached(t *testing.T) {
	db := testutil.NewDB(t)
	ctx := testutil.OrgContext(t, db)
	withLead := must(contacts.Create(ctx, db, contacts.Input{Name: "Has lead"}))
	withNote := must(contacts.Create(ctx, db, contacts.Input{Name: "Has note"}))
	must(leads.Create(ctx, db, leads.Input{ContactID: links.ID(withLead), Title: "Site"}))
	must(activities.AddNote(ctx, db, links.Contact(withNote), "Met at church"))

	for _, id := range []uuid.UUID{withLead, withNote} {
		err := contacts.Delete(ctx, db, id)
		if _, ok := apperr.Message(err); !ok {
			t.Errorf("err = %v, want a message for the user", err)
		}
		if _, err := contacts.Get(ctx, db, id); err != nil {
			t.Errorf("contact was deleted anyway: %v", err)
		}
	}
}
