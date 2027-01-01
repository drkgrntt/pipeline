package controllers

import (
	"github.com/a-h/templ"
	"github.com/drkgrntt/appkit/invite"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"github.com/drkgrntt/appkit/theme"

	"pipeline/internal/auth"
	"pipeline/internal/server/middleware"
	"pipeline/internal/views"
)

func init() {
	Register(func(app fiber.Router, d Deps) {
		var invites *invite.Invites
		connected := mountOAuth(app, d)
		page := func(c *fiber.Ctx, data views.SettingsData, inviteError, inviteMessage string) (err error) {
			data.Demo = middleware.OrgID(c) == auth.DemoOrgID
			if data.Invites, err = invites.Section(c, inviteError, inviteMessage); err != nil {
				return err
			}
			if data.Connected, err = connected.Section(c); err != nil {
				return err
			}
			return Render(c, views.Settings(data))
		}

		// Inviting people by email. Who invites, and into which org, come from the
		// session alone.
		invites = invite.Mount(app, invite.Config{
			DB: d.DB, Mail: d.Mail, Now: d.Now, BaseURL: d.BaseURL, App: "pipeline", Tasks: d.Tasks,
			BlockedUsers: []uuid.UUID{auth.DemoUserID, auth.DemoColleagueID},
			BlockedOrgs:  []uuid.UUID{auth.DemoOrgID},
			UserID:       middleware.UserID,
			OrgID:        middleware.OrgID,
			Zone:         d.Zone,
			Page: func(c *fiber.Ctx, title string, body templ.Component) error {
				return Render(c, views.SignedOut(title, body))
			},
			SettingsPage: func(c *fiber.Ctx, errText, message string) error {
				return page(c, views.SettingsData{}, errText, message)
			},
		})

		app.Get("/settings", func(c *fiber.Ctx) error { return page(c, views.SettingsData{}, "", "") })

		// Renames the org the session is working in; nothing the client sends
		// picks which one.
		app.Post("/settings/organization", middleware.RequireOwner(d), func(c *fiber.Ctx) error {
			typed := c.FormValue("name")
			err := d.Auth.RenameOrg(c.UserContext(), middleware.OrgID(c), typed)
			if err != nil {
				return fail(c, err, func(msg string) error {
					return page(c, views.SettingsData{OrgName: typed, Error: msg}, "", "")
				})
			}
			return seeOther(c, "/settings")
		})

		// The choice is a cookie for this browser, so it needs no role.
		app.Post(theme.Path, theme.Handler(d.SecureCookies, d.Now))
	})
}
