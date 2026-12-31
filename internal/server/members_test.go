package server_test

import (
	"context"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"pipeline/internal/apitokens"
	"pipeline/internal/auth"
	"pipeline/internal/orgctx"
)

func removeMember(x teamOrgs, org, user uuid.UUID) error {
	_, err := x.d.Auth.RemoveMember(context.Background(), org, user)
	return err
}

// tokenBy makes an API token in org, recorded as made by user (uuid.Nil: unknown).
func (x teamOrgs) tokenBy(org string, user uuid.UUID, name string) string {
	x.t.Helper()
	secret, err := apitokens.Create(orgctx.With(context.Background(), uuid.MustParse(org)), x.d.DB, name, true, user)
	if err != nil {
		x.t.Fatal(err)
	}
	return secret
}

func (x teamOrgs) tokenWorks(secret string) bool {
	_, err := apitokens.Authenticate(context.Background(), x.d.DB, secret, x.d.Now())
	return err == nil
}

// teamOrgs is two orgs where a@b.co (signed in) owns org A, plus:
//   - carol: a member of A only, with a session in A
//   - dave:  a member of A and of B, with a session in A
//
// Bob owns B (see newTwoOrgs).
type teamOrgs struct {
	twoOrgs
	alice, carol, dave      uuid.UUID
	carolCookie, daveCookie string
}

func newTeam(t *testing.T) teamOrgs {
	t.Helper()
	x := teamOrgs{twoOrgs: newTwoOrgs(t)}
	ctx := context.Background()
	var err error
	if x.alice, err = x.d.Auth.UserByEmail(ctx, "a@b.co"); err != nil {
		t.Fatal(err)
	}
	mk := func(email string, orgs ...string) (uuid.UUID, string) {
		id, err := x.d.Auth.CreateUser(ctx, email, "password123")
		if err != nil {
			t.Fatal(err)
		}
		for _, o := range orgs {
			if err := x.d.Auth.AddMember(ctx, id, uuid.MustParse(o), auth.RoleMember); err != nil {
				t.Fatal(err)
			}
		}
		cookie, err := x.d.Auth.CreateSession(ctx, id, uuid.MustParse(x.a.org), time.Now())
		if err != nil {
			t.Fatal(err)
		}
		return id, cookie
	}
	x.carol, x.carolCookie = mk("carol@b.co", x.a.org)
	x.dave, x.daveCookie = mk("dave@b.co", x.a.org, x.b.org)
	return x
}

func (x teamOrgs) as(cookie, method, path string, form url.Values) (int, string) {
	res, body := do(x.t, x.web.app, method, path, opts{cookie: cookie, form: form})
	return res.StatusCode, body
}

func (x teamOrgs) roleOf(user uuid.UUID, org string) string {
	role, err := x.d.Auth.RoleIn(context.Background(), user, uuid.MustParse(org))
	if err != nil {
		return ""
	}
	return role
}

func TestOwnerSeesThisOrgsMembersAndTheCommandToAddMore(t *testing.T) {
	x := newTeam(t)
	body := x.web.get("/members", "a@b.co", "carol@b.co", "dave@b.co", "owner", "member", "createuser", x.a.org)
	if strings.Contains(body, "bob@b.co") {
		t.Error("the list shows a member of another org")
	}
	if !strings.Contains(x.web.get("/settings"), `href="/members"`) {
		t.Error("an owner is not shown the members link")
	}
}

func TestOnlyAnOwnerManagesMembers(t *testing.T) {
	x := newTeam(t)
	if code, body := x.as(x.carolCookie, "GET", "/settings", nil); code != 200 || strings.Contains(body, `href="/members"`) {
		t.Errorf("a member's settings page: %d, shows the members link: %v", code, strings.Contains(body, `href="/members"`))
	}
	for _, r := range []struct {
		method, path string
		form         url.Values
	}{
		{"GET", "/members", nil},
		{"GET", "/members/" + x.dave.String() + "/remove", nil},
		{"POST", "/members/" + x.dave.String() + "/role", url.Values{"role": {"owner"}}},
		{"POST", "/members/" + x.dave.String() + "/remove", url.Values{}},
		{"POST", "/members/" + x.carol.String() + "/role", url.Values{"role": {"owner"}}},
	} {
		if code, _ := x.as(x.carolCookie, r.method, r.path, r.form); code != 403 {
			t.Errorf("member: %s %s %d, want 403", r.method, r.path, code)
		}
	}
	if x.roleOf(x.carol, x.a.org) != "member" || x.roleOf(x.dave, x.a.org) != "member" {
		t.Error("a member changed the org's members")
	}
}

func TestOwnerChangesARole(t *testing.T) {
	x := newTeam(t)
	path := "/members/" + x.carol.String() + "/role"
	x.web.post(path, url.Values{"role": {"owner"}})
	if got := x.roleOf(x.carol, x.a.org); got != "owner" {
		t.Fatalf("after promoting: %q", got)
	}
	x.web.post(path, url.Values{"role": {"member"}})
	if got := x.roleOf(x.carol, x.a.org); got != "member" {
		t.Errorf("after demoting: %q", got)
	}
	for _, bad := range []string{"", "admin", "OWNER"} {
		if code, _ := x.as(x.web.cookie, "POST", path, url.Values{"role": {bad}}); code != 422 {
			t.Errorf("role %q: %d, want 422", bad, code)
		}
	}
	if got := x.roleOf(x.carol, x.a.org); got != "member" {
		t.Errorf("a bad role changed it to %q", got)
	}
}

func TestOwnerCannotRemoveOrDemoteThemselvesHere(t *testing.T) {
	x := newTeam(t)
	// A second owner, so only the self rule (not the last-owner rule) can refuse.
	x.web.post("/members/"+x.carol.String()+"/role", url.Values{"role": {"owner"}})
	self := "/members/" + x.alice.String()
	if code, _ := x.as(x.web.cookie, "POST", self+"/role", url.Values{"role": {"member"}}); code != 422 {
		t.Errorf("demote self: %d, want 422", code)
	}
	if code, _ := x.as(x.web.cookie, "POST", self+"/remove", url.Values{}); code != 422 {
		t.Errorf("remove self: %d, want 422", code)
	}
	if x.roleOf(x.alice, x.a.org) != "owner" {
		t.Error("an owner was changed by their own request")
	}
}

func TestAnOrgKeepsItsLastOwner(t *testing.T) {
	x := newTeam(t)
	ctx := context.Background()
	org := uuid.MustParse(x.a.org)
	if err := x.d.Auth.SetMemberRole(ctx, org, x.alice, auth.RoleMember); err == nil {
		t.Error("the last owner was demoted")
	}
	if err := removeMember(x, org, x.alice); err == nil {
		t.Error("the last owner was removed")
	}
	if x.roleOf(x.alice, x.a.org) != "owner" {
		t.Fatal("the last owner is gone")
	}
	// With a second owner, either may go.
	if err := x.d.Auth.SetMemberRole(ctx, org, x.carol, auth.RoleOwner); err != nil {
		t.Fatal(err)
	}
	if err := removeMember(x, org, x.alice); err != nil {
		t.Errorf("removing one of two owners: %v", err)
	}
	if err := removeMember(x, org, x.carol); err == nil {
		t.Error("the new last owner was removed")
	}
}

func TestMembersOfAnotherOrgLookNonexistent(t *testing.T) {
	x := newTeam(t)
	bob := x.b.user
	before := x.fingerprint(x.b.org)
	for _, id := range []string{bob, uuid.NewString(), "not-an-id"} {
		for _, r := range []struct {
			method, suffix string
			form           url.Values
		}{
			{"GET", "/remove", nil},
			{"POST", "/remove", url.Values{}},
			{"POST", "/role", url.Values{"role": {"member"}}},
		} {
			if code, _ := x.as(x.web.cookie, r.method, "/members/"+id+r.suffix, r.form); code != 404 {
				t.Errorf("%s %s%s: %d, want 404", r.method, id, r.suffix, code)
			}
		}
	}
	if x.roleOf(uuid.MustParse(bob), x.b.org) != "owner" {
		t.Error("org B's owner was changed")
	}
	// Dave is in both orgs: org A's owner may only touch his org A membership.
	x.web.post("/members/"+x.dave.String()+"/remove", url.Values{})
	if x.roleOf(x.dave, x.b.org) != "member" {
		t.Error("removing from org A removed the person from org B")
	}
	if x.fingerprint(x.b.org) != before {
		t.Error("org B's data changed")
	}
}

// Removing someone ends their access to the org on their next request. Their
// browser moves to another org they belong to, or is signed out if there is none.
func TestRemovalCutsAccessAtOnce(t *testing.T) {
	x := newTeam(t)
	// Both can see org A's records now.
	for _, c := range []string{x.carolCookie, x.daveCookie} {
		if code, _ := x.as(c, "GET", "/companies/"+x.a.company, nil); code != 200 {
			t.Fatalf("before removal: %d", code)
		}
	}
	x.web.post("/members/"+x.carol.String()+"/remove", url.Values{})
	x.web.post("/members/"+x.dave.String()+"/remove", url.Values{})

	// Carol has nowhere else to go: signed out, and her session is gone.
	if code, _ := x.as(x.carolCookie, "GET", "/companies/"+x.a.company, nil); code != 303 {
		t.Errorf("removed, in no other org: %d, want a redirect to login", code)
	}
	var n int
	if err := x.d.DB.QueryRow(`SELECT count(*) FROM sessions WHERE user_id = $1`, x.carol).Scan(&n); err != nil || n != 0 {
		t.Errorf("sessions left for the removed member: %d (%v)", n, err)
	}
	// Dave lands in org B: org A's record is gone for him, org B's shows.
	if code, _ := x.as(x.daveCookie, "GET", "/companies/"+x.a.company, nil); code != 404 {
		t.Errorf("removed, still in B: org A's record %d, want 404", code)
	}
	if code, body := x.as(x.daveCookie, "GET", "/companies", nil); code != 200 || !strings.Contains(body, "Bravo Co") || strings.Contains(body, "Alpha Co") {
		t.Errorf("removed member's list: %d, should now be org B only", code)
	}
	// They cannot switch back, and the screen is closed to them.
	if code, _ := x.as(x.daveCookie, "POST", "/org", url.Values{"org_id": {x.a.org}}); code != 404 {
		t.Errorf("switching back: %d, want 404", code)
	}
	// The people who stay are untouched.
	x.web.get("/companies/"+x.a.company, "Alpha")
}

// Removing someone revokes the API tokens they made in this org, in the same
// step. Other people's tokens, tokens with no known creator, and the person's
// tokens in their other orgs are left alone.
func TestRemovalRevokesTheTokensTheMemberMade(t *testing.T) {
	x := newTeam(t)
	daveInA := x.tokenBy(x.a.org, x.dave, "dave in A")
	daveInA2 := x.tokenBy(x.a.org, x.dave, "dave in A again")
	daveInB := x.tokenBy(x.b.org, x.dave, "dave in B")
	carolInA := x.tokenBy(x.a.org, x.carol, "carol in A")
	aliceInA := x.tokenBy(x.a.org, x.alice, "alice in A")
	unknownInA := x.tokenBy(x.a.org, uuid.Nil, "unknown in A")
	all := []string{daveInA, daveInA2, daveInB, carolInA, aliceInA, unknownInA}
	for i, s := range all {
		if !x.tokenWorks(s) {
			t.Fatalf("token %d does not work before removal", i)
		}
	}
	x.web.post("/members/"+x.dave.String()+"/remove", url.Values{})

	if x.tokenWorks(daveInA) || x.tokenWorks(daveInA2) {
		t.Error("a token the removed member made in this org still works")
	}
	for name, ok := range map[string]bool{
		"dave's token in org B":  x.tokenWorks(daveInB),
		"carol's token":          x.tokenWorks(carolInA),
		"alice's token":          x.tokenWorks(aliceInA),
		"token of unknown maker": x.tokenWorks(unknownInA),
	} {
		if !ok {
			t.Errorf("removing dave revoked %s", name)
		}
	}
	// The count is how many live tokens that person made in the org.
	n, err := x.d.Auth.RemoveMember(context.Background(), uuid.MustParse(x.a.org), x.carol)
	if err != nil || n != 1 {
		t.Errorf("removing carol: revoked %d, %v; want 1", n, err)
	}
	if x.tokenWorks(carolInA) || !x.tokenWorks(aliceInA) || !x.tokenWorks(unknownInA) {
		t.Error("removing carol touched the wrong tokens")
	}
	// The tokens page keeps them, marked revoked, so the owner sees what happened.
	x.web.get("/tokens", "dave in A", "Revoked")
}

// A failed removal revokes nothing: the revoke is in the removal's transaction.
func TestRefusedRemovalKeepsTheTokens(t *testing.T) {
	x := newTeam(t)
	s := x.tokenBy(x.a.org, x.alice, "alice")
	if err := removeMember(x, uuid.MustParse(x.a.org), x.alice); err == nil {
		t.Fatal("the last owner was removed")
	}
	if err := removeMember(x, uuid.MustParse(x.a.org), uuid.New()); err == nil {
		t.Fatal("a stranger was removed")
	}
	if !x.tokenWorks(s) {
		t.Error("a refused removal revoked the owner's token")
	}
}

// Changing a role is not removal: nothing is revoked.
func TestRoleChangeKeepsTheMembersTokens(t *testing.T) {
	x := newTeam(t)
	s := x.tokenBy(x.a.org, x.carol, "carol")
	path := "/members/" + x.carol.String() + "/role"
	x.web.post(path, url.Values{"role": {"owner"}})
	x.web.post(path, url.Values{"role": {"member"}})
	if !x.tokenWorks(s) {
		t.Error("a role change revoked the member's token")
	}
}

// An owner of another org cannot see or revoke this org's tokens, and removing
// a person from their own org never reaches this one.
func TestAnotherOrgsOwnerCannotSeeOrRevokeTokens(t *testing.T) {
	x := newTeam(t)
	secret := x.tokenBy(x.a.org, x.dave, "dave in A")
	bobCookie, err := x.d.Auth.CreateSession(context.Background(), uuid.MustParse(x.b.user), uuid.MustParse(x.b.org), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	code, body := x.as(bobCookie, "GET", "/tokens", nil)
	if code != 200 || strings.Contains(body, "dave in A") || strings.Contains(body, "dave@b.co") || strings.Contains(body, "Alpha token") {
		t.Errorf("org B's token page shows org A's tokens: %d", code)
	}
	var id string
	if err := x.d.DB.QueryRow(`SELECT id FROM api_tokens WHERE name = 'dave in A'`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	for _, r := range []struct{ method, path string }{{"GET", "/tokens/" + id + "/revoke"}, {"POST", "/tokens/" + id + "/revoke"}} {
		if code, _ := x.as(bobCookie, r.method, r.path, url.Values{}); code != 404 {
			t.Errorf("org B's owner %s %s: %d, want 404", r.method, r.path, code)
		}
	}
	// Bob removing dave from org B (dave is a member of B) leaves dave's org A token.
	if _, err := x.d.Auth.RemoveMember(context.Background(), uuid.MustParse(x.b.org), x.dave); err != nil {
		t.Fatal(err)
	}
	if !x.tokenWorks(secret) {
		t.Error("removing dave from org B revoked his token in org A")
	}
}

// The tokens page says who made each token, or "unknown".
func TestTokensPageShowsTheCreator(t *testing.T) {
	x := newTeam(t)
	x.tokenBy(x.a.org, x.carol, "carol one")
	x.web.get("/tokens", "carol one", "made by carol@b.co", "Alpha token", "made by unknown")
	// A token made on the page records the signed-in person.
	if code, _ := x.as(x.web.cookie, "POST", "/tokens", url.Values{"name": {"from the page"}}); code != 200 {
		t.Fatalf("create: %d", code)
	}
	var by string
	if err := x.d.DB.QueryRow(`SELECT u.email FROM api_tokens t JOIN users u ON u.id = t.created_by_user_id WHERE t.name = 'from the page'`).Scan(&by); err != nil || by != "a@b.co" {
		t.Errorf("creator of a token made on the page: %q, %v", by, err)
	}
}

// The confirm page says what will happen to the person's tokens.
func TestRemovePageExplainsTokens(t *testing.T) {
	x := newTeam(t)
	x.web.get("/members/"+x.carol.String()+"/remove", "revokes the API tokens", "unknown")
}

// Deleting an account does not revoke its tokens; the creator just becomes unknown.
func TestDeletedCreatorBecomesUnknown(t *testing.T) {
	x := newTeam(t)
	s := x.tokenBy(x.a.org, x.carol, "carol")
	if _, err := x.d.DB.Exec(`DELETE FROM sessions WHERE user_id = $1`, x.carol); err != nil {
		t.Fatal(err)
	}
	if _, err := x.d.DB.Exec(`DELETE FROM memberships WHERE user_id = $1`, x.carol); err != nil {
		t.Fatal(err)
	}
	if _, err := x.d.DB.Exec(`DELETE FROM users WHERE id = $1`, x.carol); err != nil {
		t.Fatal(err)
	}
	if !x.tokenWorks(s) {
		t.Error("deleting the creator revoked the token")
	}
	x.web.get("/tokens", "carol", "made by unknown")
}
