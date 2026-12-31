package server_test

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"pipeline/internal/activities"
	"pipeline/internal/apitokens"
	"pipeline/internal/auth"
	"pipeline/internal/companies"
	"pipeline/internal/contacts"
	"pipeline/internal/leads"
	"pipeline/internal/links"
	"pipeline/internal/orgctx"
	"pipeline/internal/reminders"
)

// A signed-in person with two orgs can switch between them, and only between
// the orgs they belong to.
func TestSwitchingOrgs(t *testing.T) {
	x := newTwoOrgs(t)
	ctx := context.Background()
	alice, err := x.d.Auth.UserByEmail(ctx, "a@b.co")
	if err != nil {
		t.Fatal(err)
	}
	// A third org that Alice is not in.
	var third string
	if err := x.d.DB.QueryRow(`INSERT INTO orgs (name) VALUES ('Charlie Org') RETURNING id`).Scan(&third); err != nil {
		t.Fatal(err)
	}

	// With one org there is no menu.
	if body := x.web.get("/"); strings.Contains(body, `name="org_id"`) {
		t.Error("the org menu shows for someone in one org")
	}

	if err := x.d.Auth.AddMember(ctx, alice, uuid.MustParse(x.b.org), auth.RoleMember); err != nil {
		t.Fatal(err)
	}
	body := x.web.get("/companies", "Alpha Co")
	if !strings.Contains(body, `name="org_id"`) || !strings.Contains(body, "Bravo Org") {
		t.Error("the org menu is missing for someone in two orgs")
	}
	if strings.Contains(body, "Bravo Co") {
		t.Error("the other org's records show before switching")
	}

	post := func(org string) int {
		res, _ := do(t, x.web.app, "POST", "/org", opts{cookie: x.web.cookie, form: url.Values{"org_id": {org}}})
		return res.StatusCode
	}
	if got := post(x.b.org); got != 303 {
		t.Fatalf("switch: %d", got)
	}
	body = x.web.get("/companies", "Bravo Co")
	if strings.Contains(body, "Alpha Co") {
		t.Error("the old org's records show after switching")
	}
	// A record of the org left behind is now not found.
	if res, _ := do(t, x.web.app, "GET", "/companies/"+x.a.company, opts{cookie: x.web.cookie}); res.StatusCode != 404 {
		t.Errorf("a record of the previous org: %d, want 404", res.StatusCode)
	}

	// An org the person is not in, one that does not exist, and junk all look the same.
	for _, bad := range []string{third, uuid.NewString(), "not-an-id", ""} {
		if got := post(bad); got != 404 {
			t.Errorf("switch to %q: %d, want 404", bad, got)
		}
	}
	x.web.get("/companies", "Bravo Co") // still in org B

	// Leaving an org ends the session's use of it at once.
	if _, err := x.d.DB.Exec(`DELETE FROM memberships WHERE user_id = $1 AND org_id = $2`, alice, x.b.org); err != nil {
		t.Fatal(err)
	}
	if res, _ := do(t, x.web.app, "GET", "/companies", opts{cookie: x.web.cookie}); res.StatusCode != 303 {
		t.Errorf("a session in an org the person left: %d, want a redirect to login", res.StatusCode)
	}
}

// A login with no org is refused, and a new login starts in the oldest org.
func TestLoginNeedsAnOrg(t *testing.T) {
	app, d := newApp(t)
	ctx := context.Background()
	form := addLogin(t, d)
	if res, _ := do(t, app, "POST", "/login", opts{form: form}); res.StatusCode != 403 || cookieFrom(res) != nil {
		t.Errorf("login with no org: %d, want 403 and no cookie", res.StatusCode)
	}
	id, _ := d.Auth.UserByEmail(ctx, "a@b.co")
	first, _ := d.Auth.CreateOrg(ctx, "First Org")
	second, _ := d.Auth.CreateOrg(ctx, "Second Org")
	for _, org := range []uuid.UUID{first, second} {
		if err := d.Auth.AddMember(ctx, id, org, auth.RoleMember); err != nil {
			t.Fatal(err)
		}
	}
	res, _ := do(t, app, "POST", "/login", opts{form: form})
	if cookieFrom(res) == nil {
		t.Fatalf("login: %d", res.StatusCode)
	}
	var current uuid.UUID
	if err := d.DB.QueryRow(`SELECT org_id FROM sessions`).Scan(&current); err != nil || current != first {
		t.Errorf("a new login is in %v (%v), want the oldest org %v", current, err, first)
	}
}

// Rule 6: every service call fails without an org, instead of reading everything.
func TestServicesFailClosedWithoutAnOrg(t *testing.T) {
	_, d := newApp(t)
	ctx := context.Background() // no org
	id := uuid.New()
	calls := map[string]func() error{
		"companies.List":      func() error { _, _, err := companies.List(ctx, d.DB, ""); return err },
		"companies.Get":       func() error { _, err := companies.Get(ctx, d.DB, id); return err },
		"companies.Options":   func() error { _, err := companies.Options(ctx, d.DB); return err },
		"companies.Create":    func() error { _, err := companies.Create(ctx, d.DB, companies.Input{Name: "x"}); return err },
		"companies.Archive":   func() error { return companies.Archive(ctx, d.DB, id, true) },
		"companies.Delete":    func() error { return companies.Delete(ctx, d.DB, id) },
		"contacts.List":       func() error { _, _, err := contacts.List(ctx, d.DB, contacts.Filter{}); return err },
		"contacts.Get":        func() error { _, err := contacts.Get(ctx, d.DB, id); return err },
		"contacts.Create":     func() error { _, err := contacts.Create(ctx, d.DB, contacts.Input{Name: "x"}); return err },
		"leads.List":          func() error { _, _, err := leads.List(ctx, d.DB, leads.Filter{}); return err },
		"leads.Get":           func() error { _, err := leads.Get(ctx, d.DB, id); return err },
		"leads.Totals":        func() error { _, err := leads.Totals(ctx, d.DB); return err },
		"leads.SetStage":      func() error { return leads.SetStage(ctx, d.DB, id, "won") },
		"reminders.List":      func() error { _, _, err := reminders.List(ctx, d.DB, links.Ref{}, false); return err },
		"reminders.Get":       func() error { _, err := reminders.Get(ctx, d.DB, id); return err },
		"activities.Timeline": func() error { _, _, err := activities.Timeline(ctx, d.DB, links.Ref{}); return err },
		"activities.Search":   func() error { _, _, err := activities.SearchNotes(ctx, d.DB, ""); return err },
		"activities.AddNote":  func() error { _, err := activities.AddNote(ctx, d.DB, links.Lead(id), "x"); return err },
		"apitokens.List":      func() error { _, err := apitokens.List(ctx, d.DB); return err },
		"apitokens.Create":    func() error { _, err := apitokens.Create(ctx, d.DB, "x", false, uuid.Nil); return err },
		"apitokens.Revoke":    func() error { return apitokens.Revoke(ctx, d.DB, id, d.Now()) },
	}
	for name, call := range calls {
		if err := call(); !errors.Is(err, orgctx.ErrNoOrg) {
			t.Errorf("%s without an org: %v, want ErrNoOrg", name, err)
		}
	}
}

// Only an owner manages API tokens. A member is refused on every route of the
// page, and is not shown the link.
func TestOnlyAnOwnerManagesTokens(t *testing.T) {
	x := newTwoOrgs(t)
	ctx := context.Background()
	alice, err := x.d.Auth.UserByEmail(ctx, "a@b.co")
	if err != nil {
		t.Fatal(err)
	}
	status := func(method, path string, form url.Values) int {
		res, _ := do(t, x.web.app, method, path, opts{cookie: x.web.cookie, form: form})
		return res.StatusCode
	}
	x.web.get("/", "Alpha") // working in org A
	if body := x.web.get("/settings"); !strings.Contains(body, `href="/tokens"`) {
		t.Error("an owner is not shown the tokens link")
	}
	if got := status("GET", "/tokens", nil); got != 200 {
		t.Errorf("owner: GET /tokens %d", got)
	}

	// AddMember refuses to demote the last owner, so change the role directly.
	if _, err := x.d.DB.Exec(`UPDATE memberships SET role = 'member' WHERE user_id = $1 AND org_id = $2`, alice, x.a.org); err != nil {
		t.Fatal(err)
	}
	if body := x.web.get("/settings"); strings.Contains(body, `href="/tokens"`) {
		t.Error("a member is shown the tokens link")
	}
	before := x.fingerprint(x.a.org)
	for _, r := range []struct {
		method, path string
		form         url.Values
	}{
		{"GET", "/tokens", nil},
		{"POST", "/tokens", url.Values{"name": {"sneaky"}, "can_write": {"1"}}},
		{"GET", "/tokens/" + x.a.token + "/revoke", nil},
		{"POST", "/tokens/" + x.a.token + "/revoke", url.Values{}},
	} {
		if got := status(r.method, r.path, r.form); got != 403 {
			t.Errorf("member: %s %s %d, want 403", r.method, r.path, got)
		}
	}
	if x.fingerprint(x.a.org) != before {
		t.Error("a member changed the org's tokens")
	}
	// The rest of the org's records stay open to a member.
	x.web.get("/companies/"+x.a.company, "Alpha")
}

// The last owner cannot be demoted, so an org always has someone who can manage it.
func TestTheLastOwnerCannotBeDemoted(t *testing.T) {
	_, d := newApp(t)
	ctx := context.Background()
	org, _ := d.Auth.CreateOrg(ctx, "Solo Org")
	one, err := d.Auth.CreateUser(ctx, "one@b.co", "password123")
	if err != nil {
		t.Fatal(err)
	}
	two, _ := d.Auth.CreateUser(ctx, "two@b.co", "password123")
	if err := d.Auth.AddMember(ctx, one, org, auth.RoleOwner); err != nil {
		t.Fatal(err)
	}
	if err := d.Auth.AddMember(ctx, one, org, auth.RoleMember); err == nil {
		t.Fatal("the only owner was demoted")
	}
	if role, _ := d.Auth.RoleIn(ctx, one, org); role != auth.RoleOwner {
		t.Errorf("role after the refused demotion: %q", role)
	}
	if err := d.Auth.AddMember(ctx, two, org, auth.RoleMember); err != nil {
		t.Fatalf("adding a member: %v", err)
	}
	if err := d.Auth.AddMember(ctx, two, org, auth.RoleOwner); err != nil {
		t.Fatalf("promoting: %v", err)
	}
	if err := d.Auth.AddMember(ctx, one, org, auth.RoleMember); err != nil {
		t.Errorf("demoting one of two owners: %v", err)
	}
	if err := d.Auth.AddMember(ctx, two, org, auth.RoleMember); err == nil {
		t.Error("the new last owner was demoted")
	}
}

// A bad org or role leaves no half-made account to trip over on the retry.
func TestCreateUserInOrgIsAllOrNothing(t *testing.T) {
	_, d := newApp(t)
	ctx := context.Background()
	org, _ := d.Auth.CreateOrg(ctx, "Real Org")
	count := func() (n int) {
		if err := d.DB.QueryRow(`SELECT count(*) FROM users`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if _, err := d.Auth.CreateUserInOrg(ctx, "new@b.co", "password123", uuid.New(), auth.RoleMember); err == nil {
		t.Error("an account was made in an org that does not exist")
	}
	if _, err := d.Auth.CreateUserInOrg(ctx, "new@b.co", "password123", org, "admin"); err == nil {
		t.Error("an account was made with a made-up role")
	}
	if n := count(); n != 0 {
		t.Fatalf("%d users left behind by failed creates", n)
	}
	id, err := d.Auth.CreateUserInOrg(ctx, "new@b.co", "password123", org, auth.RoleMember)
	if err != nil {
		t.Fatalf("the retry: %v", err)
	}
	if role, err := d.Auth.RoleIn(ctx, id, org); err != nil || role != auth.RoleMember {
		t.Errorf("role %q (%v)", role, err)
	}
	if _, err := d.Auth.CreateUserInOrg(ctx, "NEW@b.co", "password123", org, auth.RoleMember); !errors.Is(err, auth.ErrUserExists) {
		t.Errorf("a duplicate email: %v", err)
	}
}

// Changing a password signs the account out of every org, together with the change.
func TestSetPasswordEndsSessionsInEveryOrg(t *testing.T) {
	_, d := newApp(t)
	ctx := context.Background()
	first, _ := d.Auth.CreateOrg(ctx, "First Org")
	second, _ := d.Auth.CreateOrg(ctx, "Second Org")
	id, _ := d.Auth.CreateUser(ctx, "me@b.co", "password123")
	other, _ := d.Auth.CreateUser(ctx, "other@b.co", "password123")
	for _, org := range []uuid.UUID{first, second} {
		for _, u := range []uuid.UUID{id, other} {
			if err := d.Auth.AddMember(ctx, u, org, auth.RoleMember); err != nil {
				t.Fatal(err)
			}
			if _, err := d.Auth.CreateSession(ctx, u, org, time.Now()); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := d.Auth.SetPassword(ctx, "me@b.co", "newpassword123"); err != nil {
		t.Fatal(err)
	}
	var mine, theirs int
	if err := d.DB.QueryRow(`SELECT count(*) FILTER (WHERE user_id = $1), count(*) FILTER (WHERE user_id = $2) FROM sessions`, id, other).Scan(&mine, &theirs); err != nil {
		t.Fatal(err)
	}
	if mine != 0 || theirs != 2 {
		t.Errorf("sessions left: mine %d (want 0), the other account's %d (want 2)", mine, theirs)
	}
}
