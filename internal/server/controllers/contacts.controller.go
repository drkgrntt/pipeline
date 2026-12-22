package controllers

import (
	"github.com/gofiber/fiber/v2"

	"pipeline/internal/companies"
	"pipeline/internal/contacts"
	"pipeline/internal/leads"
	"pipeline/internal/links"
	"pipeline/internal/views"
)

func contactForm(c *fiber.Ctx) views.ContactForm {
	return views.ContactForm{
		CompanyID: c.FormValue("company_id"), Name: c.FormValue("name"),
		Email: c.FormValue("email"), Phone: c.FormValue("phone"),
	}
}

func contactInput(f views.ContactForm) (contacts.Input, error) {
	company, err := optionalID(f.CompanyID)
	return contacts.Input{CompanyID: company, Name: f.Name, Email: f.Email, Phone: f.Phone}, err
}

func init() {
	Register(func(app fiber.Router, d Deps) {
		edit := func(c *fiber.Ctx, heading, action, cancel string, f views.ContactForm, msg string) error {
			options, err := companies.Options(c.UserContext(), d.DB)
			if err != nil {
				return err
			}
			return Render(c, views.ContactEdit(heading, action, cancel, f, options, msg))
		}

		app.Get("/contacts", func(c *fiber.Ctx) error {
			q := c.Query("q")
			archived := c.Query("archived") == "1"
			list, more, err := contacts.List(c.UserContext(), d.DB, contacts.Filter{Query: q, Archived: archived})
			if err != nil {
				return err
			}
			return Render(c, views.Contacts(list, q, more, archived))
		})

		app.Get("/contacts/new", func(c *fiber.Ctx) error {
			return edit(c, "New contact", "/contacts", "/contacts",
				views.ContactForm{CompanyID: c.Query("company_id")}, "")
		})

		app.Post("/contacts", func(c *fiber.Ctx) error {
			f := contactForm(c)
			in, err := contactInput(f)
			var path string
			if err == nil {
				id, createErr := contacts.Create(c.UserContext(), d.DB, in)
				path, err = links.Contact(id).Path(), createErr
			}
			if err != nil {
				return fail(c, err, func(msg string) error {
					return edit(c, "New contact", "/contacts", "/contacts", f, msg)
				})
			}
			return seeOther(c, path)
		})

		load := func(c *fiber.Ctx) (contacts.Contact, error) {
			id, err := ParamID(c, "id")
			if err != nil {
				return contacts.Contact{}, err
			}
			return contacts.Get(c.UserContext(), d.DB, id)
		}

		app.Get("/contacts/:id", func(c *fiber.Ctx) error {
			person, err := load(c)
			if err != nil {
				return err
			}
			work, _, err := leads.List(c.UserContext(), d.DB, leads.Filter{ContactID: links.ID(person.ID)})
			if err != nil {
				return err
			}
			r, err := related(c, d, links.Contact(person.ID))
			if err != nil {
				return err
			}
			return Render(c, views.ContactShow(person, work, r))
		})

		app.Get("/contacts/:id/edit", func(c *fiber.Ctx) error {
			p, err := load(c)
			if err != nil {
				return err
			}
			f := views.ContactForm{Name: p.Name, Email: p.Email, Phone: p.Phone}
			if p.CompanyID.Valid {
				f.CompanyID = p.CompanyID.UUID.String()
			}
			path := links.Contact(p.ID).Path()
			return edit(c, "Edit contact", path, path, f, "")
		})

		app.Post("/contacts/:id", func(c *fiber.Ctx) error {
			id, err := ParamID(c, "id")
			if err != nil {
				return err
			}
			path, f := links.Contact(id).Path(), contactForm(c)
			in, err := contactInput(f)
			if err == nil {
				err = contacts.Update(c.UserContext(), d.DB, id, in)
			}
			if err != nil {
				return fail(c, err, func(msg string) error { return edit(c, "Edit contact", path, path, f, msg) })
			}
			return seeOther(c, path)
		})
	})
}
