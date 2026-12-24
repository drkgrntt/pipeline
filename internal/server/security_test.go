package server_test

import (
	"context"
	"fmt"
	"net/url"
	"testing"
	"time"

	"pipeline/internal/apitokens"
	"pipeline/internal/auth"
	"pipeline/internal/server"
	"pipeline/internal/server/deps"
	"pipeline/internal/testutil"
)

// loginFrom builds an app with a controllable clock and returns a way to try a
// login from an address.
func loginFrom(t *testing.T) (try func(ip string, good bool) int, later func(time.Duration), guess func(ip, email string) int) {
	d := deps.New(testutil.NewDB(t), true, time.UTC)
	now := time.Now()
	d.Now = func() time.Time { return now }
	app, err := server.New(d, base)
	if err != nil {
		t.Fatal(err)
	}
	right := addUser(t, d)
	wrong := url.Values{"email": {"a@b.co"}, "password": {"not-the-password"}}
	try = func(ip string, good bool) int {
		form := wrong
		if good {
			form = right
		}
		res, _ := do(t, app, "POST", "/login", opts{form: form, headers: map[string]string{"X-Real-IP": ip}})
		return res.StatusCode
	}
	guess = func(ip, email string) int {
		res, _ := do(t, app, "POST", "/login", opts{
			form:    url.Values{"email": {email}, "password": {"not-the-password"}},
			headers: map[string]string{"X-Real-IP": ip},
		})
		return res.StatusCode
	}
	return try, func(by time.Duration) { now = now.Add(by) }, guess
}

func TestLoginLimitCoversAnIPv6Block(t *testing.T) {
	_, _, guess := loginFrom(t)
	// Each guess is at a different account, so only the address limit can stop them.
	for i := range 10 {
		if got := guess(fmt.Sprintf("2001:db8:1:2::%x", i+1), fmt.Sprintf("who%d@b.co", i)); got != 422 {
			t.Fatalf("try %d: %d", i, got)
		}
	}
	if got := guess("2001:db8:1:2:ffff::9", "who11@b.co"); got != 429 {
		t.Errorf("same /64: %d", got)
	}
	if got := guess("2001:db8:1:3::1", "who12@b.co"); got != 422 {
		t.Errorf("next /64: %d", got)
	}
}

func TestFailedLoginsAreCappedPerAccountAcrossAddresses(t *testing.T) {
	try, later, _ := loginFrom(t)
	// Successful logins don't use up the allowance.
	for i := range 5 {
		if got := try(fmt.Sprintf("10.9.0.%d", i), true); got != 303 {
			t.Fatalf("good login: %d", got)
		}
	}
	for i := range 10 {
		if got := try(fmt.Sprintf("10.0.%d.1", i), false); got != 422 {
			t.Fatalf("try %d: %d", i, got)
		}
	}
	for _, good := range []bool{false, true} {
		if got := try("10.1.0.1", good); got != 429 {
			t.Errorf("over the cap, good=%v: %d", good, got)
		}
	}
	later(time.Hour)
	if got := try("10.1.0.1", true); got != 303 {
		t.Errorf("after an hour: %d", got)
	}
}

// With many accounts, guessing at one must not lock the others out.
func TestOneAccountsFailuresDoNotLockOutAnother(t *testing.T) {
	app, d := newApp(t)
	ctx := context.Background()
	addUser(t, d)
	other, err := d.Auth.CreateUser(ctx, "other@b.co", "password123")
	if err != nil {
		t.Fatal(err)
	}
	if err := d.Auth.AddMember(ctx, other, ensureOrg(t, d), auth.RoleMember); err != nil {
		t.Fatal(err)
	}
	post := func(email, password, ip string) int {
		res, _ := do(t, app, "POST", "/login", opts{
			form:    url.Values{"email": {email}, "password": {password}},
			headers: map[string]string{"X-Real-IP": ip},
		})
		return res.StatusCode
	}
	for i := range 10 {
		if got := post("A@B.co", "wrong", fmt.Sprintf("10.2.%d.1", i)); got != 422 { // the case of the email is not a way round
			t.Fatalf("try %d: %d", i, got)
		}
	}
	if got := post("a@b.co", "password123", "10.3.0.1"); got != 429 {
		t.Errorf("the guessed account: %d, want 429", got)
	}
	if got := post("other@b.co", "password123", "10.3.0.2"); got != 303 {
		t.Errorf("another account: %d, want 303", got)
	}
}

// A password reset signs that account out everywhere. It leaves other accounts
// and the org's API tokens alone: a token belongs to the org, not to one
// person, and the org's owner revokes it from the tokens page.
func TestResettingAPasswordSignsOnlyThatAccountOut(t *testing.T) {
	app, d := newApp(t)
	ctx := context.Background()
	mine := addUser(t, d)
	org := ensureOrg(t, d)
	other, err := d.Auth.CreateUser(ctx, "other@b.co", "password123")
	if err != nil {
		t.Fatal(err)
	}
	if err := d.Auth.AddMember(ctx, other, org, auth.RoleMember); err != nil {
		t.Fatal(err)
	}
	secret := newToken(t, d, true)
	login := func(form url.Values) string {
		res, _ := do(t, app, "POST", "/login", opts{form: form})
		if cookieFrom(res) == nil {
			t.Fatalf("login: %d", res.StatusCode)
		}
		return cookieFrom(res).Value
	}
	mineCookie := login(mine)
	otherCookie := login(url.Values{"email": {"other@b.co"}, "password": {"password123"}})

	if err := d.Auth.SetPassword(ctx, "a@b.co", "a-new-password"); err != nil {
		t.Fatal(err)
	}
	if res, _ := do(t, app, "GET", "/companies", opts{cookie: mineCookie}); res.StatusCode != 303 {
		t.Errorf("the reset account's session still works: %d", res.StatusCode)
	}
	if res, _ := do(t, app, "GET", "/companies", opts{cookie: otherCookie}); res.StatusCode != 200 {
		t.Errorf("another account was signed out: %d", res.StatusCode)
	}
	if _, err := apitokens.Authenticate(ctx, d.DB, secret, d.Now()); err != nil {
		t.Errorf("the org's token was revoked: %v", err)
	}
}
