package companies_test

import (
	"errors"
	"testing"

	"github.com/google/uuid"

	"pipeline/internal/apperr"
	"pipeline/internal/companies"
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

func names(list []companies.Company) (out []string) {
	for _, c := range list {
		out = append(out, c.Name)
	}
	return out
}

func TestArchivedCompaniesLeaveListsAndPickersButKeepTheirPage(t *testing.T) {
	db := testutil.NewDB(t)
	ctx := testutil.OrgContext(t, db)
	keep := must(companies.Create(ctx, db, companies.Input{Name: "Keep"}))
	old := must(companies.Create(ctx, db, companies.Input{Name: "Old"}))

	if err := companies.Archive(ctx, db, old, true); err != nil {
		t.Fatal(err)
	}
	if got := names(must2(companies.List(ctx, db, ""))); len(got) != 1 || got[0] != "Keep" {
		t.Errorf("active list: %v", got)
	}
	if got := names(must2(companies.ListArchived(ctx, db, ""))); len(got) != 1 || got[0] != "Old" {
		t.Errorf("archived list: %v", got)
	}
	if opts := must(companies.Options(ctx, db)); len(opts) != 1 || opts[0].ID != keep {
		t.Errorf("options: %v", opts)
	}
	if c := must(companies.Get(ctx, db, old)); !c.Archived || c.Name != "Old" {
		t.Errorf("archived page: %+v", c)
	}

	if err := companies.Archive(ctx, db, old, false); err != nil {
		t.Fatal(err)
	}
	if got := names(must2(companies.List(ctx, db, ""))); len(got) != 2 {
		t.Errorf("after restore: %v", got)
	}
	if c := must(companies.Get(ctx, db, old)); c.Archived {
		t.Error("still archived after restore")
	}
}

func must2(list []companies.Company, _ bool, err error) []companies.Company {
	if err != nil {
		panic(err)
	}
	return list
}

func TestArchiveUnknownCompany(t *testing.T) {
	db := testutil.NewDB(t)
	if err := companies.Archive(testutil.OrgContext(t, db), db, uuid.New(), true); !errors.Is(err, apperr.ErrNotFound) {
		t.Errorf("err = %v, want not found", err)
	}
}

func TestDeleteAnEmptyCompany(t *testing.T) {
	db := testutil.NewDB(t)
	ctx := testutil.OrgContext(t, db)
	id := must(companies.Create(ctx, db, companies.Input{Name: "Empty"}))
	if err := companies.Delete(ctx, db, id); err != nil {
		t.Fatal(err)
	}
	if _, err := companies.Get(ctx, db, id); !errors.Is(err, apperr.ErrNotFound) {
		t.Errorf("after delete: %v", err)
	}
	if err := companies.Delete(ctx, db, id); !errors.Is(err, apperr.ErrNotFound) {
		t.Errorf("deleting twice: %v", err)
	}
}

func TestDeleteRefusesACompanyWithSomethingAttached(t *testing.T) {
	db := testutil.NewDB(t)
	ctx := testutil.OrgContext(t, db)
	mk := func(name string) uuid.UUID { return must(companies.Create(ctx, db, companies.Input{Name: name})) }

	withContact, withLead := mk("Has contact"), mk("Has lead")
	must(contacts.Create(ctx, db, contacts.Input{CompanyID: links.ID(withContact), Name: "Ann"}))
	must(leads.Create(ctx, db, leads.Input{CompanyID: links.ID(withLead), Title: "Site"}))

	for _, id := range []uuid.UUID{withContact, withLead} {
		err := companies.Delete(ctx, db, id)
		if _, ok := apperr.Message(err); !ok {
			t.Errorf("err = %v, want a message for the user", err)
		}
		if _, err := companies.Get(ctx, db, id); err != nil {
			t.Errorf("company was deleted anyway: %v", err)
		}
	}
}
