package server_test

import (
	"net/url"
	"strings"
	"testing"
)

func TestCompanyPhoneAndLeadSourceInTheWebApp(t *testing.T) {
	c := signIn(t)
	company := c.post("/companies", url.Values{"name": {"Acme"}, "phone": {"555-0100"}})
	c.get(company, "555-0100")
	c.get(company+"/edit", `value="555-0100"`)
	c.post(company, url.Values{"name": {"Acme"}, "phone": {"555-0199"}})
	c.get(company, "555-0199")

	lead := c.post("/leads", url.Values{"title": {"Redesign"}, "company_id": {idOf(company)}, "stage": {"new"}, "source": {"ad: SAL"}})
	for _, path := range []string{lead, "/leads", company} {
		c.get(path, "ad: SAL")
	}
	c.get(lead+"/edit", `value="ad: SAL"`)
	c.post(lead, url.Values{"title": {"Redesign"}, "company_id": {idOf(company)}, "stage": {"new"}, "source": {"referral"}})
	c.get(lead, "referral")

	long := strings.Repeat("x", 201)
	for path, form := range map[string]url.Values{
		company: {"name": {"Acme"}, "phone": {long}},
		lead:    {"title": {"Redesign"}, "company_id": {idOf(company)}, "source": {long}},
	} {
		if res, _ := do(t, c.app, "POST", path, opts{cookie: c.cookie, form: form}); res.StatusCode != 422 {
			t.Errorf("POST %s with a long value: %d, want 422", path, res.StatusCode)
		}
	}
}

func TestCompanyPhoneAndLeadSourceOverMCP(t *testing.T) {
	app, d := newApp(t)
	s, err := connect(t, listen(t, app), newToken(t, d, true))
	if err != nil {
		t.Fatal(err)
	}
	company := must(t, s, "create_company", map[string]any{"name": "Acme", "phone": "555-0100"})["id"].(string)
	lead := must(t, s, "create_lead", map[string]any{"title": "Redesign", "company_id": company, "source": "ad: SAL"})["id"].(string)
	check := func(phone, source string) {
		t.Helper()
		contains(t, "get_company", asText(t, must(t, s, "get_company", map[string]any{"id": company})), `"phone":"`+phone+`"`, true)
		contains(t, "get_lead", asText(t, must(t, s, "get_lead", map[string]any{"id": lead})), `"source":"`+source+`"`, true)
		contains(t, "list_leads", asText(t, must(t, s, "list_leads", map[string]any{})), `"source":"`+source+`"`, true)
	}
	check("555-0100", "ad: SAL")
	// Fields left out are unchanged.
	must(t, s, "update_company", map[string]any{"id": company, "name": "Acme Ltd"})
	must(t, s, "update_lead", map[string]any{"id": lead, "title": "Rebuild"})
	check("555-0100", "ad: SAL")
	must(t, s, "update_company", map[string]any{"id": company, "phone": "555-0199"})
	must(t, s, "update_lead", map[string]any{"id": lead, "source": "referral"})
	check("555-0199", "referral")
	long := strings.Repeat("x", 201)
	for tool, args := range map[string]map[string]any{
		"update_company": {"id": company, "phone": long},
		"update_lead":    {"id": lead, "source": long},
	} {
		if _, msg := call(t, s, tool, args); !strings.Contains(msg, "too long") {
			t.Errorf("%s long value: %q", tool, msg)
		}
	}
}
