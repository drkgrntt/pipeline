package server_test

import (
	"crypto/sha256"
	"fmt"
	"regexp"
	"testing"
)

// The proxy caches CSS for hours, so its URL has to change with its content.
func TestStylesheetURLCarriesItsVersion(t *testing.T) {
	app, _ := newApp(t)

	_, page := do(t, app, "GET", "/login", opts{})
	link := regexp.MustCompile(`/static/css/app\.css[^"]*`).FindString(page)
	res, css := do(t, app, "GET", link, opts{})
	if res.StatusCode != 200 {
		t.Fatalf("GET %q: %d", link, res.StatusCode)
	}
	sum := sha256.Sum256([]byte(css))
	if want := fmt.Sprintf("/static/css/app.css?v=%x", sum[:6]); link != want {
		t.Errorf("link = %q, want %q", link, want)
	}
}

// The script sets the tz cookie, so a stale cached copy must not survive a deploy.
func TestScriptURLCarriesItsVersion(t *testing.T) {
	app, _ := newApp(t)

	_, page := do(t, app, "GET", "/login", opts{})
	link := regexp.MustCompile(`/static/js/app\.js[^"]*`).FindString(page)
	res, js := do(t, app, "GET", link, opts{})
	if res.StatusCode != 200 {
		t.Fatalf("GET %q: %d", link, res.StatusCode)
	}
	sum := sha256.Sum256([]byte(js))
	if want := fmt.Sprintf("/static/js/app.js?v=%x", sum[:6]); link != want {
		t.Errorf("link = %q, want %q", link, want)
	}
}
