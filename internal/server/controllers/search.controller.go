package controllers

import (
	"strings"

	"github.com/gofiber/fiber/v2"

	"pipeline/internal/activities"
	"pipeline/internal/companies"
	"pipeline/internal/contacts"
	"pipeline/internal/leads"
	"pipeline/internal/views"
)

func init() {
	Register(func(app fiber.Router, d Deps) {
		app.Get("/search", func(c *fiber.Ctx) error {
			q := strings.TrimSpace(c.Query("q"))
			var r views.Results
			if q != "" {
				var more [4]bool
				var err error
				if r.Companies, more[0], err = companies.List(c.UserContext(), d.DB, q); err != nil {
					return err
				}
				if r.Contacts, more[1], err = contacts.List(c.UserContext(), d.DB, contacts.Filter{Query: q}); err != nil {
					return err
				}
				if r.Leads, more[2], err = leads.List(c.UserContext(), d.DB, leads.Filter{Query: q}); err != nil {
					return err
				}
				if r.Notes, more[3], err = activities.SearchNotes(c.UserContext(), d.DB, q); err != nil {
					return err
				}
				r.More = more[0] || more[1] || more[2] || more[3]
			}
			return Render(c, views.Search(q, r))
		})
	})
}
