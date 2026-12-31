package server_test

import (
	"net/url"
	"strings"
	"testing"
	"time"

	"pipeline/internal/server"
	"pipeline/internal/server/deps"
	"pipeline/internal/testutil"
)

// zoned signs in to an app configured for Auckland, at a moment that is the 5th
// there and still the 4th in Honolulu and UTC. It returns a GET that sends the
// browser's tz cookie, or none when tz is "-".
func zoned(t *testing.T) (deps.Deps, client, func(path, tz string) string) {
	t.Helper()
	auckland, err := time.LoadLocation("Pacific/Auckland")
	if err != nil {
		t.Fatal(err)
	}
	d := deps.New(testutil.NewDB(t), true, auckland)
	now := time.Date(2030, 3, 4, 13, 0, 0, 0, time.UTC)
	d.Now = func() time.Time { return now }
	app, err := server.New(d, base)
	if err != nil {
		t.Fatal(err)
	}
	res, _ := do(t, app, "POST", "/login", opts{form: addUser(t, d)})
	c := client{t, app, cookieFrom(res).Value}
	return d, c, func(path, tz string) string {
		t.Helper()
		o := opts{cookie: c.cookie}
		if tz != "-" {
			o.headers = map[string]string{"Cookie": "tz=" + tz}
		}
		res, body := do(t, app, "GET", path, o)
		if res.StatusCode != 200 {
			t.Fatalf("GET %s: %d", path, res.StatusCode)
		}
		return body
	}
}

func TestTodayFollowsTheBrowsersZone(t *testing.T) {
	_, c, get := zoned(t)
	company := c.post("/companies", url.Values{"name": {"Acme"}})
	c.post("/reminders", url.Values{"company_id": {idOf(company)}, "due_on": {"2030-03-04"}, "note": {"Call"}})

	for _, path := range []string{"/", "/reminders", company} {
		page := get(path, "Pacific/Honolulu")
		contains(t, "Honolulu "+path, page, "Due today", true)
		contains(t, "Auckland "+path, get(path, "-"), "Overdue 2030-03-04", true)
	}
	for _, path := range []string{"/reminders", company} {
		contains(t, path, get(path, "Pacific/Honolulu"), `type="date" value="2030-03-04"`, true)
	}
}

func TestAnUnusableZoneCookieFallsBackToTheConfiguredZone(t *testing.T) {
	_, _, get := zoned(t)
	for _, tz := range []string{"-", "", "Local", "Nowhere/City", "../../etc/passwd", "America/" + strings.Repeat("a", 60)} {
		contains(t, "tz="+tz, get("/reminders", tz), `type="date" value="2030-03-05"`, true)
	}
}

func TestTimestampsShowInTheBrowsersZone(t *testing.T) {
	d, c, get := zoned(t)
	company := c.post("/companies", url.Values{"name": {"Acme"}})
	c.post("/notes", url.Values{"company_id": {idOf(company)}, "body": {"Hello"}})
	do(t, c.app, "POST", "/tokens", opts{cookie: c.cookie, form: url.Values{"name": {"laptop"}}})
	const at = "2030-03-01 13:00:00+00"
	for _, q := range []string{
		`UPDATE activities SET created_at = $1`,
		`UPDATE api_tokens SET last_used_at = $1`,
		`UPDATE memberships SET created_at = $1`,
	} {
		if _, err := d.DB.Exec(q, at); err != nil {
			t.Fatal(err)
		}
	}
	for path, want := range map[string][2]string{
		company:    {"2030-03-01 03:00", "2030-03-02 02:00"},
		"/tokens":  {"last used 2030-03-01 03:00", "last used 2030-03-02 02:00"},
		"/members": {"joined 2030-03-01", "joined 2030-03-02"},
	} {
		contains(t, "Honolulu "+path, get(path, "Pacific/Honolulu"), want[0], true)
		contains(t, "Auckland "+path, get(path, "-"), want[1], true)
	}
}
