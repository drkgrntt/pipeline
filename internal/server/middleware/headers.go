package middleware

import (
	"strings"

	"github.com/gofiber/fiber/v2"
)

// csp allows only this site's files: no inline scripts or styles.
const csp = "default-src 'self'; frame-ancestors 'none'; base-uri 'self'; form-action 'self'; object-src 'none'"

// SecurityHeaders sets the response headers. HSTS needs HTTPS, so it is off
// locally.
func SecurityHeaders(hsts bool) fiber.Handler {
	return func(c *fiber.Ctx) error {
		c.Set("X-Content-Type-Options", "nosniff")
		c.Set("X-Frame-Options", "DENY")
		c.Set("Referrer-Policy", "same-origin")
		c.Set("Content-Security-Policy", csp)
		if hsts {
			c.Set("Strict-Transport-Security", "max-age=31536000")
		}
		// Contact data should not stay in browser or proxy caches.
		if !strings.HasPrefix(c.Path(), "/static/") {
			c.Set("Cache-Control", "no-store")
		}
		if c.Path() == "/static/sw.js" {
			// Lets the worker cover the whole site, and stops a proxy serving an
			// old one after a deploy.
			c.Set("Service-Worker-Allowed", "/")
			c.Set("Cache-Control", "no-cache")
		}
		return c.Next()
	}
}

// RequestAccessPath is the public access-request page. Its form posts to another
// origin, so it gets its own policy through AllowFormAction.
const RequestAccessPath = "/request-access"

// AllowFormAction lets the current page post a form to origin as well as this
// site. Nothing else in the policy changes.
func AllowFormAction(c *fiber.Ctx, origin string) {
	c.Set("Content-Security-Policy", strings.Replace(csp, "form-action 'self';", "form-action 'self' "+origin+";", 1))
}

// AllowTurnstile lets the current page load Cloudflare's human check. Call it
// after the page's policy is set.
func AllowTurnstile(c *fiber.Ctx) {
	const origin = "https://challenges.cloudflare.com"
	policy := string(c.Response().Header.Peek("Content-Security-Policy"))
	c.Set("Content-Security-Policy", strings.Replace(policy, "default-src 'self';",
		"default-src 'self'; script-src 'self' "+origin+"; frame-src "+origin+";", 1))
}
