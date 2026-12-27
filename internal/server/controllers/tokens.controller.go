package controllers

import (
	"github.com/gofiber/fiber/v2"

	"pipeline/internal/apitokens"
	"pipeline/internal/server/middleware"
	"pipeline/internal/views"
)

func init() {
	Register(func(app fiber.Router, d Deps) {
		// API tokens decide who can reach the org's data, so only an owner
		// manages them.
		app.Use("/tokens", middleware.RequireOwner(d))

		// page renders the list; data carries the form or a just-made token.
		page := func(c *fiber.Ctx, data views.TokensData) (err error) {
			if data.Tokens, err = apitokens.List(c.UserContext(), d.DB); err != nil {
				return err
			}
			data.Location = d.Location
			return Render(c, views.Tokens(data))
		}

		app.Get("/tokens", func(c *fiber.Ctx) error { return page(c, views.TokensData{}) })

		// The token is rendered straight from the POST, not after a redirect, so
		// it is never put in a URL or cookie.
		app.Post("/tokens", func(c *fiber.Ctx) error {
			data := views.TokensData{Name: c.FormValue("name"), CanWrite: c.FormValue("can_write") != ""}
			secret, err := apitokens.Create(c.UserContext(), d.DB, data.Name, data.CanWrite, middleware.UserID(c))
			if err != nil {
				return fail(c, err, func(msg string) error {
					data.Error = msg
					return page(c, data)
				})
			}
			return page(c, views.TokensData{Created: secret})
		})

		load := func(c *fiber.Ctx) (apitokens.Token, error) {
			id, err := ParamID(c, "id")
			if err != nil {
				return apitokens.Token{}, err
			}
			return apitokens.Get(c.UserContext(), d.DB, id)
		}

		app.Get("/tokens/:id/revoke", func(c *fiber.Ctx) error {
			t, err := load(c)
			if err != nil {
				return err
			}
			return Render(c, views.TokenRevoke(t))
		})

		app.Post("/tokens/:id/revoke", func(c *fiber.Ctx) error {
			t, err := load(c)
			if err != nil {
				return err
			}
			if err := apitokens.Revoke(c.UserContext(), d.DB, t.ID, d.Now()); err != nil {
				return err
			}
			return seeOther(c, "/tokens")
		})
	})
}
