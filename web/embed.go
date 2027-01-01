// Package web holds the static assets, compiled into the binary.
package web

import (
	"crypto/sha256"
	"embed"
	"fmt"

	"github.com/drkgrntt/appkit/ui"
)

//go:embed static
var files embed.FS

// Static is the app's static files, with the shared rules from appkit's base.css
// in front of css/app.css.
var Static = ui.WithBase(files, "static/css/app.css")

// StylesheetURL changes whenever the stylesheet does, so a proxy or browser
// can't keep serving the old one after a deploy.
var StylesheetURL = versioned("css/app.css")

// ScriptURL is the same for the app's script.
var ScriptURL = versioned("js/app.js")

func versioned(name string) string {
	b, err := Static.ReadFile("static/" + name)
	if err != nil {
		panic(err) // a wrong name, caught by any run
	}
	sum := sha256.Sum256(b)
	return fmt.Sprintf("/static/%s?v=%x", name, sum[:6])
}

// The icons are versioned too, so a redrawn one replaces the cached copy.
var (
	IconURL      = versioned("icons/icon-192.png")
	TouchIconURL = versioned("icons/apple-touch-icon.png")
)
