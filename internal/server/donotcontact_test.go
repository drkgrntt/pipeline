package server_test

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

const (
	dncBadge = `<strong class="overdue">Do not contact</strong>`
	checked  = `name="do_not_contact" value="1" checked`
)

func TestDoNotContactIsSetAndClearedInTheWebApp(t *testing.T) {
	c := signIn(t)
	// Distinct names, so one search never finds the other's mark.
	for kind, name := range map[string]string{"companies": "Acme", "contacts": "Zed"} {
		rec := c.post("/"+kind, url.Values{"name": {name}, "do_not_contact": {"1"}})
		c.get(rec, dncBadge)
		c.get(rec+"/edit", checked)
		c.get("/"+kind, dncBadge)
		c.get("/search?q="+name, dncBadge)

		// An unticked box clears it.
		c.post(rec, url.Values{"name": {name}, "do_not_contact_was": {"1"}})
		for _, path := range []string{rec, "/" + kind, "/search?q=" + name} {
			contains(t, path, c.get(path), "Do not contact</strong>", false)
		}
		contains(t, rec+"/edit", c.get(rec+"/edit"), checked, false)

		c.post(rec, url.Values{"name": {name}, "do_not_contact": {"1"}})
		c.get(rec, dncBadge)
	}
	// The box starts unticked.
	for _, path := range []string{"/companies/new", "/contacts/new"} {
		contains(t, path, c.get(path, `name="do_not_contact"`), checked, false)
	}
}

// Whatever is attached to a flagged record warns too.
func TestDoNotContactShowsOnLeadsAndReminders(t *testing.T) {
	for _, flagged := range []string{"company", "contact", "contact's company"} {
		t.Run(flagged, func(t *testing.T) {
			c := signIn(t)
			company := c.post("/companies", url.Values{"name": {"Acme"}})
			// The contact's company differs from the lead's, to tell the two apart.
			employer := c.post("/companies", url.Values{"name": {"Employer"}})
			contact := c.post("/contacts", url.Values{"name": {"Ann"}, "company_id": {idOf(employer)}})
			lead := c.post("/leads", url.Values{"title": {"Redesign"}, "company_id": {idOf(company)}, "contact_id": {idOf(contact)}, "stage": {"new"}})
			c.post("/reminders", url.Values{"lead_id": {idOf(lead)}, "due_on": {"2000-01-01"}, "note": {"Call"}})

			pages := []string{"/", "/reminders", "/leads", lead}
			for _, path := range pages {
				contains(t, path, c.get(path), "Do not contact", false)
			}
			switch flagged {
			case "company":
				c.post(company, url.Values{"name": {"Acme"}, "do_not_contact": {"1"}})
			case "contact":
				c.post(contact, url.Values{"name": {"Ann"}, "company_id": {idOf(employer)}, "do_not_contact": {"1"}})
			default:
				c.post(employer, url.Values{"name": {"Employer"}, "do_not_contact": {"1"}})
				c.get(contact, "Do not contact")
				c.get("/contacts", dncBadge)
			}
			for _, path := range pages {
				c.get(path, "Do not contact")
			}
		})
	}
}

func TestDoNotContactWarnsOnCompanyAndContactReminders(t *testing.T) {
	for kind, field := range map[string]string{"companies": "company_id", "contacts": "contact_id"} {
		c := signIn(t)
		rec := c.post("/"+kind, url.Values{"name": {"Acme"}, "do_not_contact": {"1"}})
		c.post("/reminders", url.Values{field: {idOf(rec)}, "due_on": {"2000-01-01"}, "note": {"Call"}})
		c.get("/", dncBadge)
		c.get("/reminders", dncBadge)
	}
}

func TestMCPSetsButNeverClearsDoNotContact(t *testing.T) {
	app, d := newApp(t)
	s, err := connect(t, listen(t, app), newToken(t, d, true))
	if err != nil {
		t.Fatal(err)
	}
	id := func(tool string, args map[string]any) string { return must(t, s, tool, args)["id"].(string) }
	record := func(kind, id string) map[string]any {
		return must(t, s, "get_"+kind, map[string]any{"id": id})[kind].(map[string]any)
	}

	for _, kind := range []string{"company", "contact"} {
		plain := id("create_"+kind, map[string]any{"name": "Plain " + kind, "do_not_contact": false})
		if record(kind, plain)["do_not_contact"] != false {
			t.Errorf("%s starts flagged: %v", kind, record(kind, plain))
		}
		must(t, s, "update_"+kind, map[string]any{"id": plain, "do_not_contact": true})
		born := id("create_"+kind, map[string]any{"name": "Born " + kind, "do_not_contact": true})
		for _, v := range []string{plain, born} {
			// Neither an explicit false nor an unrelated edit clears it.
			_, msg := call(t, s, "update_"+kind, map[string]any{"id": v, "do_not_contact": false, "name": "Sneaky"})
			if !strings.Contains(msg, "web app") {
				t.Errorf("%s clear: %q", kind, msg)
			}
			must(t, s, "update_"+kind, map[string]any{"id": v, "name": "Renamed " + kind})
			if got := record(kind, v); got["do_not_contact"] != true || got["name"] != "Renamed "+kind {
				t.Errorf("%s: %v", kind, got)
			}
		}
	}

	company := id("create_company", map[string]any{"name": "Acme", "do_not_contact": true})
	contact := id("create_contact", map[string]any{"name": "Ann", "company_id": company})
	lead := id("create_lead", map[string]any{"title": "Redesign", "contact_id": contact})
	id("add_reminder", map[string]any{"lead_id": lead, "due_on": "2026-03-01", "note": "Call"})

	for tool, args := range map[string]map[string]any{
		"search":         {"query": "Ann"},
		"list_leads":     {},
		"list_reminders": {},
		"get_company":    {"id": company},
		"get_contact":    {"id": contact},
		"get_lead":       {"id": lead},
	} {
		text, _ := json.Marshal(must(t, s, tool, args))
		if !strings.Contains(string(text), `do_not_contact":true`) {
			t.Errorf("%s does not say do not contact: %s", tool, text)
		}
	}
	if got := record("contact", contact); got["company_do_not_contact"] != true || got["do_not_contact"] != false {
		t.Errorf("contact at a flagged company: %v", got)
	}
}

func TestOneOrgCannotTouchOrSeeAnothersDoNotContact(t *testing.T) {
	x := newTwoOrgs(t)
	if _, err := x.d.DB.Exec(`UPDATE companies SET do_not_contact = true WHERE id = $1`, x.b.company); err != nil {
		t.Fatal(err)
	}
	if _, err := x.d.DB.Exec(`UPDATE contacts SET do_not_contact = true WHERE id = $1`, x.b.contact); err != nil {
		t.Fatal(err)
	}
	before := x.fingerprint(x.b.org)

	// Org B's flags warn about nothing of org A's.
	for _, path := range []string{"/", "/reminders", "/leads", "/leads/" + x.a.lead, "/companies", "/companies/" + x.a.company,
		"/contacts", "/contacts/" + x.a.contact, "/search?q=a"} {
		contains(t, path, x.web.get(path), "Do not contact</strong>", false)
	}

	for path, id := range map[string]string{"/companies/": x.b.company, "/contacts/": x.b.contact} {
		// With no box ticked, this would clear the flag.
		res, _ := do(t, x.web.app, "POST", path+id, opts{cookie: x.web.cookie, form: url.Values{"name": {"Hijacked"}}})
		if res.StatusCode != http.StatusNotFound {
			t.Errorf("POST %s: %d, want 404", path, res.StatusCode)
		}
	}
	s, err := connect(t, listen(t, x.web.app), x.tokenFor(x.a.org, "a", true))
	if err != nil {
		t.Fatal(err)
	}
	for tool, id := range map[string]string{"update_company": x.b.company, "update_contact": x.b.contact} {
		for _, flag := range []bool{true, false} {
			_, msg := call(t, s, tool, map[string]any{"id": id, "do_not_contact": flag})
			if msg == "" || strings.Contains(msg, "web app") {
				t.Errorf("%s %v on org B: %q, want not found", tool, flag, msg)
			}
		}
	}
	if after := x.fingerprint(x.b.org); after != before {
		t.Errorf("org B's data changed:\n before %s\n after  %s", before, after)
	}
}
