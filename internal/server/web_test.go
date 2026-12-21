package server_test

import (
	"net/url"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v2"
)

// client is a signed-in browser.
type client struct {
	t      *testing.T
	app    *fiber.App
	cookie string
}

func signIn(t *testing.T) client {
	app, d := newApp(t)
	res, _ := do(t, app, "POST", "/login", opts{form: addUser(t, d)})
	return client{t, app, cookieFrom(res).Value}
}

func (c client) get(path string, want ...string) string {
	c.t.Helper()
	res, body := do(c.t, c.app, "GET", path, opts{cookie: c.cookie})
	if res.StatusCode != 200 {
		c.t.Fatalf("GET %s: %d %s", path, res.StatusCode, body)
	}
	for _, w := range want {
		if !strings.Contains(body, w) {
			c.t.Errorf("GET %s: missing %q", path, w)
		}
	}
	return body
}

// post submits a form that should succeed and returns where it redirects.
func (c client) post(path string, form url.Values) string {
	c.t.Helper()
	res, body := do(c.t, c.app, "POST", path, opts{cookie: c.cookie, form: form})
	if res.StatusCode != 303 {
		c.t.Fatalf("POST %s: %d %s", path, res.StatusCode, body)
	}
	return res.Header.Get("Location")
}

func idOf(path string) string { return path[strings.LastIndex(path, "/")+1:] }

func TestAddViewEditAndFind(t *testing.T) {
	c := signIn(t)

	company := c.post("/companies", url.Values{"name": {"Acme <b>"}, "website": {"javascript:alert(1)"}})
	contact := c.post("/contacts", url.Values{"name": {"Ann"}, "email": {"ann@example.com"}, "company_id": {idOf(company)}})
	lead := c.post("/leads", url.Values{"title": {"Redesign"}, "contact_id": {idOf(contact)}, "stage": {"new"}, "value": {"2,500"}})

	// Text is escaped and a script address never becomes a link.
	if page := c.get(company, "Acme &lt;b&gt;", "Ann", "Redesign"); strings.Contains(page, `href="javascript:`) {
		t.Error("script link rendered")
	}
	c.get(contact, "ann@example.com", "Redesign")
	c.get(lead, "$2,500.00", "Acme")

	c.post(company, url.Values{"name": {"Acme Ltd"}})
	c.post(contact, url.Values{"name": {"Ann Lee"}, "company_id": {idOf(company)}})
	c.post(lead, url.Values{"title": {"Rebuild"}, "company_id": {idOf(company)}, "stage": {"qualified"}})
	c.get(company+"/edit", `value="Acme Ltd"`)
	c.get(contact+"/edit", `value="Ann Lee"`)
	c.get(lead+"/edit", `value="Rebuild"`)
	c.get(lead, "Stage changed from new to qualified")

	if to := c.post(lead+"/stage", url.Values{"stage": {"won"}}); to != lead {
		t.Errorf("stage redirect: %s", to)
	}
	c.get("/leads?stage=won", "Rebuild")
	c.get("/", "Pipeline")

	if to := c.post("/notes", url.Values{"lead_id": {idOf(lead)}, "body": {"Budget agreed"}}); to != lead {
		t.Errorf("note redirect: %s", to)
	}
	// A note on a lead shows on its company too.
	c.get(company, "Budget agreed")

	c.post("/reminders", url.Values{"contact_id": {idOf(contact)}, "due_on": {"2000-01-01"}, "note": {"Send quote"}})
	page := c.get("/", "Send quote", "Overdue")
	start := strings.Index(page, `action="/reminders/`) + len(`action="`)
	done := page[start : start+strings.Index(page[start:], `"`)]
	if to := c.post(done, url.Values{"from": {"https://evil.example"}}); to != "/reminders" {
		t.Errorf("redirected to %s", to)
	}
	c.get("/reminders?done=1", "Send quote", "Reopen")
	if strings.Contains(c.get("/"), "Send quote") {
		t.Error("done reminder still due")
	}
	reminder := strings.TrimSuffix(done, "/done")
	c.get(reminder+"/edit", "Send quote")
	c.post(reminder, url.Values{"due_on": {"2000-02-02"}, "note": {"Send the quote"}})
	c.get("/reminders?done=1", "Send the quote", "2000-02-02")

	for q, want := range map[string]string{
		"acme": "Acme Ltd", "ann": "Ann Lee", "rebuild": "Rebuild", "budget": "Budget agreed", "zzz": "Nothing found.",
	} {
		c.get("/search?q="+q, want)
	}
	c.get("/companies?q=acme", "Acme Ltd")
	c.get("/contacts?q=ann", "Ann Lee")
}

func TestBadInput(t *testing.T) {
	c := signIn(t)
	const missing = "00000000-0000-0000-0000-000000000001"
	for _, x := range []struct {
		method, path string
		form         url.Values
		want         int
	}{
		{"POST", "/companies", url.Values{"name": {" "}}, 422},
		{"POST", "/contacts", url.Values{"name": {"A"}, "email": {"nope"}}, 422},
		{"POST", "/contacts", url.Values{"name": {"A"}, "company_id": {"x"}}, 422},
		{"POST", "/leads", url.Values{"title": {"x"}}, 422},
		{"POST", "/leads", url.Values{"title": {"x"}, "company_id": {missing}}, 422},
		{"POST", "/leads", url.Values{"title": {"x"}, "value": {"lots"}}, 422},
		{"POST", "/reminders", url.Values{"note": {"x"}, "due_on": {"tomorrow"}}, 422},
		{"POST", "/notes", url.Values{"body": {"x"}}, 422},
		{"GET", "/leads?stage=maybe", nil, 422},
		{"GET", "/companies/" + missing, nil, 404},
		{"GET", "/contacts/nope", nil, 404},
		{"GET", "/leads/" + missing, nil, 404},
		{"GET", "/notes/" + missing + "/edit", nil, 404},
		{"POST", "/companies/" + missing, url.Values{"name": {"x"}}, 404},
		{"POST", "/leads/" + missing + "/stage", url.Values{"stage": {"won"}}, 404},
		{"POST", "/reminders/" + missing + "/done", url.Values{}, 404},
	} {
		res, body := do(t, c.app, x.method, x.path, opts{cookie: c.cookie, form: x.form})
		if res.StatusCode != x.want {
			t.Errorf("%s %s %v: %d, want %d (%.200s)", x.method, x.path, x.form, res.StatusCode, x.want, body)
		}
	}
}
