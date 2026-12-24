package reminders_test

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"pipeline/internal/activities"
	"pipeline/internal/apperr"
	"pipeline/internal/companies"
	"pipeline/internal/contacts"
	"pipeline/internal/dates"
	"pipeline/internal/leads"
	"pipeline/internal/links"
	"pipeline/internal/reminders"
	"pipeline/internal/testutil"
)

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

// A company's page shows what belongs to its contacts and leads, and nothing
// belonging to anyone else.
func TestRemindersAndNotesFollowTheRecord(t *testing.T) {
	db := testutil.NewDB(t)
	ctx := testutil.OrgContext(t, db)
	co := must(companies.Create(ctx, db, companies.Input{Name: "Acme"}))
	ann := must(contacts.Create(ctx, db, contacts.Input{Name: "Ann", CompanyID: links.ID(co)}))
	lead := must(leads.Create(ctx, db, leads.Input{ContactID: links.ID(ann), Title: "Site"}))
	other := must(companies.Create(ctx, db, companies.Input{Name: "Zed"}))

	day := dates.New(2026, 1, 1)
	for i, r := range []struct {
		ref  links.Ref
		name string
	}{
		{links.Company(co), "company"}, {links.Contact(ann), "contact"}, {links.Lead(lead), "lead"},
		{links.Company(other), "other"}, {links.Ref{}, "loose"},
	} {
		must(reminders.Create(ctx, db, reminders.Input{Ref: r.ref, DueOn: day.AddDays(i), Note: r.name}))
		if r.ref != (links.Ref{}) {
			must(activities.AddNote(ctx, db, r.ref, r.name))
		}
	}

	for name, c := range map[string]struct {
		ref  links.Ref
		want []string // in due order
	}{
		"company": {links.Company(co), []string{"company", "contact", "lead"}},
		"contact": {links.Contact(ann), []string{"contact", "lead"}},
		"lead":    {links.Lead(lead), []string{"lead"}},
		"all":     {links.Ref{}, []string{"company", "contact", "lead", "other", "loose"}},
	} {
		list, _, err := reminders.List(ctx, db, c.ref, false)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, r := range list {
			got = append(got, r.Note)
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%s reminders: %v", name, got)
		}
		if c.ref == (links.Ref{}) {
			continue
		}
		notes, _, err := activities.Timeline(ctx, db, c.ref)
		if err != nil {
			t.Fatal(err)
		}
		if len(notes) != len(c.want) {
			t.Errorf("%s notes: %+v", name, notes)
		}
	}
}

func TestDoneAndReopen(t *testing.T) {
	db := testutil.NewDB(t)
	ctx := testutil.OrgContext(t, db)
	id := must(reminders.Create(ctx, db, reminders.Input{DueOn: dates.New(2026, 3, 1), Note: "call"}))
	count := func(done bool) int {
		list, _, err := reminders.List(ctx, db, links.Ref{}, done)
		if err != nil {
			t.Fatal(err)
		}
		return len(list)
	}
	if err := reminders.SetDone(ctx, db, id, true, time.Now()); err != nil {
		t.Fatal(err)
	}
	if count(false) != 0 || count(true) != 1 {
		t.Fatal("not marked done")
	}
	if err := reminders.SetDone(ctx, db, id, false, time.Now()); err != nil {
		t.Fatal(err)
	}
	if count(false) != 1 || count(true) != 0 {
		t.Fatal("not reopened")
	}
	if err := reminders.SetDone(ctx, db, uuid.New(), true, time.Now()); !errors.Is(err, apperr.ErrNotFound) {
		t.Errorf("missing: %v", err)
	}
	for _, in := range []reminders.Input{{Note: "no date"}, {DueOn: dates.New(2026, 3, 1)}} {
		_, err := reminders.Create(ctx, db, in)
		if _, ok := apperr.Message(err); !ok {
			t.Errorf("%+v: %v", in, err)
		}
	}
}

func TestContactEmail(t *testing.T) {
	db := testutil.NewDB(t)
	ctx := testutil.OrgContext(t, db)
	for _, bad := range []string{"nope", "Ann <a@b.co>"} {
		_, err := contacts.Create(ctx, db, contacts.Input{Name: "Ann", Email: bad})
		if _, ok := apperr.Message(err); !ok {
			t.Errorf("%q: %v", bad, err)
		}
	}
}
