package server_test

import (
	"net/url"
	"strings"
	"testing"
)

func TestLeadsPageShowsIdleDaysAndTheStaleFilter(t *testing.T) {
	app, d := newApp(t)
	res, _ := do(t, app, "POST", "/login", opts{form: addUser(t, d)})
	c := client{t, app, cookieFrom(res).Value}

	company := idOf(c.post("/companies", url.Values{"name": {"Acme"}}))
	c.post("/leads", url.Values{"title": {"Fresh deal"}, "company_id": {company}})
	c.post("/leads", url.Values{"title": {"Quiet deal"}, "company_id": {company}})
	c.post("/leads", url.Values{"title": {"Closed deal"}, "company_id": {company}, "stage": {"won"}})
	if _, err := d.DB.Exec(`UPDATE leads SET updated_at = now() - interval '30 days' WHERE title IN ('Quiet deal', 'Closed deal')`); err != nil {
		t.Fatal(err)
	}

	all := c.get("/leads", "Fresh deal", "Quiet deal", "Stale: idle 30 days", "active today", "Stale (14+ days)")
	if strings.Count(all, "Stale: ") != 1 {
		t.Errorf("only the open, quiet lead is marked stale")
	}
	stale := c.get("/leads?stale=1", "Quiet deal")
	if strings.Contains(stale, "Fresh deal") || strings.Contains(stale, "Closed deal") {
		t.Error("the stale filter shows fresh or closed leads")
	}
	c.get("/leads?stale=1&sort=idle&q=quiet", "Quiet deal")
	// An unknown sort falls back to the default instead of reaching SQL.
	c.get("/leads?sort=title;DROP", "Fresh deal")
}
