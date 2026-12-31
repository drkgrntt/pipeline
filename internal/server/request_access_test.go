package server_test

import (
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"

	"pipeline/internal/server"
	"pipeline/internal/server/deps"
	"pipeline/internal/testutil"
)

const accessURL = "https://forms.example.com/f/pipeline"

// newAppWithAccess is newApp with ACCESS_FORM_URL set the way main sets it.
func newAppWithAccess(t *testing.T, formURL string) *fiber.App {
	t.Helper()
	d := deps.New(testutil.NewDB(t), true, time.UTC)
	d.AccessFormURL = deps.ParseAccessFormURL(formURL)
	app, err := server.New(d, base)
	if err != nil {
		t.Fatal(err)
	}
	return app
}

func TestRequestAccessUnsetIs404AndNoLink(t *testing.T) {
	app := newAppWithAccess(t, "")
	if res, _ := do(t, app, "GET", "/request-access", opts{}); res.StatusCode != 404 {
		t.Errorf("GET /request-access: %d, want 404", res.StatusCode)
	}
	if _, page := do(t, app, "GET", "/login", opts{}); strings.Contains(page, `href="/request-access"`) {
		t.Error("login page links to /request-access with no form URL set")
	}
}

func TestRequestAccessSetRendersForm(t *testing.T) {
	app := newAppWithAccess(t, accessURL)
	res, page := do(t, app, "GET", "/request-access", opts{})
	if res.StatusCode != 200 {
		t.Fatalf("GET /request-access signed out: %d, want 200", res.StatusCode)
	}
	for _, want := range []string{
		`method="post"`,
		`action="` + accessURL + `"`,
		`name="name"`, `maxlength="100"`,
		`name="email"`, `type="email"`, `maxlength="254"`,
		`name="service"`, `value="pipeline"`,
		`name="when"`, `maxlength="2000"`,
		`name="website"`, `tabindex="-1"`, `autocomplete="off"`,
		`class="visually-hidden"`, `aria-hidden="true"`,
		"Message or notes",
		"Send request",
		`href="/login"`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("request-access page missing %s", want)
		}
	}
}

func TestRequestAccessSetLinksFromLogin(t *testing.T) {
	app := newAppWithAccess(t, accessURL)
	if _, page := do(t, app, "GET", "/login", opts{}); !strings.Contains(page, `href="/request-access"`) {
		t.Error("login page has no Request access link")
	}
}

// A value that is not an absolute https URL behaves as unset.
func TestRequestAccessInvalidValueIsUnset(t *testing.T) {
	for _, raw := range []string{"http://x", "javascript:alert(1)", "not a url"} {
		app := newAppWithAccess(t, raw)
		if res, _ := do(t, app, "GET", "/request-access", opts{}); res.StatusCode != 404 {
			t.Errorf("%q: GET /request-access %d, want 404", raw, res.StatusCode)
		}
		if _, page := do(t, app, "GET", "/login", opts{}); strings.Contains(page, `href="/request-access"`) {
			t.Errorf("%q: login page links to /request-access", raw)
		}
	}
}

// The form origin is allowed on /request-access only. Every other part of the
// policy stays as it is.
func TestRequestAccessCSP(t *testing.T) {
	unset := newAppWithAccess(t, "")
	loginUnset, _ := do(t, unset, "GET", "/login", opts{})
	loginCSP := loginUnset.Header.Get("Content-Security-Policy")

	app := newAppWithAccess(t, accessURL)
	res, _ := do(t, app, "GET", "/request-access", opts{})
	want := strings.Replace(loginCSP, "form-action 'self';", "form-action 'self' https://forms.example.com;", 1)
	if got := res.Header.Get("Content-Security-Policy"); got != want {
		t.Errorf("request-access CSP = %q, want %q", got, want)
	}

	login, _ := do(t, app, "GET", "/login", opts{})
	if got := login.Header.Get("Content-Security-Policy"); got != loginCSP {
		t.Errorf("login CSP changed: %q, want %q", got, loginCSP)
	}
}

// The forms service refuses a post without the human check, so the page must
// carry it, and only this page may load it.
func TestRequestAccessTurnstile(t *testing.T) {
	for _, key := range []string{"", "test-site-key"} {
		d := deps.New(testutil.NewDB(t), true, time.UTC)
		d.AccessFormURL = "https://forms.example.com/f/x"
		d.TurnstileSiteKey = key
		app, err := server.New(d, base)
		if err != nil {
			t.Fatal(err)
		}
		res, page := do(t, app, "GET", "/request-access", opts{})
		csp := res.Header.Get("Content-Security-Policy")
		for _, got := range []bool{
			strings.Contains(page, `data-sitekey="test-site-key"`),
			strings.Contains(page, `src="https://challenges.cloudflare.com/turnstile/v0/api.js"`),
			strings.Contains(csp, "script-src 'self' https://challenges.cloudflare.com;"),
			strings.Contains(csp, "frame-src https://challenges.cloudflare.com;"),
		} {
			if got != (key != "") {
				t.Errorf("key %q: widget or policy wrong, csp %q", key, csp)
			}
		}
		if login, _ := do(t, app, "GET", "/login", opts{}); strings.Contains(login.Header.Get("Content-Security-Policy"), "cloudflare") {
			t.Error("login page policy allows cloudflare")
		}
	}
}
