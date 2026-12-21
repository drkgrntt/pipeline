package server_test

import (
	"context"
	"fmt"
	"net/url"
	"testing"
	"time"

	"pipeline/internal/apitokens"
	"pipeline/internal/server"
	"pipeline/internal/server/deps"
	"pipeline/internal/testutil"
)

// loginFrom builds an app with a controllable clock and returns a way to try a
// login from an address.
func loginFrom(t *testing.T) (try func(ip string, good bool) int, later func(time.Duration)) {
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
	return try, func(by time.Duration) { now = now.Add(by) }
}

func TestLoginLimitCoversAnIPv6Block(t *testing.T) {
	try, _ := loginFrom(t)
	for i := range 10 {
		if got := try(fmt.Sprintf("2001:db8:1:2::%x", i+1), false); got != 422 {
			t.Fatalf("try %d: %d", i, got)
		}
	}
	if got := try("2001:db8:1:2:ffff::9", false); got != 429 {
		t.Errorf("same /64: %d", got)
	}
	if got := try("2001:db8:1:3::1", false); got != 422 {
		t.Errorf("next /64: %d", got)
	}
}

func TestFailedLoginsAreCappedAcrossAddresses(t *testing.T) {
	try, later := loginFrom(t)
	// Successful logins don't use up the allowance.
	for i := range 5 {
		if got := try(fmt.Sprintf("10.9.0.%d", i), true); got != 303 {
			t.Fatalf("good login: %d", got)
		}
	}
	for i := range 50 {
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

func TestResettingTheAccountRevokesTokens(t *testing.T) {
	_, d := newApp(t)
	ctx := context.Background()
	addUser(t, d)
	secret := newToken(t, d, true)
	addUser(t, d) // same command as a password reset
	if _, err := apitokens.Authenticate(ctx, d.DB, secret, d.Now()); err == nil {
		t.Error("token survived the reset")
	}
}
