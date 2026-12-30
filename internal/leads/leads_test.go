package leads_test

import (
	"database/sql"
	"errors"
	"testing"

	"github.com/google/uuid"

	"pipeline/internal/activities"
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

func TestStageChangesAreLogged(t *testing.T) {
	db := testutil.NewDB(t)
	ctx := testutil.OrgContext(t, db)
	co := must(companies.Create(ctx, db, companies.Input{Name: "Acme"}))
	id := must(leads.Create(ctx, db, leads.Input{CompanyID: links.ID(co), Title: "Site"}))
	log := func() (bodies []string) {
		list, _, err := activities.Timeline(ctx, db, links.Lead(id))
		if err != nil {
			t.Fatal(err)
		}
		for _, a := range list {
			bodies = append(bodies, a.Body)
		}
		return bodies
	}

	if l := must(leads.Get(ctx, db, id)); l.Stage != "new" || l.ValueCents != nil || len(log()) != 0 {
		t.Fatalf("new lead: %+v %v", l, log())
	}
	if err := leads.SetStage(ctx, db, id, "proposal"); err != nil {
		t.Fatal(err)
	}
	// Setting the same stage again is not a change.
	if err := leads.SetStage(ctx, db, id, "proposal"); err != nil {
		t.Fatal(err)
	}
	// An update with no stage keeps it.
	if err := leads.Update(ctx, db, id, leads.Input{CompanyID: links.ID(co), Title: "Site v2"}); err != nil {
		t.Fatal(err)
	}
	if got := log(); len(got) != 1 || got[0] != "Stage changed from new to proposal" {
		t.Fatalf("log: %v", got)
	}
	if l := must(leads.Get(ctx, db, id)); l.Stage != "proposal" || l.Title != "Site v2" {
		t.Fatalf("after update: %+v", l)
	}
	if err := leads.Update(ctx, db, id, leads.Input{CompanyID: links.ID(co), Title: "Site", Stage: "won"}); err != nil {
		t.Fatal(err)
	}
	if got := log(); len(got) != 2 {
		t.Errorf("update with a stage: %v", got)
	}

	list, _, _ := activities.Timeline(ctx, db, links.Lead(id))
	if err := activities.UpdateNote(ctx, db, list[0].ID, "rewritten"); !errors.Is(err, apperr.ErrNotFound) {
		t.Errorf("an automatic entry was editable: %v", err)
	}
}

func TestLeadRules(t *testing.T) {
	db := testutil.NewDB(t)
	ctx := testutil.OrgContext(t, db)
	co := must(companies.Create(ctx, db, companies.Input{Name: "Acme"}))
	person := must(contacts.Create(ctx, db, contacts.Input{Name: "Ann", CompanyID: links.ID(co)}))
	negative := int64(-1)

	for name, in := range map[string]leads.Input{
		"nobody":          {Title: "x"},
		"no title":        {CompanyID: links.ID(co), Title: " "},
		"bad stage":       {CompanyID: links.ID(co), Title: "x", Stage: "maybe"},
		"negative value":  {CompanyID: links.ID(co), Title: "x", ValueCents: &negative},
		"missing company": {CompanyID: links.ID(uuid.New()), Title: "x"},
	} {
		_, err := leads.Create(ctx, db, in)
		if _, ok := apperr.Message(err); !ok {
			t.Errorf("%s: %v", name, err)
		}
	}

	id := must(leads.Create(ctx, db, leads.Input{ContactID: links.ID(person), Title: "Via Ann"}))
	if l := must(leads.Get(ctx, db, id)); l.CompanyID != links.ID(co) || l.Company != "Acme" {
		t.Errorf("contact's company not filled in: %+v", l)
	}
	if err := leads.SetStage(ctx, db, uuid.New(), "won"); !errors.Is(err, apperr.ErrNotFound) {
		t.Errorf("missing lead: %v", err)
	}
}

func TestListAndTotals(t *testing.T) {
	db := testutil.NewDB(t)
	ctx := testutil.OrgContext(t, db)
	co := must(companies.Create(ctx, db, companies.Input{Name: "Acme"}))
	other := must(companies.Create(ctx, db, companies.Input{Name: "Zed"}))
	value := int64(150000)
	must(leads.Create(ctx, db, leads.Input{CompanyID: links.ID(co), Title: "100% new", ValueCents: &value}))
	must(leads.Create(ctx, db, leads.Input{CompanyID: links.ID(other), Title: "1000 pages", Stage: "won"}))

	count := func(f leads.Filter) int {
		list, _, err := leads.List(ctx, db, f)
		if err != nil {
			t.Fatal(err)
		}
		return len(list)
	}
	for name, c := range map[string]struct {
		f    leads.Filter
		want int
	}{
		"all":             {leads.Filter{}, 2},
		"literal percent": {leads.Filter{Query: "100%"}, 1},
		"company name":    {leads.Filter{Query: "zed"}, 1},
		"stage":           {leads.Filter{Stage: "won"}, 1},
		"company":         {leads.Filter{CompanyID: links.ID(co)}, 1},
		"no match":        {leads.Filter{Query: "nothing"}, 0},
	} {
		if got := count(c.f); got != c.want {
			t.Errorf("%s: %d, want %d", name, got, c.want)
		}
	}

	totals := must(leads.Totals(ctx, db))
	if len(totals) != 6 || totals[0] != (leads.StageTotal{Stage: "new", Count: 1, ValueCents: 150000}) ||
		totals[1].Count != 0 || totals[4].Count != 1 {
		t.Errorf("totals: %+v", totals)
	}
}

func TestArchivedLeadsLeaveListsAndTotalsButKeepTheirPage(t *testing.T) {
	db := testutil.NewDB(t)
	ctx := testutil.OrgContext(t, db)
	co := must(companies.Create(ctx, db, companies.Input{Name: "Acme"}))
	keep := must(leads.Create(ctx, db, leads.Input{CompanyID: links.ID(co), Title: "Keep"}))
	old := must(leads.Create(ctx, db, leads.Input{CompanyID: links.ID(co), Title: "Old"}))

	if err := leads.Archive(ctx, db, old, true); err != nil {
		t.Fatal(err)
	}
	active, _, _ := leads.List(ctx, db, leads.Filter{})
	if len(active) != 1 || active[0].ID != keep {
		t.Errorf("active list: %v", active)
	}
	gone, _, _ := leads.List(ctx, db, leads.Filter{Archived: true})
	if len(gone) != 1 || gone[0].ID != old {
		t.Errorf("archived list: %v", gone)
	}
	totals := must(leads.Totals(ctx, db))
	if totals[0].Stage != "new" || totals[0].Count != 1 {
		t.Errorf("totals still count the archived lead: %+v", totals[0])
	}
	if l := must(leads.Get(ctx, db, old)); !l.Archived || l.Title != "Old" {
		t.Errorf("archived page: %+v", l)
	}
	if err := leads.Archive(ctx, db, old, false); err != nil {
		t.Fatal(err)
	}
	if active, _, _ := leads.List(ctx, db, leads.Filter{}); len(active) != 2 {
		t.Errorf("after restore: %v", active)
	}
}

func TestArchiveOrDeleteUnknownLead(t *testing.T) {
	db := testutil.NewDB(t)
	ctx := testutil.OrgContext(t, db)
	if err := leads.Archive(ctx, db, uuid.New(), true); !errors.Is(err, apperr.ErrNotFound) {
		t.Errorf("archive: %v", err)
	}
	if err := leads.Delete(ctx, db, uuid.New()); !errors.Is(err, apperr.ErrNotFound) {
		t.Errorf("delete: %v", err)
	}
}

func TestDeleteALeadOnlyWhenNothingIsAttached(t *testing.T) {
	db := testutil.NewDB(t)
	ctx := testutil.OrgContext(t, db)
	co := must(companies.Create(ctx, db, companies.Input{Name: "Acme"}))
	empty := must(leads.Create(ctx, db, leads.Input{CompanyID: links.ID(co), Title: "Empty"}))
	moved := must(leads.Create(ctx, db, leads.Input{CompanyID: links.ID(co), Title: "Moved"}))
	noted := must(leads.Create(ctx, db, leads.Input{CompanyID: links.ID(co), Title: "Noted"}))
	must(activities.AddNote(ctx, db, links.Lead(noted), "Called"))
	if err := leads.SetStage(ctx, db, moved, "contacted"); err != nil { // logs a stage change
		t.Fatal(err)
	}

	if err := leads.Delete(ctx, db, empty); err != nil {
		t.Fatal(err)
	}
	if _, err := leads.Get(ctx, db, empty); !errors.Is(err, apperr.ErrNotFound) {
		t.Errorf("after delete: %v", err)
	}
	for _, id := range []uuid.UUID{moved, noted} {
		if _, ok := apperr.Message(leads.Delete(ctx, db, id)); !ok {
			t.Errorf("lead %s: want a message for the user", id)
		}
		if _, err := leads.Get(ctx, db, id); err != nil {
			t.Errorf("lead was deleted anyway: %v", err)
		}
	}
}

// backdate moves a lead's own timestamps and its log entries into the past.
func backdate(t *testing.T, db *sql.DB, lead uuid.UUID, days int) {
	t.Helper()
	if _, err := db.Exec(`UPDATE leads SET updated_at = now() - make_interval(days => $2) WHERE id = $1`, lead, days); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE activities SET created_at = now() - make_interval(days => $2),
		updated_at = now() - make_interval(days => $2) WHERE lead_id = $1`, lead, days); err != nil {
		t.Fatal(err)
	}
}

func TestIdleDaysAndStaleFilter(t *testing.T) {
	db := testutil.NewDB(t)
	ctx := testutil.OrgContext(t, db)
	co := must(companies.Create(ctx, db, companies.Input{Name: "Acme"}))
	mk := func(title, stage string, idle int) uuid.UUID {
		id := must(leads.Create(ctx, db, leads.Input{CompanyID: links.ID(co), Title: title, Stage: stage}))
		backdate(t, db, id, idle)
		return id
	}
	fresh := mk("Fresh", "new", 2)
	quiet := mk("Quiet", "contacted", 20)
	dead := mk("Dead", "qualified", 90)
	won := mk("Won long ago", "won", 400)
	noted := mk("Old but noted", "proposal", 60)
	// A note made today makes an old lead active again.
	must(activities.AddNote(ctx, db, links.Lead(noted), "Called back"))

	days := func(id uuid.UUID) int { return must(leads.Get(ctx, db, id)).IdleDays }
	for name, c := range map[string]struct {
		id   uuid.UUID
		want int
	}{
		"fresh": {fresh, 2}, "quiet": {quiet, 20}, "dead": {dead, 90}, "noted": {noted, 0},
	} {
		if got := days(c.id); got != c.want {
			t.Errorf("%s: %d idle days, want %d", name, got, c.want)
		}
	}
	if l := must(leads.Get(ctx, db, quiet)); !l.Stale() || must(leads.Get(ctx, db, fresh)).Stale() ||
		must(leads.Get(ctx, db, won)).Stale() || must(leads.Get(ctx, db, noted)).Stale() {
		t.Error("only open leads idle past the threshold are stale")
	}

	// An old note counts as activity: the lead itself is older, the note is newer.
	if _, err := db.Exec(`UPDATE leads SET updated_at = now() - interval '100 days' WHERE id = $1`, dead); err != nil {
		t.Fatal(err)
	}
	must(activities.AddNote(ctx, db, links.Lead(dead), "Emailed"))
	if _, err := db.Exec(`UPDATE activities SET created_at = now() - interval '30 days', updated_at = now() - interval '30 days' WHERE lead_id = $1`, dead); err != nil {
		t.Fatal(err)
	}
	if got := days(dead); got != 30 {
		t.Errorf("a 30-day-old note on a 100-day-old lead: %d idle days, want 30", got)
	}

	stale, _, err := leads.List(ctx, db, leads.Filter{StaleOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	var titles []string
	for _, l := range stale {
		titles = append(titles, l.Title)
	}
	// Quiet (20) and Dead (30), longest idle first; won and active leads are out.
	if len(titles) != 2 || titles[0] != "Dead" || titles[1] != "Quiet" {
		t.Errorf("stale list: %v", titles)
	}

	byIdle, _, _ := leads.List(ctx, db, leads.Filter{Sort: leads.SortIdle})
	if len(byIdle) != 5 || byIdle[0].Title != "Won long ago" || byIdle[4].Title != "Old but noted" {
		t.Errorf("sorted by idle: %v", byIdle)
	}
	if _, _, err := leads.List(ctx, db, leads.Filter{Sort: "title; DROP"}); err == nil {
		t.Error("unknown sort accepted")
	}
}

func TestStageChangeAndEditsResetTheClock(t *testing.T) {
	db := testutil.NewDB(t)
	ctx := testutil.OrgContext(t, db)
	co := must(companies.Create(ctx, db, companies.Input{Name: "Acme"}))
	id := must(leads.Create(ctx, db, leads.Input{CompanyID: links.ID(co), Title: "Site"}))
	backdate(t, db, id, 40)
	if got := must(leads.Get(ctx, db, id)).IdleDays; got != 40 {
		t.Fatalf("setup: %d", got)
	}
	if err := leads.SetStage(ctx, db, id, "contacted"); err != nil {
		t.Fatal(err)
	}
	if got := must(leads.Get(ctx, db, id)).IdleDays; got != 0 {
		t.Errorf("after a stage change: %d", got)
	}
	backdate(t, db, id, 40)
	if err := leads.Update(ctx, db, id, leads.Input{CompanyID: links.ID(co), Title: "Site v2"}); err != nil {
		t.Fatal(err)
	}
	if got := must(leads.Get(ctx, db, id)).IdleDays; got != 0 {
		t.Errorf("after an edit: %d", got)
	}
}
