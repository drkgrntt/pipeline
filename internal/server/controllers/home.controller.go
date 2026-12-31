package controllers

import (
	"slices"

	"github.com/gofiber/fiber/v2"

	"pipeline/internal/leads"
	"pipeline/internal/links"
	"pipeline/internal/reminders"
	"pipeline/internal/views"
)

func init() {
	Register(func(app fiber.Router, d Deps) {
		app.Get("/", func(c *fiber.Ctx) error {
			today := d.Today(c)
			due, _, err := reminders.List(c.UserContext(), d.DB, links.Ref{}, false)
			if err != nil {
				return err
			}
			// The list is soonest first, so everything after next week can go.
			week := today.AddDays(7)
			if i := slices.IndexFunc(due, func(r reminders.Reminder) bool { return r.DueOn.After(week) }); i >= 0 {
				due = due[:i]
			}
			totals, err := leads.Totals(c.UserContext(), d.DB)
			if err != nil {
				return err
			}
			return Render(c, views.Home(due, today, totals))
		})
	})
}
