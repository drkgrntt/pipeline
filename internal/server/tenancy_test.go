package server_test

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/drkgrntt/appkit/mcpauth"
	"github.com/google/uuid"

	"pipeline/internal/apitokens"
	"pipeline/internal/orgctx"
	"pipeline/internal/server/deps"
)

// Two orgs, each with one record of every kind. Everything in org B has the
// word "Bravo" in it, and everything in org A has "Alpha", so a leak shows up
// as text. The user signs in to org A and must never see or change org B.

type orgData struct {
	org, company, contact, lead, note, reminder, token string
	user                                               string // an owner of the org who can sign in nowhere (set for org B only)
}

type twoOrgs struct {
	t    *testing.T
	d    deps.Deps
	a, b orgData
	web  client // signed in as a user of org A only
}

func seed(t *testing.T, d deps.Deps, word string) orgData {
	t.Helper()
	var o orgData
	one := func(dest *string, q string, args ...any) {
		t.Helper()
		if err := d.DB.QueryRow(q, args...).Scan(dest); err != nil {
			t.Fatalf("seed %s: %v", word, err)
		}
	}
	one(&o.org, `INSERT INTO orgs (name) VALUES ($1) RETURNING id`, word+" Org")
	one(&o.company, `INSERT INTO companies (org_id, name) VALUES ($1, $2) RETURNING id`, o.org, word+" Co")
	one(&o.contact, `INSERT INTO contacts (org_id, company_id, name) VALUES ($1, $2, $3) RETURNING id`, o.org, o.company, word+" Contact")
	one(&o.lead, `INSERT INTO leads (org_id, company_id, title) VALUES ($1, $2, $3) RETURNING id`, o.org, o.company, word+" Deal")
	one(&o.note, `INSERT INTO activities (org_id, lead_id, kind, body) VALUES ($1, $2, 'note', $3) RETURNING id`, o.org, o.lead, word+" note")
	one(&o.reminder, `INSERT INTO reminders (org_id, lead_id, due_on, note) VALUES ($1, $2, '2000-01-01', $3) RETURNING id`, o.org, o.lead, word+" reminder")
	one(&o.token, `INSERT INTO api_tokens (org_id, name, token_hash, can_write) VALUES ($1, $2, $3, true) RETURNING id`, o.org, word+" token", word+"-hash")
	return o
}

func newTwoOrgs(t *testing.T) twoOrgs {
	t.Helper()
	app, d := newApp(t)
	x := twoOrgs{t: t, d: d, a: seed(t, d, "Alpha"), b: seed(t, d, "Bravo")}

	form := addLogin(t, d) // a@b.co, made a member of org A only below
	// Bob never signs in, so he is inserted directly.
	if _, err := d.DB.Exec(`INSERT INTO users (email, password_hash) VALUES ('bob@b.co', 'unused')`); err != nil {
		t.Fatal(err)
	}
	if err := d.DB.QueryRow(`SELECT id FROM users WHERE email = 'bob@b.co'`).Scan(&x.b.user); err != nil {
		t.Fatal(err)
	}
	for email, org := range map[string]string{"a@b.co": x.a.org, "bob@b.co": x.b.org} {
		if _, err := d.DB.Exec(`INSERT INTO memberships (user_id, org_id, role)
			SELECT id, $1, 'owner' FROM users WHERE email = $2`, org, email); err != nil {
			t.Fatal(err)
		}
	}
	res, _ := do(t, app, "POST", "/login", opts{form: form})
	if cookieFrom(res) == nil {
		t.Fatalf("login: %d", res.StatusCode)
	}
	x.web = client{t, app, cookieFrom(res).Value}
	return x
}

// tokenFor makes an API token that belongs to one org.
func (x twoOrgs) tokenFor(org, name string, canWrite bool) string {
	x.t.Helper()
	secret, err := apitokens.Create(orgctx.With(context.Background(), uuid.MustParse(org)), x.d.DB, name, canWrite, uuid.Nil)
	if err != nil {
		x.t.Fatal(err)
	}
	return secret
}

// fingerprint is a hash of every row an org owns, so any change to org B's
// data, however small, shows up.
func (x twoOrgs) fingerprint(org string) string {
	x.t.Helper()
	var all []string
	for _, table := range []string{"companies", "contacts", "leads", "reminders", "activities", "api_tokens"} {
		var s *string
		q := `SELECT md5(string_agg(t::text, '|' ORDER BY t.id)) FROM ` + table + ` t WHERE t.org_id = $1`
		if err := x.d.DB.QueryRow(q, org).Scan(&s); err != nil {
			x.t.Fatal(err)
		}
		if s != nil {
			all = append(all, table+"="+*s)
		}
	}
	return strings.Join(all, ",")
}

// references counts rows anywhere that point at one of org B's records.
func (x twoOrgs) references() int {
	x.t.Helper()
	var n int
	err := x.d.DB.QueryRow(`SELECT
		(SELECT count(*) FROM contacts   WHERE company_id = $1 OR id = $1)
		+ (SELECT count(*) FROM leads      WHERE company_id = $1 OR contact_id = $2)
		+ (SELECT count(*) FROM reminders  WHERE lead_id = $3 OR contact_id = $2 OR company_id = $1)
		+ (SELECT count(*) FROM activities WHERE lead_id = $3 OR contact_id = $2 OR company_id = $1)`,
		x.b.company, x.b.contact, x.b.lead).Scan(&n)
	if err != nil {
		x.t.Fatal(err)
	}
	return n
}

// crossTenantRoutes is every route that takes an :id, with the form that makes
// the request valid, so only the other org's id can make it fail. The route
// walk below fails if a new :id route is missing from this table.
func (x twoOrgs) crossTenantRoutes() map[string]struct {
	id   string
	form url.Values
} {
	type r = struct {
		id   string
		form url.Values
	}
	mine := x.a.company
	return map[string]r{
		"GET /companies/:id":            {x.b.company, nil},
		"GET /companies/:id/edit":       {x.b.company, nil},
		"POST /companies/:id":           {x.b.company, url.Values{"name": {"Hijacked"}}},
		"POST /companies/:id/archive":   {x.b.company, url.Values{}},
		"POST /companies/:id/unarchive": {x.b.company, url.Values{}},
		"GET /companies/:id/delete":     {x.b.company, nil},
		"POST /companies/:id/delete":    {x.b.company, url.Values{}},

		"GET /contacts/:id":            {x.b.contact, nil},
		"GET /contacts/:id/edit":       {x.b.contact, nil},
		"POST /contacts/:id":           {x.b.contact, url.Values{"name": {"Hijacked"}}},
		"POST /contacts/:id/archive":   {x.b.contact, url.Values{}},
		"POST /contacts/:id/unarchive": {x.b.contact, url.Values{}},
		"GET /contacts/:id/delete":     {x.b.contact, nil},
		"POST /contacts/:id/delete":    {x.b.contact, url.Values{}},

		"GET /leads/:id":            {x.b.lead, nil},
		"GET /leads/:id/edit":       {x.b.lead, nil},
		"POST /leads/:id":           {x.b.lead, url.Values{"title": {"Hijacked"}, "company_id": {mine}, "stage": {"won"}}},
		"POST /leads/:id/stage":     {x.b.lead, url.Values{"stage": {"won"}}},
		"POST /leads/:id/archive":   {x.b.lead, url.Values{}},
		"POST /leads/:id/unarchive": {x.b.lead, url.Values{}},
		"GET /leads/:id/delete":     {x.b.lead, nil},
		"POST /leads/:id/delete":    {x.b.lead, url.Values{}},

		"GET /reminders/:id/edit":    {x.b.reminder, nil},
		"POST /reminders/:id":        {x.b.reminder, url.Values{"due_on": {"2030-01-01"}, "note": {"Hijacked"}}},
		"POST /reminders/:id/done":   {x.b.reminder, url.Values{}},
		"POST /reminders/:id/reopen": {x.b.reminder, url.Values{}},

		"GET /notes/:id/edit": {x.b.note, nil},
		"POST /notes/:id":     {x.b.note, url.Values{"body": {"Hijacked"}}},

		"GET /tokens/:id/revoke":  {x.b.token, nil},
		"POST /tokens/:id/revoke": {x.b.token, url.Values{}},

		"GET /members/:id/remove":  {x.b.user, nil},
		"POST /members/:id/remove": {x.b.user, url.Values{}},
		"POST /members/:id/role":   {x.b.user, url.Values{"role": {"member"}}},

		// Email is off here, so this is a 404 whatever the id is.
		// TestAnotherOrgCannotRevokeAnInvite is the real check, with email on.
		"POST /settings/invites/:id/revoke": {x.b.user, url.Values{}},

		// No such connection in org A, whatever the id is.
		// TestOAuthSettingsAndDisconnect tries org B's real one.
		"POST /settings/connected-apps/:id/revoke": {x.b.user, url.Values{}},
	}
}

func TestOneOrgCannotReachAnothersRecordsByID(t *testing.T) {
	x := newTwoOrgs(t)
	before := x.fingerprint(x.b.org)
	if before == "" {
		t.Fatal("org B has no data to protect")
	}
	for route, r := range x.crossTenantRoutes() {
		method, pattern, _ := strings.Cut(route, " ")
		path := strings.Replace(pattern, ":id", r.id, 1)
		res, body := do(t, x.web.app, method, path, opts{cookie: x.web.cookie, form: r.form})
		// Another org's id must look exactly like an id that does not exist.
		if res.StatusCode != http.StatusNotFound {
			t.Errorf("%s: %d, want 404", route, res.StatusCode)
		}
		if strings.Contains(body, "Bravo") {
			t.Errorf("%s: the response shows org B's data", route)
		}
	}
	if after := x.fingerprint(x.b.org); after != before {
		t.Errorf("org B's data changed:\n before %s\n after  %s", before, after)
	}
}

// Without this, an app that answers 404 to everything would pass the test above.
func TestTheOwnOrgStillWorks(t *testing.T) {
	x := newTwoOrgs(t)
	for _, path := range []string{
		"/companies/" + x.a.company, "/companies/" + x.a.company + "/edit",
		"/contacts/" + x.a.contact, "/leads/" + x.a.lead, "/reminders/" + x.a.reminder + "/edit",
		"/notes/" + x.a.note + "/edit", "/",
	} {
		x.web.get(path, "Alpha")
	}
	x.web.get("/search?q=Alpha", "Alpha Co", "Alpha Deal", "Alpha note")
	x.web.get("/reminders", "Alpha reminder")
}

func TestOneOrgCannotSeeAnothersRecordsInListsOrSearch(t *testing.T) {
	x := newTwoOrgs(t)
	for _, path := range []string{
		"/", "/companies", "/companies?archived=1", "/contacts", "/contacts?archived=1",
		"/leads", "/leads?archived=1", "/leads?stage=new", "/reminders", "/reminders?done=1",
		"/search?q=Bravo", "/search?q=bravo+note", "/companies?q=Bravo", "/contacts?q=Bravo",
		"/contacts/new", "/leads/new", "/tokens", "/members",
	} {
		body := x.web.get(path)
		// A search page echoes the words typed into it, so look for B's
		// records by their full names, not for the word "Bravo".
		for _, leak := range []string{"Bravo Co", "Bravo Contact", "Bravo Deal", "Bravo note", "Bravo reminder"} {
			if strings.Contains(body, leak) {
				t.Errorf("GET %s shows org B's data (%s)", path, leak)
			}
		}
	}
}

// A record may only point at records in its own org (rule 5). The foreign key
// alone would accept another org's id.
func TestOneOrgCannotAttachToAnothersRecords(t *testing.T) {
	x := newTwoOrgs(t)
	before, refs := x.fingerprint(x.b.org), x.references()
	for name, r := range map[string]struct {
		path string
		form url.Values
	}{
		"contact on their company":  {"/contacts", url.Values{"name": {"Mine"}, "company_id": {x.b.company}}},
		"lead on their company":     {"/leads", url.Values{"title": {"Mine"}, "company_id": {x.b.company}}},
		"lead on their contact":     {"/leads", url.Values{"title": {"Mine"}, "contact_id": {x.b.contact}}},
		"note on their lead":        {"/notes", url.Values{"lead_id": {x.b.lead}, "body": {"Mine"}}},
		"note on their company":     {"/notes", url.Values{"company_id": {x.b.company}, "body": {"Mine"}}},
		"reminder on their lead":    {"/reminders", url.Values{"lead_id": {x.b.lead}, "due_on": {"2030-01-01"}, "note": {"Mine"}}},
		"reminder on their contact": {"/reminders", url.Values{"contact_id": {x.b.contact}, "due_on": {"2030-01-01"}, "note": {"Mine"}}},
		"move my lead to theirs":    {"/leads/" + x.a.lead, url.Values{"title": {"Mine"}, "company_id": {x.b.company}, "stage": {"new"}}},
		"move my contact to theirs": {"/contacts/" + x.a.contact, url.Values{"name": {"Mine"}, "company_id": {x.b.company}}},
	} {
		res, body := do(t, x.web.app, "POST", r.path, opts{cookie: x.web.cookie, form: r.form})
		if res.StatusCode < 400 || res.StatusCode >= 500 {
			t.Errorf("%s: %d, want a 4xx", name, res.StatusCode)
		}
		if strings.Contains(body, "Bravo") {
			t.Errorf("%s: the response shows org B's data", name)
		}
	}
	if got := x.references(); got != refs {
		t.Errorf("rows now point at org B's records: %d, was %d", got, refs)
	}
	if after := x.fingerprint(x.b.org); after != before {
		t.Error("org B's data changed")
	}
}

// Every route with an :id must be in the table above, so a new route cannot
// ship without a cross-tenant check.
func TestEveryIDRouteHasACrossTenantCheck(t *testing.T) {
	x := newTwoOrgs(t)
	covered := x.crossTenantRoutes()
	live := map[string]bool{}
	for _, r := range x.web.app.GetRoutes(true) {
		if !strings.Contains(r.Path, ":") || r.Method == "HEAD" {
			continue
		}
		// An org's MCP address and its metadata take no record id.
		// TestAnOrgsOwnAddress tries another org's address.
		if strings.HasSuffix(r.Path, mcpauth.OrgRoute) {
			continue
		}
		live[r.Method+" "+r.Path] = true
		if _, ok := covered[r.Method+" "+r.Path]; !ok {
			t.Errorf("%s %s has no cross-tenant test: add it to crossTenantRoutes", r.Method, r.Path)
		}
	}
	for route := range covered {
		if !live[route] {
			t.Errorf("crossTenantRoutes lists %s, which is not a route", route)
		}
	}
	if len(live) < 25 {
		t.Errorf("only %d routes with an id found", len(live))
	}
}

// MCP tools: a token belongs to one org and cannot name another's records.

func TestAnAPITokenIsLimitedToItsOrg(t *testing.T) {
	x := newTwoOrgs(t)
	endpoint := listen(t, x.web.app)
	s, err := connect(t, endpoint, x.tokenFor(x.a.org, "Alpha write token", true))
	if err != nil {
		t.Fatal(err)
	}
	// Both orgs have a stale lead, so the stale list has something to leak.
	for _, q := range []string{
		`UPDATE leads SET updated_at = now() - interval '30 days'`,
		`UPDATE activities SET created_at = now() - interval '30 days', updated_at = now() - interval '30 days'`,
	} {
		if _, err := x.d.DB.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	before, refs := x.fingerprint(x.b.org), x.references()

	// Every tool is covered here, so a new tool cannot ship unchecked.
	covered := []string{"search", "list_leads", "list_reminders", "get_company", "get_contact", "get_lead",
		"create_company", "update_company", "create_contact", "update_contact", "create_lead", "update_lead",
		"add_note", "update_note", "add_reminder", "update_reminder",
		"usage_report"} // usage_test.go
	for _, name := range toolNames(t, s) {
		if !slices.Contains(covered, name) {
			t.Errorf("tool %s has no cross-tenant check: add it here", name)
		}
	}

	notFound := func(name string, args map[string]any) {
		t.Helper()
		out, msg := call(t, s, name, args)
		if !strings.Contains(strings.ToLower(msg), "not found") {
			t.Errorf("%s %v: error %q, want not found (got %v)", name, args, msg, out)
		}
		if strings.Contains(msg, "Bravo") {
			t.Errorf("%s: the error shows org B's data", name)
		}
	}
	notFound("get_company", map[string]any{"id": x.b.company})
	notFound("get_contact", map[string]any{"id": x.b.contact})
	notFound("get_lead", map[string]any{"id": x.b.lead})
	notFound("update_company", map[string]any{"id": x.b.company, "name": "Hijacked"})
	notFound("update_contact", map[string]any{"id": x.b.contact, "name": "Hijacked"})
	notFound("update_lead", map[string]any{"id": x.b.lead, "title": "Hijacked"})
	notFound("update_note", map[string]any{"id": x.b.note, "body": "Hijacked"})
	notFound("update_reminder", map[string]any{"id": x.b.reminder, "note": "Hijacked", "done": true})
	// Attaching a new record to another org's record is refused the same way as
	// attaching it to an id that does not exist.
	same := func(name string, args func(id string) map[string]any, theirs string) {
		t.Helper()
		_, got := call(t, s, name, args(theirs))
		_, want := call(t, s, name, args("00000000-0000-0000-0000-000000000001"))
		if got == "" || got != want {
			t.Errorf("%s: org B's id says %q, an unknown id says %q", name, got, want)
		}
		if strings.Contains(got, "Bravo") {
			t.Errorf("%s: the error shows org B's data", name)
		}
	}
	same("create_contact", func(id string) map[string]any { return map[string]any{"name": "Mine", "company_id": id} }, x.b.company)
	same("create_lead", func(id string) map[string]any { return map[string]any{"title": "Mine", "company_id": id} }, x.b.company)
	same("add_note", func(id string) map[string]any { return map[string]any{"lead_id": id, "body": "Mine"} }, x.b.lead)
	same("add_reminder", func(id string) map[string]any {
		return map[string]any{"lead_id": id, "due_on": "2030-01-01", "note": "Mine"}
	}, x.b.lead)

	// Reads, with and without a filter, show org A and never org B. The
	// positive check keeps "everything came back empty" from passing.
	for _, r := range []struct {
		tool    string
		args    map[string]any
		wantOwn string
	}{
		{"search", map[string]any{"query": "Bravo"}, ""},
		{"search", map[string]any{}, "Alpha Co"},
		{"list_leads", map[string]any{"query": "Bravo"}, ""},
		{"list_leads", map[string]any{}, "Alpha Deal"},
		{"list_leads", map[string]any{"stale": true}, "Alpha Deal"},
		{"list_leads", map[string]any{"stale": true, "limit": 5}, "Alpha Deal"},
		{"list_reminders", map[string]any{}, "Alpha reminder"},
	} {
		out, msg := call(t, s, r.tool, r.args)
		if msg != "" {
			t.Fatalf("%s %v: %s", r.tool, r.args, msg)
		}
		text := strings.Join(flatten(out), " ")
		if strings.Contains(text, "Bravo") {
			t.Errorf("%s %v shows org B's data", r.tool, r.args)
		}
		if r.wantOwn != "" && !strings.Contains(text, r.wantOwn) {
			t.Errorf("%s %v is missing org A's own %q: %s", r.tool, r.args, r.wantOwn, text)
		}
	}
	// And the own org still works, so "everything errors" cannot pass.
	must(t, s, "get_company", map[string]any{"id": x.a.company})

	if after := x.fingerprint(x.b.org); after != before {
		t.Error("org B's data changed")
	}
	if got := x.references(); got != refs {
		t.Errorf("rows now point at org B's records: %d, was %d", got, refs)
	}
}

// A new record made through a token lands in the token's org.
func TestAnAPITokenWritesIntoItsOwnOrg(t *testing.T) {
	x := newTwoOrgs(t)
	s, err := connect(t, listen(t, x.web.app), x.tokenFor(x.b.org, "Bravo write token", true))
	if err != nil {
		t.Fatal(err)
	}
	id := must(t, s, "create_company", map[string]any{"name": "Made by token"})["id"].(string)
	var org string
	if err := x.d.DB.QueryRow(`SELECT org_id FROM companies WHERE id = $1`, id).Scan(&org); err != nil {
		t.Fatal(err)
	}
	if org != x.b.org {
		t.Errorf("the record landed in org %s, want %s", org, x.b.org)
	}
	// And a read-only token for A still cannot write.
	ro, err := connect(t, listen(t, x.web.app), x.tokenFor(x.a.org, "Alpha read token", false))
	if err != nil {
		t.Fatal(err)
	}
	if _, msg := call(t, ro, "create_company", map[string]any{"name": "No"}); msg == "" {
		t.Error("a read-only token wrote")
	}
}

// flatten collects every string in a decoded JSON value.
func flatten(v any) []string {
	switch v := v.(type) {
	case string:
		return []string{v}
	case []any:
		var out []string
		for _, e := range v {
			out = append(out, flatten(e)...)
		}
		return out
	case map[string]any:
		var out []string
		for _, e := range v {
			out = append(out, flatten(e)...)
		}
		return out
	}
	return nil
}
