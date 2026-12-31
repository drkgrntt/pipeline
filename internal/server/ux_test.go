package server_test

import (
	"net/url"
	"strings"
	"testing"
	"time"

	"pipeline/internal/server"
	"pipeline/internal/testutil"

	"pipeline/internal/server/deps"
)

func contains(t *testing.T, where, page, want string, yes bool) {
	t.Helper()
	if strings.Contains(page, want) != yes {
		t.Errorf("%s: contains %q = %v, want %v", where, want, !yes, yes)
	}
}

// The clock is set to a moment that is already tomorrow in the app's zone.
func TestNewRemindersDefaultToToday(t *testing.T) {
	d := deps.New(testutil.NewDB(t), true, time.FixedZone("ahead", 12*60*60))
	now := time.Date(2030, 3, 4, 13, 0, 0, 0, time.UTC)
	d.Now = func() time.Time { return now }
	app, err := server.New(d, base)
	if err != nil {
		t.Fatal(err)
	}
	res, _ := do(t, app, "POST", "/login", opts{form: addUser(t, d)})
	c := client{t, app, cookieFrom(res).Value}

	const want = `id="due_on" name="due_on" type="date" value="2030-03-05"`
	c.get("/reminders", want, `min="1900-01-01"`, `max="2100-12-31"`)
	company := c.post("/companies", url.Values{"name": {"Acme"}})
	c.get(company, want)

	// An existing reminder keeps its own date.
	c.post("/reminders", url.Values{"due_on": {"2030-01-02"}, "note": {"Call"}})
	page := c.get("/reminders")
	start := strings.Index(page, `href="/reminders/`) + len(`href="`)
	edit := page[start : start+strings.Index(page[start:], `"`)]
	c.get(edit, `value="2030-01-02"`)
}

func TestAnEmptyReminderListOpensTheAddForm(t *testing.T) {
	c := signIn(t)
	contains(t, "empty", c.get("/reminders"), "<details open>", true)
	contains(t, "done view", c.get("/reminders?done=1"), "<details open>", false)
	c.post("/reminders", url.Values{"due_on": {"2030-01-02"}, "note": {"Call"}})
	contains(t, "with one", c.get("/reminders"), "<details open>", false)
}

func TestEditingAReminderReturnsToTheListItWasOpenedFrom(t *testing.T) {
	c := signIn(t)
	company := c.post("/companies", url.Values{"name": {"Acme"}})
	form := url.Values{"company_id": {idOf(company)}, "due_on": {"2000-01-02"}, "note": {"Call"}}
	c.post("/reminders", form)

	for _, x := range []struct{ page, query, back string }{
		{"/", "?from=home", "/"},
		{"/reminders", "?from=reminders", "/reminders"},
		{company, "", company},
	} {
		page := c.get(x.page)
		start := strings.Index(page, `href="/reminders/`) + len(`href="`)
		link := page[start : start+strings.Index(page[start:], `"`)]
		if !strings.HasSuffix(link, "/edit"+x.query) {
			t.Errorf("%s: edit link %q, want suffix %q", x.page, link, "/edit"+x.query)
		}
		action := strings.Replace(link, "/edit", "", 1)
		c.get(link, `action="`+action+`"`, `href="`+x.back+`">Cancel`)
		if to := c.post(action, form); to != x.back {
			t.Errorf("saved from %s: redirected to %q, want %q", x.page, to, x.back)
		}
		// A rejected save keeps the way back.
		_, body := do(t, c.app, "POST", action, opts{cookie: c.cookie, form: url.Values{"note": {"Call"}}})
		contains(t, "rejected", body, `action="`+action+`"`, true)
	}

	// An unknown origin is ignored, not echoed.
	page := c.get("/")
	start := strings.Index(page, `href="/reminders/`) + len(`href="`)
	link, _, _ := strings.Cut(page[start:start+strings.Index(page[start:], `"`)], "?")
	contains(t, "bad from", c.get(link+"?from=https://evil.example"), "evil.example", false)
}

func TestNewFormsFocusTheMainFieldAndTurnOffAutofill(t *testing.T) {
	c := signIn(t)
	company := c.post("/companies", url.Values{"name": {"Acme"}})
	contact := c.post("/contacts", url.Values{"name": {"Ann"}})
	lead := c.post("/leads", url.Values{"title": {"Deal"}, "company_id": {idOf(company)}})

	for _, x := range []struct{ new, edit string }{
		{"/companies/new", company + "/edit"},
		{"/contacts/new", contact + "/edit"},
		{"/leads/new", lead + "/edit"},
		{"/leads/new?company_id=" + idOf(company), lead + "/edit"},
	} {
		contains(t, x.new, c.get(x.new), "autofocus", true)
		contains(t, x.edit, c.get(x.edit), "autofocus", false)
	}
	// The browser would otherwise offer the user's own details for someone else.
	page := c.get("/contacts/new")
	if n := strings.Count(page, `autocomplete="off"`); n != 3 {
		t.Errorf("contact form: %d fields with autofill off, want 3", n)
	}
	c.get("/companies/new", `autocomplete="off"`, `inputmode="url"`, `autocapitalize="none"`)
}

func TestCreatingFromARecordKeepsThatRecord(t *testing.T) {
	c := signIn(t)
	company := c.post("/companies", url.Values{"name": {"Acme"}})
	contact := c.post("/contacts", url.Values{"name": {"Ann"}, "company_id": {idOf(company)}})
	selected := func(path string) string { return `value="` + idOf(path) + `" selected` }

	// The contact's company is what saving would use, so show it.
	c.get("/leads/new?contact_id="+idOf(contact), selected(contact), selected(company))

	for _, x := range []struct{ path, action, cancel string }{
		{"/leads/new?contact_id=" + idOf(contact), "/leads?contact_id=" + idOf(contact), contact},
		{"/leads/new?company_id=" + idOf(company), "/leads?company_id=" + idOf(company), company},
		{"/contacts/new?company_id=" + idOf(company), "/contacts?company_id=" + idOf(company), company},
		{"/leads/new", "/leads", "/leads"},
		{"/contacts/new", "/contacts", "/contacts"},
		{"/leads/new?company_id=nope", "/leads", "/leads"},
	} {
		c.get(x.path, `action="`+x.action+`"`, `href="`+x.cancel+`">Cancel`)
		// Still true after a rejected save.
		_, body := do(t, c.app, "POST", x.action, opts{cookie: c.cookie, form: url.Values{}})
		contains(t, "rejected "+x.action, body, `href="`+x.cancel+`">Cancel`, true)
	}
}

// Without this, saving an edit silently drops a link to an archived record.
func TestEditingKeepsAnArchivedCompanyOrContact(t *testing.T) {
	c := signIn(t)
	company := c.post("/companies", url.Values{"name": {"Old Co"}})
	person := c.post("/contacts", url.Values{"name": {"Old Ann"}, "company_id": {idOf(company)}})
	lead := c.post("/leads", url.Values{"title": {"Deal"}, "contact_id": {idOf(person)}})
	c.post(company+"/archive", url.Values{})
	c.post(person+"/archive", url.Values{})

	kept := func(path string) string { return `value="` + idOf(path) + `" selected` }
	c.get(lead+"/edit", kept(company), kept(person), "Old Co (archived)", "Old Ann (archived)")
	c.get(person+"/edit", kept(company))
}

func TestSearchingKeepsTheListFilters(t *testing.T) {
	c := signIn(t)
	hidden := func(name, value string) string {
		return `type="hidden" name="` + name + `" value="` + value + `"`
	}
	c.get("/companies?archived=1", hidden("archived", "1"))
	c.get("/contacts?archived=1", hidden("archived", "1"))
	c.get("/leads?archived=1&stage=won", hidden("archived", "1"), hidden("stage", "won"))
	c.get("/leads?stale=1&sort=idle", hidden("stale", "1"), hidden("sort", "idle"))
	for _, path := range []string{"/companies", "/contacts", "/leads"} {
		contains(t, path, c.get(path), `type="hidden"`, false)
	}
	c.get("/leads?archived=1&stage=won", `href="/leads?archived=1">All stages`)
}

// The forms look up whatever id the address names, so another org's must find nothing.
func TestCreateFormsNeverShowAnotherOrgsRecords(t *testing.T) {
	x := newTwoOrgs(t)
	for _, path := range []string{
		"/leads/new?company_id=" + x.b.company,
		"/leads/new?contact_id=" + x.b.contact,
		"/contacts/new?company_id=" + x.b.company,
	} {
		contains(t, path, x.web.get(path), "Bravo", false)
	}
}
