package server_test

import (
	"net/url"
	"strings"
	"testing"
)

const unknownID = "00000000-0000-0000-0000-000000000001"

func TestArchiveHidesARecordAndRestoreBringsItBack(t *testing.T) {
	c := signIn(t)
	for _, kind := range []struct{ plural, create, name string }{
		{"companies", "/companies", "Acme"},
		{"contacts", "/contacts", "Ann"},
		{"leads", "/leads", "Redesign"},
	} {
		form := url.Values{"name": {kind.name}}
		if kind.plural == "leads" {
			co := c.post("/companies", url.Values{"name": {"Host"}})
			form = url.Values{"title": {kind.name}, "company_id": {idOf(co)}}
		}
		path := c.post(kind.create, form)

		c.post(path+"/archive", url.Values{})
		if list := c.get("/" + kind.plural); strings.Contains(list, kind.name) {
			t.Errorf("%s: archived record still in the list", kind.plural)
		}
		c.get("/"+kind.plural+"?archived=1", kind.name)
		// The page and its history stay reachable, marked as archived with a way back.
		c.get(path, kind.name, "Archived", "Restore")
		if search := c.get("/search?q=" + kind.name); strings.Contains(search, `href="`+path+`"`) {
			t.Errorf("%s: archived record found by search", kind.plural)
		}

		c.post(path+"/unarchive", url.Values{})
		c.get("/"+kind.plural, kind.name)
		if page := c.get(path); strings.Contains(page, "Restore") {
			t.Errorf("%s: restore button on an active record", kind.plural)
		}
	}
}

func TestArchivedRecordsAreNotOfferedInPickers(t *testing.T) {
	c := signIn(t)
	company := c.post("/companies", url.Values{"name": {"Hidden Co"}})
	c.post(company+"/archive", url.Values{})
	for _, path := range []string{"/contacts/new", "/leads/new"} {
		if page := c.get(path); strings.Contains(page, "Hidden Co") {
			t.Errorf("%s offers an archived company", path)
		}
	}
}

func TestDeleteAsksFirstThenRemovesAnEmptyRecord(t *testing.T) {
	c := signIn(t)
	company := c.post("/companies", url.Values{"name": {"Empty Co"}})

	// Visiting the confirm page changes nothing.
	c.get(company+"/delete", "Empty Co", "cannot be undone")
	c.get(company, "Empty Co")

	if to := c.post(company+"/delete", url.Values{}); to != "/companies" {
		t.Errorf("redirect = %q", to)
	}
	res, _ := do(t, c.app, "GET", company, opts{cookie: c.cookie})
	if res.StatusCode != 404 {
		t.Errorf("after delete: %d, want 404", res.StatusCode)
	}
}

func TestDeleteIsRefusedWhileSomethingIsAttached(t *testing.T) {
	c := signIn(t)
	company := c.post("/companies", url.Values{"name": {"Busy Co"}})
	c.post("/contacts", url.Values{"name": {"Ann"}, "company_id": {idOf(company)}})

	res, body := do(t, c.app, "POST", company+"/delete", opts{cookie: c.cookie, form: url.Values{}})
	if res.StatusCode != 422 || !strings.Contains(body, "Archive it instead") {
		t.Errorf("delete with a contact: %d %.200s", res.StatusCode, body)
	}
	c.get(company, "Busy Co")
}

func TestArchiveAndDeleteUnknownIDs(t *testing.T) {
	c := signIn(t)
	for _, kind := range []string{"companies", "contacts", "leads"} {
		for _, x := range []struct{ method, suffix string }{
			{"POST", "/archive"}, {"POST", "/unarchive"}, {"GET", "/delete"}, {"POST", "/delete"},
		} {
			for _, id := range []string{unknownID, "nope"} {
				path := "/" + kind + "/" + id + x.suffix
				res, _ := do(t, c.app, x.method, path, opts{cookie: c.cookie, form: url.Values{}})
				if res.StatusCode != 404 {
					t.Errorf("%s %s: %d, want 404", x.method, path, res.StatusCode)
				}
			}
		}
	}
}

func TestArchiveNeedsAForm(t *testing.T) {
	// Archive and delete change data, so GET must not do either.
	c := signIn(t)
	company := c.post("/companies", url.Values{"name": {"Safe Co"}})
	for _, suffix := range []string{"/archive", "/unarchive"} {
		res, _ := do(t, c.app, "GET", company+suffix, opts{cookie: c.cookie})
		if res.StatusCode == 200 || res.StatusCode == 303 {
			t.Errorf("GET %s: %d", suffix, res.StatusCode)
		}
	}
	c.get("/companies", "Safe Co")
}
