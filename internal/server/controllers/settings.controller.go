package controllers

import (
	"github.com/gofiber/fiber/v2"

	"github.com/drkgrntt/appkit/theme"

	"pipeline/internal/auth"
	"pipeline/internal/server/middleware"
	"pipeline/internal/views"
)

func init() {
	Register(func(app fiber.Router, d Deps) {
		page := func(c *fiber.Ctx, data views.SettingsData) error {
			data.Demo = middleware.OrgID(c) == auth.DemoOrgID
			return Render(c, views.Settings(data))
		}

		app.Get("/settings", func(c *fiber.Ctx) error { return page(c, views.SettingsData{}) })

		// Renames the org the session is working in; nothing the client sends
		// picks which one.
		app.Post("/settings/organization", middleware.RequireOwner(d), func(c *fiber.Ctx) error {
			typed := c.FormValue("name")
			err := d.Auth.RenameOrg(c.UserContext(), middleware.OrgID(c), typed)
			if err != nil {
				return fail(c, err, func(msg string) error {
					return page(c, views.SettingsData{OrgName: typed, Error: msg})
				})
			}
			return seeOther(c, "/settings")
		})

		// The choice is a cookie for this browser, so it needs no role.
		app.Post(theme.Path, theme.Handler(d.SecureCookies, d.Now))
	})
}
