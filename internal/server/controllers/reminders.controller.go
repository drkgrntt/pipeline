package controllers

import (
	"github.com/gofiber/fiber/v2"

	"pipeline/internal/apperr"
	"pipeline/internal/dates"
	"pipeline/internal/links"
	"pipeline/internal/reminders"
	"pipeline/internal/views"
)

func reminderInput(c *fiber.Ctx) (in reminders.Input, err error) {
	in.Note = c.FormValue("note")
	// A form without the picker leaves the assignee alone.
	if c.Request().PostArgs().Has("assignee_id") {
		who, err := optionalID(c.FormValue("assignee_id"))
		if err != nil {
			return in, err
		}
		in.Assignee = &who
	}
	if s := c.FormValue("due_on"); s != "" {
		if in.DueOn, err = dates.Parse(s); err != nil {
			return in, apperr.Invalid("Enter the date as YYYY-MM-DD.")
		}
	}
	return in, nil
}

// back is where to go after changing a reminder. The form only names a page;
// the address is built here, so it can't point off site.
func back(from string, r reminders.Reminder) string {
	switch {
	case from == "home":
		return "/"
	case from == "record" && r.Ref.Path() != "":
		return r.Ref.Path()
	}
	return "/reminders"
}

func init() {
	Register(func(app fiber.Router, d Deps) {
		app.Get("/reminders", func(c *fiber.Ctx) error {
			done := c.Query("done") == "1"
			list, more, err := reminders.List(c.UserContext(), d.DB, links.Ref{}, done)
			if err != nil {
				return err
			}
			people, err := reminders.People(c.UserContext(), d.DB)
			if err != nil {
				return err
			}
			return Render(c, views.Reminders(list, d.Today(c), done, more, people, me(c)))
		})

		app.Post("/reminders", func(c *fiber.Ctx) error {
			in, err := reminderInput(c)
			if err != nil {
				return err
			}
			if in.Ref, err = formRef(c); err != nil {
				return err
			}
			if _, err := reminders.Create(c.UserContext(), d.DB, in); err != nil {
				return err
			}
			if path := in.Ref.Path(); path != "" {
				return seeOther(c, path)
			}
			return seeOther(c, "/reminders")
		})

		load := func(c *fiber.Ctx) (reminders.Reminder, error) {
			id, err := ParamID(c, "id")
			if err != nil {
				return reminders.Reminder{}, err
			}
			return reminders.Get(c.UserContext(), d.DB, id)
		}

		// edit renders the edit form. ?from= names the list it was opened from, and
		// is carried into the save so both Cancel and Save return there.
		edit := func(c *fiber.Ctx, r reminders.Reminder, due, note, assignee, msg string) error {
			people, err := reminders.People(c.UserContext(), d.DB)
			if err != nil {
				return err
			}
			action, from := "/reminders/"+r.ID.String(), c.Query("from")
			if from == "home" || from == "reminders" {
				action += "?from=" + from
			} else {
				from = "record"
			}
			return Render(c, views.ReminderEdit(action, back(from, r), due, note, people, assignee, msg))
		}

		app.Get("/reminders/:id/edit", func(c *fiber.Ctx) error {
			r, err := load(c)
			if err != nil {
				return err
			}
			var assignee string
			if r.AssigneeID.Valid {
				assignee = r.AssigneeID.UUID.String()
			}
			return edit(c, r, r.DueOn.String(), r.Note, assignee, "")
		})

		app.Post("/reminders/:id", func(c *fiber.Ctx) error {
			r, err := load(c)
			if err != nil {
				return err
			}
			in, err := reminderInput(c)
			if err == nil {
				err = reminders.Update(c.UserContext(), d.DB, r.ID, in)
			}
			if err != nil {
				return fail(c, err, func(msg string) error {
					return edit(c, r, c.FormValue("due_on"), c.FormValue("note"), c.FormValue("assignee_id"), msg)
				})
			}
			return seeOther(c, back(c.Query("from", "record"), r))
		})

		for action, done := range map[string]bool{"done": true, "reopen": false} {
			app.Post("/reminders/:id/"+action, func(c *fiber.Ctx) error {
				r, err := load(c)
				if err != nil {
					return err
				}
				if err := reminders.SetDone(c.UserContext(), d.DB, r.ID, done, d.Now()); err != nil {
					return err
				}
				return seeOther(c, back(c.FormValue("from"), r))
			})
		}
	})
}
