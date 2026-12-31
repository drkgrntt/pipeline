package server_test

import (
	"context"
	"net/url"
	"strings"
	"testing"

	"github.com/google/uuid"

	"pipeline/internal/apitokens"
	"pipeline/internal/auth"
	"pipeline/internal/server/deps"
)

// pair is one org with two people in it, each signed in.
type pair struct {
	d           deps.Deps
	a, jake     client
	aID, jakeID uuid.UUID
}

func signedInPair(t *testing.T) pair {
	t.Helper()
	app, d := newApp(t)
	res, _ := do(t, app, "POST", "/login", opts{form: addUser(t, d)})
	p := pair{d: d, a: client{t, app, cookieFrom(res).Value}}
	var err error
	if p.aID, err = d.Auth.UserByEmail(context.Background(), "a@b.co"); err != nil {
		t.Fatal(err)
	}
	if p.jakeID, err = d.Auth.CreateUser(context.Background(), "jake@example.com", "password123"); err != nil {
		t.Fatal(err)
	}
	if err := d.Auth.AddMember(context.Background(), p.jakeID, ensureOrg(t, d), auth.RoleMember); err != nil {
		t.Fatal(err)
	}
	p.jake = client{t, app, cookieFrom(logIn(t, app, "jake@example.com", "password123")).Value}
	return p
}

func TestWhoDidItIsShownWhenTheOrgHasTwoPeople(t *testing.T) {
	p := signedInPair(t)
	company := p.jake.post("/companies", url.Values{"name": {"Acme"}, "do_not_contact": {"1"}})
	contact := p.jake.post("/contacts", url.Values{"name": {"Ann"}, "do_not_contact": {"1"}})
	lead := p.jake.post("/leads", url.Values{"title": {"Redesign"}, "company_id": {idOf(company)}, "stage": {"new"}})
	p.jake.post(lead+"/stage", url.Values{"stage": {"won"}})

	contains(t, "stage change", p.a.get(lead), "<span>By jake</span>", true)
	contains(t, "company mark", p.a.get(company), "Marked by jake on 20", true)
	contains(t, "contact mark", p.a.get(contact), "Marked by jake on 20", true)

	other := p.jake.post("/leads", url.Values{"title": {"Second"}, "company_id": {idOf(company)}, "stage": {"new"}})
	p.jake.post("/notes", url.Values{"lead_id": {idOf(other)}, "body": {"Zebra note"}})
	contains(t, "note", p.a.get(other), "<span>By jake</span>", true)
	contains(t, "note in search", p.a.get("/search?q=zebra"), "By jake", true)

	// An unrelated edit by someone else keeps who marked it.
	p.a.post(company, url.Values{"name": {"Acme"}, "do_not_contact_was": {"1"}, "do_not_contact": {"1"}})
	contains(t, "mark after edit", p.a.get(company), "Marked by jake on 20", true)
	// Clearing forgets it.
	p.a.post(company, url.Values{"name": {"Acme"}, "do_not_contact_was": {"1"}})
	contains(t, "cleared mark", p.a.get(company), "Marked by", false)
}

func TestMCPRecordsTheTokensCreator(t *testing.T) {
	p := signedInPair(t)
	org := testOrg(t, p.d)
	endpoint := listen(t, p.a.app)
	session := func(by uuid.UUID) func(string) string {
		secret, err := apitokens.Create(org, p.d.DB, "t", true, by)
		if err != nil {
			t.Fatal(err)
		}
		s, err := connect(t, endpoint, secret)
		if err != nil {
			t.Fatal(err)
		}
		return func(name string) string {
			company := must(t, s, "create_company", map[string]any{"name": name, "do_not_contact": true})["id"].(string)
			must(t, s, "add_note", map[string]any{"company_id": company, "body": name + " note"})
			must(t, s, "add_reminder", map[string]any{"company_id": company, "due_on": "2000-01-01", "note": name + " call"})
			return asText(t, must(t, s, "get_company", map[string]any{"id": company}))
		}
	}

	got := session(p.jakeID)("Member")
	for _, want := range []string{`"by":"jake"`, `"marked_by":"jake"`, `"marked_at":"20`, `"assignee":"jake"`} {
		contains(t, "token made by a member", got, want, true)
	}
	for name, by := range map[string]uuid.UUID{"Nobody": uuid.Nil, "Gone": p.jakeID} {
		use := session(by)
		if name == "Gone" {
			// Without RemoveMember, which would revoke the token itself.
			if _, err := p.d.DB.Exec(`DELETE FROM memberships WHERE user_id = $1`, p.jakeID); err != nil {
				t.Fatal(err)
			}
			if _, err := p.d.DB.Exec(`INSERT INTO users (id, email, password_hash) VALUES (gen_random_uuid(), 'third@example.com', 'x')`); err != nil {
				t.Fatal(err)
			}
			if _, err := p.d.DB.Exec(`INSERT INTO memberships (user_id, org_id, role)
				SELECT id, $1, 'member' FROM users WHERE email = 'third@example.com'`, ensureOrg(t, p.d)); err != nil {
				t.Fatal(err)
			}
		}
		got := use(name)
		for _, not := range []string{`"by":`, `"marked_by":`, `"assignee":`, "jake"} {
			contains(t, name+" token", got, not, false)
		}
	}
}

func TestSoloOrgShowsNoNames(t *testing.T) {
	c := signIn(t)
	company := c.post("/companies", url.Values{"name": {"Acme"}, "do_not_contact": {"1"}})
	c.post("/notes", url.Values{"company_id": {idOf(company)}, "body": {"Hi"}})
	c.post("/reminders", url.Values{"company_id": {idOf(company)}, "due_on": {"2000-01-01"}, "note": {"Call"}})
	for _, path := range []string{company, "/", "/reminders"} {
		page := c.get(path)
		for _, not := range []string{">By ", ">For ", "Marked ", "assignee_id"} {
			contains(t, path, page, not, false)
		}
	}
}

func TestReminderAssignee(t *testing.T) {
	p := signedInPair(t)
	// Another org's person must never be listed or accepted.
	stranger := seed(t, p.d, "Bravo")
	var strangerID string
	if err := p.d.DB.QueryRow(`INSERT INTO users (email, password_hash) VALUES ('stranger@example.com', 'x') RETURNING id`).Scan(&strangerID); err != nil {
		t.Fatal(err)
	}
	if _, err := p.d.DB.Exec(`INSERT INTO memberships (user_id, org_id, role) VALUES ($1, $2, 'owner')`, strangerID, stranger.org); err != nil {
		t.Fatal(err)
	}

	page := p.a.get("/reminders", `name="assignee_id"`, `value="`+p.aID.String()+`" selected`, ">jake</option>")
	contains(t, "picker", page, "stranger", false)

	// The creator is the default.
	p.a.post("/reminders", url.Values{"due_on": {"2000-01-01"}, "note": {"Mine"}})
	for _, path := range []string{"/", "/reminders"} {
		contains(t, path, p.jake.get(path), "<span>For a</span>", true)
	}
	var id string
	if err := p.d.DB.QueryRow(`SELECT id FROM reminders WHERE note = 'Mine'`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	rec := "/reminders/" + id
	save := url.Values{"due_on": {"2000-01-01"}, "note": {"Mine"}, "assignee_id": {p.jakeID.String()}}
	p.a.post(rec, save)
	contains(t, "reassigned", p.a.get("/"), "<span>For jake</span>", true)
	p.a.get(rec+"/edit", `value="`+p.jakeID.String()+`" selected`)

	// A form without the picker leaves it alone.
	p.a.post(rec, url.Values{"due_on": {"2000-01-01"}, "note": {"Mine"}})
	contains(t, "kept", p.a.get("/"), "<span>For jake</span>", true)

	for _, bad := range []string{strangerID, uuid.NewString(), "nonsense"} {
		save.Set("assignee_id", bad)
		for _, path := range []string{rec, "/reminders"} {
			res, _ := do(t, p.a.app, "POST", path, opts{cookie: p.a.cookie, form: save})
			if res.StatusCode != 422 {
				t.Errorf("POST %s assignee %s: %d, want 422", path, bad, res.StatusCode)
			}
		}
	}
	contains(t, "after refusals", p.a.get("/"), "<span>For jake</span>", true)

	s, err := connect(t, listen(t, p.a.app), newToken(t, p.d, true))
	if err != nil {
		t.Fatal(err)
	}
	list := func() string { return asText(t, must(t, s, "list_reminders", map[string]any{})) }
	for _, name := range []string{"a", "JAKE@example.com", ""} {
		must(t, s, "update_reminder", map[string]any{"id": id, "assignee": name})
		want := map[string]string{"a": `"assignee":"a"`, "JAKE@example.com": `"assignee":"jake"`, "": `"note":"Mine"`}[name]
		contains(t, "assignee "+name, list(), want, true)
	}
	contains(t, "unassigned", list(), `"assignee":`, false)
	for _, bad := range []string{"stranger", "stranger@example.com", strangerID} {
		if _, msg := call(t, s, "update_reminder", map[string]any{"id": id, "assignee": bad}); !strings.Contains(msg, "member") {
			t.Errorf("update assignee %s: %q", bad, msg)
		}
		if _, msg := call(t, s, "add_reminder", map[string]any{"assignee": bad, "due_on": "2000-01-01", "note": "Sneak"}); !strings.Contains(msg, "member") {
			t.Errorf("add assignee %s: %q", bad, msg)
		}
	}
	must(t, s, "add_reminder", map[string]any{"assignee": "jake", "due_on": "2000-01-02", "note": "Theirs"})
	contains(t, "after MCP add", list(), "Sneak", false)

	// Removing a member keeps their reminders, without the name. A third person
	// keeps the org shared.
	if err := p.d.Auth.AddMember(context.Background(), uuid.MustParse(strangerID), ensureOrg(t, p.d), "member"); err != nil {
		t.Fatal(err)
	}
	if _, err := p.d.Auth.RemoveMember(context.Background(), ensureOrg(t, p.d), p.jakeID); err != nil {
		t.Fatal(err)
	}
	page = p.a.get("/reminders", "Theirs")
	contains(t, "removed member", page, "jake", false)

	// Deleting the account deletes none of their records.
	count := func() (n int) {
		if err := p.d.DB.QueryRow(`SELECT count(*) FROM reminders`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	before := count()
	if _, err := p.d.DB.Exec(`DELETE FROM users WHERE id = $1`, p.jakeID); err != nil {
		t.Fatal(err)
	}
	if after := count(); after != before {
		t.Errorf("reminders: %d, was %d", after, before)
	}
}
