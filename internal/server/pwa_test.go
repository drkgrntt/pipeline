package server_test

import (
	"encoding/json"
	"strings"
	"testing"
)

// A phone fetches these without a session when installing the app.
func TestPWAFilesAreServedSignedOut(t *testing.T) {
	app, _ := newApp(t)

	_, page := do(t, app, "GET", "/login", opts{})
	for _, want := range []string{`href="/static/manifest.json"`, `rel="apple-touch-icon"`, `href="/static/icons/icon-192.png?v=`, `href="/static/icons/apple-touch-icon.png?v=`, `src="/static/js/app.js?v=`} {
		if !strings.Contains(page, want) {
			t.Errorf("page is missing %s", want)
		}
	}

	res, body := do(t, app, "GET", "/static/manifest.json", opts{})
	var m struct {
		StartURL string `json:"start_url"`
		Display  string `json:"display"`
		Icons    []struct{ Src string }
	}
	if err := json.Unmarshal([]byte(body), &m); err != nil {
		t.Fatalf("manifest: %d %v", res.StatusCode, err)
	}
	if m.StartURL != "/" || m.Display != "standalone" || len(m.Icons) == 0 {
		t.Errorf("manifest: %+v", m)
	}
	for _, icon := range m.Icons {
		if res, _ := do(t, app, "GET", icon.Src, opts{}); res.StatusCode != 200 {
			t.Errorf("GET %s: %d", icon.Src, res.StatusCode)
		}
	}

	// The worker lives under /static but has to control the whole site.
	res, _ = do(t, app, "GET", "/static/sw.js", opts{})
	if res.StatusCode != 200 || res.Header.Get("Service-Worker-Allowed") != "/" || res.Header.Get("Cache-Control") != "no-cache" {
		t.Errorf("worker: %d %v", res.StatusCode, res.Header)
	}
	if res, _ := do(t, app, "GET", "/static/offline.html", opts{}); res.StatusCode != 200 {
		t.Errorf("offline page: %d", res.StatusCode)
	}
}
