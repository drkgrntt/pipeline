package server_test

import (
	"encoding/json"
	"net/url"
	"strings"
	"testing"
)

func asText(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestSearchFindsPhoneNumbersIgnoringPunctuation(t *testing.T) {
	x := newTwoOrgs(t)
	mine := x.web.post("/contacts", url.Values{"name": {"Phoebe"}, "phone": {"(555) 010-2345"}})
	company := x.web.post("/companies", url.Values{"name": {"Dialtone"}, "phone": {"555.010.9999"}})
	if _, err := x.d.DB.Exec(`UPDATE contacts SET phone = '555-010-2345' WHERE id = $1`, x.b.contact); err != nil {
		t.Fatal(err)
	}
	s, err := connect(t, listen(t, x.web.app), x.tokenFor(x.a.org, "a", false))
	if err != nil {
		t.Fatal(err)
	}
	for q, want := range map[string]string{
		"5550102345": mine, "555.010.2345": mine, "555 010 2345": mine, "010-2345": mine,
		"(555) 010-9999": company, "5550109999": company,
	} {
		page := x.web.get("/search?q=" + url.QueryEscape(q))
		contains(t, "search "+q, page, `href="`+want+`"`, true)
		contains(t, "search "+q, page, "Bravo", false)
		got := asText(t, must(t, s, "search", map[string]any{"query": q}))
		contains(t, "MCP search "+q, got, idOf(want), true)
		contains(t, "MCP search "+q, got, "Bravo", false)
	}
	// Six digits is too few to be read as a phone number.
	contains(t, "six digits", x.web.get("/search?q=102345"), `href="`+mine+`"`, false)
}

func TestAStaleEditFormDoesNotChangeAMarkItDidNotTouch(t *testing.T) {
	c := signIn(t)
	for _, kind := range []string{"companies", "contacts"} {
		rec := c.post("/"+kind, url.Values{"name": {"Acme"}})
		c.get(rec+"/edit", `name="do_not_contact_was" value="0"`)

		// Someone else marks it after this form loaded.
		c.post(rec, url.Values{"name": {"Acme"}, "do_not_contact_was": {"0"}, "do_not_contact": {"1"}})
		c.post(rec, url.Values{"name": {"Acme stale"}, "do_not_contact_was": {"0"}})
		contains(t, kind+": stale unticked save", c.get(rec), dncBadge, true)

		// A form that doesn't say what it loaded with can't clear a mark.
		c.post(rec, url.Values{"name": {"Acme"}})
		contains(t, kind+": save with no loaded value", c.get(rec), dncBadge, true)

		// Unticking a box that loaded ticked clears it.
		c.get(rec+"/edit", `name="do_not_contact_was" value="1"`)
		c.post(rec, url.Values{"name": {"Acme"}, "do_not_contact_was": {"1"}})
		contains(t, kind+": deliberate untick", c.get(rec), dncBadge, false)

		// And a stale ticked form doesn't bring back a mark that was cleared.
		c.post(rec, url.Values{"name": {"Acme"}, "do_not_contact_was": {"1"}, "do_not_contact": {"1"}})
		contains(t, kind+": stale ticked save", c.get(rec), dncBadge, false)
	}
}

func TestMarkedRecordsCannotBeDeleted(t *testing.T) {
	c := signIn(t)
	for _, kind := range []string{"companies", "contacts"} {
		rec := c.post("/"+kind, url.Values{"name": {"Acme"}, "do_not_contact": {"1"}})
		res, body := do(t, c.app, "POST", rec+"/delete", opts{cookie: c.cookie, form: url.Values{}})
		if res.StatusCode != 422 || !strings.Contains(body, "marked do not contact") {
			t.Errorf("%s delete: %d %.300s", kind, res.StatusCode, body)
		}
		if res, _ := do(t, c.app, "GET", rec, opts{cookie: c.cookie}); res.StatusCode != 200 {
			t.Errorf("%s: the marked record is gone: %d", kind, res.StatusCode)
		}
		c.post(rec+"/archive", url.Values{})
	}
}

func TestArchivedMarkedRecordsStillShowInSearch(t *testing.T) {
	app, d := newApp(t)
	res, _ := do(t, app, "POST", "/login", opts{form: addUser(t, d)})
	c := client{t, app, cookieFrom(res).Value}
	s, err := connect(t, listen(t, app), newToken(t, d, false))
	if err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"companies", "contacts"} {
		marked := c.post("/"+kind, url.Values{"name": {"Zed marked"}, "do_not_contact": {"1"}})
		plain := c.post("/"+kind, url.Values{"name": {"Zed plain"}})
		c.post(marked+"/archive", url.Values{})
		c.post(plain+"/archive", url.Values{})
		for _, path := range []string{"/search?q=zed", "/" + kind + "?q=zed"} {
			page := c.get(path)
			contains(t, path, page, `href="`+marked+`"`, true)
			contains(t, path, page, "Archived</span>", true)
			contains(t, path, page, `href="`+plain+`"`, false)
		}
		got := asText(t, must(t, s, "search", map[string]any{"query": "zed"}))
		contains(t, "MCP search "+kind, got, idOf(marked), true)
		contains(t, "MCP search "+kind, got, idOf(plain), false)
		// The list without a search stays the active ones.
		contains(t, kind+" list", c.get("/"+kind), `href="`+marked+`"`, false)
	}
}
