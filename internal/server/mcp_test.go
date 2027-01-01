package server_test

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"pipeline/internal/apitokens"
	"pipeline/internal/companies"
	"pipeline/internal/server/deps"
)

// listen serves the real app on loopback so the SDK client can reach it.
func listen(t *testing.T, app *fiber.App) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go app.Listener(ln)                                        //nolint:errcheck // ends at shutdown
	t.Cleanup(func() { app.ShutdownWithTimeout(time.Second) }) //nolint:errcheck
	return "http://" + ln.Addr().String() + "/mcp"
}

type bearer string

func (b bearer) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	if b != "" {
		r.Header.Set("Authorization", "Bearer "+string(b))
	}
	return http.DefaultTransport.RoundTrip(r)
}

func connect(t *testing.T, endpoint, token string) (*sdk.ClientSession, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	s, err := sdk.NewClient(&sdk.Implementation{Name: "test", Version: "1"}, nil).Connect(ctx,
		&sdk.StreamableClientTransport{Endpoint: endpoint, HTTPClient: &http.Client{Transport: bearer(token)}, MaxRetries: -1}, nil)
	if err == nil {
		t.Cleanup(func() { s.Close() })
	}
	return s, err
}

func newToken(t *testing.T, d deps.Deps, canWrite bool) string {
	t.Helper()
	secret, err := apitokens.Create(testOrg(t, d), d.DB, "test", canWrite, uuid.Nil)
	if err != nil {
		t.Fatal(err)
	}
	return secret
}

// call runs a tool and returns its JSON, or the error text.
func call(t *testing.T, s *sdk.ClientSession, name string, args map[string]any) (map[string]any, string) {
	t.Helper()
	res, err := s.CallTool(context.Background(), &sdk.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		return nil, err.Error()
	}
	text := res.Content[0].(*sdk.TextContent).Text
	if res.IsError {
		return nil, text
	}
	var out map[string]any
	if err := json.Unmarshal([]byte(text), &out); err != nil {
		t.Fatalf("%s: %v in %s", name, err, text)
	}
	return out, ""
}

func must(t *testing.T, s *sdk.ClientSession, name string, args map[string]any) map[string]any {
	t.Helper()
	out, msg := call(t, s, name, args)
	if msg != "" {
		t.Fatalf("%s: %s", name, msg)
	}
	return out
}

func items(out map[string]any) []any { return out["items"].([]any) }

func toolNames(t *testing.T, s *sdk.ClientSession) []string {
	t.Helper()
	res, err := s.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, tool := range res.Tools {
		names = append(names, tool.Name)
	}
	return names
}

var writeTools = []string{"create_company", "update_company", "create_contact", "update_contact",
	"create_lead", "update_lead", "add_note", "update_note", "add_reminder", "update_reminder"}

func TestMCPReadOnlyToken(t *testing.T) {
	app, d := newApp(t)
	company, err := companies.Create(testOrg(t, d), d.DB, companies.Input{Name: "Acme"})
	if err != nil {
		t.Fatal(err)
	}
	endpoint := listen(t, app)
	s, err := connect(t, endpoint, newToken(t, d, false))
	if err != nil {
		t.Fatal(err)
	}
	names := toolNames(t, s)
	for _, n := range writeTools {
		if slices.Contains(names, n) {
			t.Errorf("read-only token is offered %s", n)
		}
		if _, msg := call(t, s, n, map[string]any{"name": "x", "id": company.String()}); msg == "" {
			t.Errorf("read-only token ran %s", n)
		}
	}
	var rows int
	if err := d.DB.QueryRow(`SELECT count(*) FROM companies`).Scan(&rows); err != nil || rows != 1 {
		t.Fatalf("read-only token wrote: %d %v", rows, err)
	}
	must(t, s, "search", map[string]any{})

	// Revocation bites on the next request.
	if _, err := d.DB.Exec(`UPDATE api_tokens SET revoked_at = now()`); err != nil {
		t.Fatal(err)
	}
	if _, msg := call(t, s, "search", map[string]any{}); msg == "" {
		t.Error("revoked token still works")
	}
	for _, token := range []string{"", "pipeline_wrong"} {
		if _, err := connect(t, endpoint, token); err == nil {
			t.Errorf("connected with %q", token)
		}
	}
}

func TestMCPManagesThePipeline(t *testing.T) {
	app, d := newApp(t)
	s, err := connect(t, listen(t, app), newToken(t, d, true))
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range writeTools {
		if !slices.Contains(toolNames(t, s), n) {
			t.Errorf("missing %s", n)
		}
	}
	id := func(tool string, args map[string]any) string { return must(t, s, tool, args)["id"].(string) }

	company := id("create_company", map[string]any{"name": "Acme", "website": "https://acme.example"})
	contact := id("create_contact", map[string]any{"name": "Ann", "company_id": company, "email": "ann@acme.example"})
	lead := id("create_lead", map[string]any{"title": "Redesign", "contact_id": contact, "value": "2500"})
	note := id("add_note", map[string]any{"lead_id": lead, "body": "Budget agreed"})
	reminder := id("add_reminder", map[string]any{"lead_id": lead, "due_on": "2026-03-01", "note": "Send quote"})

	// Fields left out of an update are kept.
	must(t, s, "update_company", map[string]any{"id": company, "name": "Acme Ltd"})
	must(t, s, "update_contact", map[string]any{"id": contact, "phone": "555"})
	must(t, s, "update_lead", map[string]any{"id": lead, "stage": "proposal"})
	must(t, s, "update_note", map[string]any{"id": note, "body": "Budget signed off"})
	must(t, s, "update_reminder", map[string]any{"id": reminder, "note": "Send the quote"})

	got := must(t, s, "get_company", map[string]any{"id": company})
	text, _ := json.Marshal(got)
	for _, want := range []string{`"Acme Ltd"`, `https://acme.example`, `ann@acme.example`, `"2,500.00"`, `"proposal"`,
		"Stage changed from new to proposal", "Budget signed off", "Send the quote", "2026-03-01"} {
		if !strings.Contains(string(text), want) {
			t.Errorf("company is missing %s: %s", want, text)
		}
	}
	person := must(t, s, "get_contact", map[string]any{"id": contact})["contact"].(map[string]any)
	if person["email"] != "ann@acme.example" || person["phone"] != "555" || person["company_id"] != company {
		t.Errorf("contact: %v", person)
	}

	due := func(args map[string]any) int { return len(items(must(t, s, "list_reminders", args))) }
	if due(map[string]any{"due_before": "2026-02-01"}) != 0 || due(map[string]any{"due_before": "2026-03-01"}) != 1 {
		t.Error("due_before")
	}
	must(t, s, "update_reminder", map[string]any{"id": reminder, "done": true})
	if due(map[string]any{}) != 0 || due(map[string]any{"done": true}) != 1 {
		t.Error("done")
	}
	if n := len(items(must(t, s, "list_leads", map[string]any{"stage": "won"}))); n != 0 {
		t.Errorf("won leads: %d", n)
	}
	// "" clears the value.
	must(t, s, "update_lead", map[string]any{"id": lead, "value": ""})
	if l := must(t, s, "get_lead", map[string]any{"id": lead})["lead"].(map[string]any); l["value_cents"] != nil || l["stage"] != "proposal" {
		t.Errorf("lead: %v", l)
	}

	for name, args := range map[string]map[string]any{
		"create_lead":    {"title": "x"},
		"update_lead":    {"id": lead, "stage": "maybe"},
		"add_note":       {"lead_id": lead, "contact_id": contact, "body": "x"},
		"add_reminder":   {"note": "x", "due_on": "soon"},
		"update_company": {"id": "00000000-0000-0000-0000-000000000001", "name": "x"},
		"get_lead":       {"id": "junk"},
	} {
		if _, msg := call(t, s, name, args); msg == "" || msg == "something went wrong" {
			t.Errorf("%s %v: %q", name, args, msg)
		}
	}
}

func TestMCPAuth(t *testing.T) {
	app, d := newApp(t)
	good := newToken(t, d, true)
	const initialize = `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"t","version":"1"}}}`
	post := func(path, auth, origin, ip string) int {
		t.Helper()
		req, _ := http.NewRequest("POST", path, strings.NewReader(initialize))
		req.Host = "crm.test"
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		for k, v := range map[string]string{"Authorization": auth, "Origin": origin, "X-Real-IP": ip} {
			if v != "" {
				req.Header.Set(k, v)
			}
		}
		res, err := app.Test(req, -1)
		if err != nil {
			t.Fatal(err)
		}
		return res.StatusCode
	}
	ok := "Bearer " + good
	for _, c := range []struct {
		auth, origin string
		want         int
	}{
		{ok, "", 200},
		{ok, base, 200},
		{"bearer " + good, "", 200},
		{ok, "https://evil.example", 403},
		{ok, "null", 403},
		{"", "", 401},
		{good, "", 401},
		{"Basic " + good, "", 401},
		{"Bearer nope", "", 401},
	} {
		if got := post("/mcp", c.auth, c.origin, ""); got != c.want {
			t.Errorf("auth=%.12q origin=%q: %d, want %d", c.auth, c.origin, got, c.want)
		}
	}

	// The exemption is exactly /mcp.
	for _, path := range []string{"/mcp/", "/MCP", "/mcp/x", "/mcpx"} {
		if got := post(path, ok, base, ""); got != 401 {
			t.Errorf("POST %s: %d", path, got)
		}
		if got := post(path, ok, "https://evil.example", ""); got != 403 {
			t.Errorf("POST %s foreign: %d", path, got)
		}
	}

	for range 10 {
		if got := post("/mcp", "Bearer pipeline_guess", "", "9.9.9.9"); got != 401 {
			t.Fatalf("guess: %d", got)
		}
	}
	if got := post("/mcp", "Bearer pipeline_guess", "", "9.9.9.9"); got != 429 {
		t.Errorf("limited: %d", got)
	}
	// Clients share addresses, so a good token is still served.
	if got := post("/mcp", ok, "", "9.9.9.9"); got != 200 {
		t.Errorf("good token from a limited address: %d", got)
	}
	if got := post("/mcp", ok, "", "8.8.8.8"); got != 200 {
		t.Errorf("other client: %d", got)
	}
}

func TestTokensPage(t *testing.T) {
	app, d := newApp(t)
	res, _ := do(t, app, "POST", "/login", opts{form: addUser(t, d)})
	cookie := cookieFrom(res).Value
	const page = "/tokens"

	res, body := do(t, app, "POST", page, opts{cookie: cookie, form: url.Values{"name": {""}}})
	if res.StatusCode != 422 || !strings.Contains(body, "Enter a name.") {
		t.Fatalf("empty name: %d", res.StatusCode)
	}
	res, body = do(t, app, "POST", page, opts{cookie: cookie, form: url.Values{"name": {"Laptop"}}})
	secret := regexp.MustCompile(`pipeline_[\w-]{43}`).FindString(body)
	if res.StatusCode != 200 || secret == "" {
		t.Fatalf("create: %d", res.StatusCode)
	}
	tok, err := apitokens.Authenticate(context.Background(), d.DB, secret, d.Now())
	if err != nil || tok.CanWrite {
		t.Fatalf("token: %+v %v", tok, err)
	}
	res, body = do(t, app, "GET", page, opts{cookie: cookie})
	if res.StatusCode != 200 || strings.Contains(body, secret) || !strings.Contains(body, "Laptop") {
		t.Fatalf("list: %d", res.StatusCode)
	}

	revoke := page + "/" + tok.ID.String() + "/revoke"
	if res, _ := do(t, app, "GET", revoke, opts{cookie: cookie}); res.StatusCode != 200 {
		t.Fatalf("confirm: %d", res.StatusCode)
	}
	if res, _ := do(t, app, "POST", revoke, opts{cookie: cookie, headers: map[string]string{"Origin": "https://evil.example"}}); res.StatusCode != 403 {
		t.Fatalf("cross-origin revoke: %d", res.StatusCode)
	}
	if res, _ := do(t, app, "POST", revoke, opts{cookie: cookie}); res.StatusCode != 303 {
		t.Fatalf("revoke: %d", res.StatusCode)
	}
	if _, err := apitokens.Authenticate(context.Background(), d.DB, secret, d.Now()); err == nil {
		t.Error("revoked token works")
	}
	if res, _ := do(t, app, "GET", page+"/junk/revoke", opts{cookie: cookie}); res.StatusCode != 404 {
		t.Errorf("junk id: %d", res.StatusCode)
	}
}

func TestListLeadsStaleAndLimit(t *testing.T) {
	app, d := newApp(t)
	s, err := connect(t, listen(t, app), newToken(t, d, true))
	if err != nil {
		t.Fatal(err)
	}
	co := must(t, s, "create_company", map[string]any{"name": "Acme"})["id"]
	for _, title := range []string{"One", "Two", "Three"} {
		must(t, s, "create_lead", map[string]any{"title": title, "company_id": co})
	}
	stale := func(args map[string]any) map[string]any {
		args["stale"] = true
		return must(t, s, "list_leads", args)
	}
	if n := len(items(stale(map[string]any{}))); n != 0 {
		t.Fatalf("new leads are stale: %d", n)
	}
	// Two and Three go quiet; Three is quieter. One stays fresh.
	for title, days := range map[string]int{"Two": 20, "Three": 45} {
		if _, err := d.DB.Exec(`UPDATE leads SET updated_at = now() - make_interval(days => $2) WHERE title = $1`, title, days); err != nil {
			t.Fatal(err)
		}
	}
	got := items(stale(map[string]any{}))
	if len(got) != 2 || got[0].(map[string]any)["title"] != "Three" || got[0].(map[string]any)["days_idle"] != float64(45) ||
		got[0].(map[string]any)["stale"] != true {
		t.Errorf("stale list: %v", got)
	}
	limited := stale(map[string]any{"limit": 1})
	if len(items(limited)) != 1 || limited["has_more"] != true {
		t.Errorf("limit 1: %v", limited)
	}
	// Without the flag every lead comes back, each with its idle days.
	if all := items(must(t, s, "list_leads", map[string]any{})); len(all) != 3 || all[0].(map[string]any)["days_idle"] == nil {
		t.Errorf("all leads: %v", all)
	}
}
