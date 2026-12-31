package middleware

import (
	"github.com/gofiber/fiber/v2"

	"github.com/drkgrntt/appkit/httpx"
)

// SecurityHeaders sets the response headers. HSTS needs HTTPS, so it is off
// locally.
func SecurityHeaders(hsts bool) fiber.Handler {
	return httpx.SecurityHeaders(httpx.HeaderConfig{HSTS: hsts, ServiceWorker: "/static/sw.js"})
}

// RequestAccessPath is the public access-request page. Its form posts to another
// origin, so it gets its own policy through AllowFormAction.
const RequestAccessPath = "/request-access"

// AllowFormAction lets the current page post a form to origin as well as this
// site. Nothing else in the policy changes.
func AllowFormAction(c *fiber.Ctx, origin string) { httpx.AllowFormAction(c, origin) }

// AllowTurnstile lets the current page load Cloudflare's human check. Call it
// after the page's policy is set.
func AllowTurnstile(c *fiber.Ctx) { httpx.AllowTurnstile(c) }
