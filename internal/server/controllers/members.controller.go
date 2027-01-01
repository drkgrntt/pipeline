package controllers

import (
	"errors"

	"github.com/gofiber/fiber/v2"

	"pipeline/internal/apperr"
	"pipeline/internal/auth"
	"pipeline/internal/server/middleware"
	"pipeline/internal/views"
)

func init() {
	Register(func(app fiber.Router, d Deps) {
		// Members decide who can reach the org's data, so only an owner manages
		// them. The gate reads the role from the database on every request.
		app.Use("/members", middleware.RequireOwner(d))

		page := func(c *fiber.Ctx, message string) (err error) {
			data := views.MembersData{Org: middleware.OrgID(c), Self: middleware.UserID(c), Error: message, Location: d.Zone(c)}
			data.Invites = d.Mail != nil && data.Org != auth.DemoOrgID
			if data.Members, err = d.Auth.Members(c.UserContext(), data.Org); err != nil {
				return err
			}
			return Render(c, views.Members(data))
		}

		// load finds a member of the signed-in org. Anyone else, in this org or
		// not, is a 404, so another org's ids look like they do not exist.
		load := func(c *fiber.Ctx) (auth.Member, error) {
			id, err := ParamID(c, "id")
			if err != nil {
				return auth.Member{}, err
			}
			members, err := d.Auth.Members(c.UserContext(), middleware.OrgID(c))
			if err != nil {
				return auth.Member{}, err
			}
			for _, m := range members {
				if m.UserID == id {
					return m, nil
				}
			}
			return auth.Member{}, apperr.ErrNotFound
		}

		// A person changes themselves with the createuser command instead, so a
		// slip here cannot lock them out of their own org.
		notSelf := func(c *fiber.Ctx, m auth.Member) error {
			if m.UserID == middleware.UserID(c) {
				return apperr.Invalid("You can't change or remove yourself here. To change your own role, use createuser -join -role.")
			}
			return nil
		}

		app.Get("/members", func(c *fiber.Ctx) error { return page(c, "") })

		app.Get("/members/:id/remove", func(c *fiber.Ctx) error {
			m, err := load(c)
			if err != nil {
				return err
			}
			return Render(c, views.MemberRemove(m))
		})

		app.Post("/members/:id/role", func(c *fiber.Ctx) error {
			m, err := load(c)
			if err != nil {
				return err
			}
			if err := notSelf(c, m); err != nil {
				return fail(c, err, func(msg string) error { return page(c, msg) })
			}
			err = d.Auth.SetMemberRole(c.UserContext(), middleware.OrgID(c), m.UserID, c.FormValue("role"))
			if errors.Is(err, auth.ErrNotMember) {
				return apperr.ErrNotFound
			}
			if err != nil {
				return fail(c, err, func(msg string) error { return page(c, msg) })
			}
			return seeOther(c, "/members")
		})

		app.Post("/members/:id/remove", func(c *fiber.Ctx) error {
			m, err := load(c)
			if err != nil {
				return err
			}
			if err := notSelf(c, m); err != nil {
				return fail(c, err, func(msg string) error { return page(c, msg) })
			}
			_, err = d.Auth.RemoveMember(c.UserContext(), middleware.OrgID(c), m.UserID)
			if errors.Is(err, auth.ErrNotMember) {
				return apperr.ErrNotFound
			}
			if err != nil {
				return fail(c, err, func(msg string) error { return page(c, msg) })
			}
			return seeOther(c, "/members")
		})
	})
}
