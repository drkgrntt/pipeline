package controllers

import (
	"github.com/gofiber/fiber/v2"

	"pipeline/internal/apperr"
	"pipeline/internal/server/deps"
	"pipeline/internal/server/middleware"
	"pipeline/internal/views"
)

func init() {
	Register(func(app fiber.Router, d Deps) {
		// Public, GET only. Off (404) until ACCESS_FORM_URL is set.
		app.Get(middleware.RequestAccessPath, func(c *fiber.Ctx) error {
			if d.AccessFormURL == "" {
				return apperr.ErrNotFound
			}
			middleware.AllowFormAction(c, deps.AccessFormOrigin(d.AccessFormURL))
			if d.TurnstileSiteKey != "" {
				middleware.AllowTurnstile(c)
			}
			return Render(c, views.RequestAccess(d.AccessFormURL, d.TurnstileSiteKey))
		})
	})
}
