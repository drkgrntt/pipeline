package server_test

import (
	"context"
	"net/url"
	"strings"
	"testing"
	"time"

	"pipeline/internal/auth"
	"pipeline/internal/desk"
	"pipeline/internal/server"
	"pipeline/internal/server/deps"
	"pipeline/internal/testutil"
)

func TestFeedbackLink(t *testing.T) {
	for _, on := range []bool{false, true} {
		d := deps.New(testutil.NewDB(t), true, time.UTC)
		if on {
			d.Desk = &desk.Link{URL: "https://desk.example.com", ProjectID: "p1", Secret: "s"}
		}
		app, err := server.New(d, base)
		if err != nil {
			t.Fatal(err)
		}
		if res, _ := do(t, app, "GET", "/feedback", opts{}); res.StatusCode != 303 || res.Header.Get("Location") != "/login" {
			t.Errorf("signed out: %d %s", res.StatusCode, res.Header.Get("Location"))
		}
		res, _ := do(t, app, "POST", "/login", opts{form: addUser(t, d)})
		cookie := cookieFrom(res).Value
		_, home := do(t, app, "GET", "/", opts{cookie: cookie})
		if strings.Contains(home, `href="/feedback" target="_blank" rel="noopener"`) != on {
			t.Errorf("on=%v: nav link wrong", on)
		}
		res, _ = do(t, app, "GET", "/feedback", opts{cookie: cookie})
		to := res.Header.Get("Location")
		if !on {
			if res.StatusCode != 404 {
				t.Errorf("off: %d", res.StatusCode)
			}
		} else if res.StatusCode != 303 || !strings.HasPrefix(to, "https://desk.example.com/f/p1/enter?t=") || strings.Contains(to, "a@b.co") {
			t.Errorf("on: %d %s", res.StatusCode, to)
		}
	}
}

// The demo login is shared with strangers, so it gets no way into desk.
func TestTheDemoUserGetsNoFeedback(t *testing.T) {
	d := deps.New(testutil.NewDB(t), true, time.UTC)
	d.Desk = &desk.Link{URL: "https://desk.example.com", ProjectID: "p1", Secret: "s"}
	app, err := server.New(d, base)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.Auth.CreateUser(context.Background(), "demo@example.com", "password123"); err != nil {
		t.Fatal(err)
	}
	if _, err := d.DB.Exec(`UPDATE users SET id = $1 WHERE email = 'demo@example.com'`, auth.DemoUserID); err != nil {
		t.Fatal(err)
	}
	if err := d.Auth.AddMember(context.Background(), auth.DemoUserID, ensureOrg(t, d), auth.RoleMember); err != nil {
		t.Fatal(err)
	}
	res, _ := do(t, app, "POST", "/login", opts{form: url.Values{"email": {"demo@example.com"}, "password": {"password123"}}})
	cookie := cookieFrom(res).Value

	res, home := do(t, app, "GET", "/", opts{cookie: cookie})
	if res.StatusCode != 200 {
		t.Fatalf("home: %d", res.StatusCode)
	}
	if strings.Contains(home, `href="/feedback"`) {
		t.Error("the demo user is shown the Feedback link")
	}
	if res, _ := do(t, app, "GET", "/feedback", opts{cookie: cookie}); res.StatusCode != 404 {
		t.Errorf("GET /feedback: %d, want 404", res.StatusCode)
	}
}
