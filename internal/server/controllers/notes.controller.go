package controllers

import (
	"github.com/gofiber/fiber/v2"

	"pipeline/internal/activities"
	"pipeline/internal/views"
)

func init() {
	Register(func(app fiber.Router, d Deps) {
		app.Post("/notes", func(c *fiber.Ctx) error {
			ref, err := formRef(c)
			if err != nil {
				return err
			}
			if _, err := activities.AddNote(c.UserContext(), d.DB, ref, c.FormValue("body")); err != nil {
				return err
			}
			return seeOther(c, ref.Path())
		})

		load := func(c *fiber.Ctx) (activities.Activity, error) {
			id, err := ParamID(c, "id")
			if err != nil {
				return activities.Activity{}, err
			}
			return activities.GetNote(c.UserContext(), d.DB, id)
		}

		app.Get("/notes/:id/edit", func(c *fiber.Ctx) error {
			n, err := load(c)
			if err != nil {
				return err
			}
			return Render(c, views.NoteEdit("/notes/"+n.ID.String(), n.Ref.Path(), n.Body, ""))
		})

		app.Post("/notes/:id", func(c *fiber.Ctx) error {
			n, err := load(c)
			if err != nil {
				return err
			}
			body := c.FormValue("body")
			if err := activities.UpdateNote(c.UserContext(), d.DB, n.ID, body); err != nil {
				return fail(c, err, func(msg string) error {
					return Render(c, views.NoteEdit("/notes/"+n.ID.String(), n.Ref.Path(), body, msg))
				})
			}
			return seeOther(c, n.Ref.Path())
		})
	})
}
