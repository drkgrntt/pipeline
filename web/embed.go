// Package web holds the static assets, compiled into the binary.
package web

import (
	"crypto/sha256"
	"embed"
	"fmt"
)

//go:embed static
var Static embed.FS

// StylesheetURL changes whenever the stylesheet does, so a proxy or browser
// can't keep serving the old one after a deploy.
var StylesheetURL = versioned("css/app.css")

func versioned(name string) string {
	b, err := Static.ReadFile("static/" + name)
	if err != nil {
		panic(err) // a wrong name, caught by any run
	}
	sum := sha256.Sum256(b)
	return fmt.Sprintf("/static/%s?v=%x", name, sum[:6])
}
