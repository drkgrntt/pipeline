package controllers

import (
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"pipeline/internal/companies"
	"pipeline/internal/contacts"
	"pipeline/internal/leads"
	"pipeline/internal/links"
	"pipeline/internal/views"
)

func companyForm(c *fiber.Ctx) views.CompanyForm {
	return views.CompanyForm{
		Name: c.FormValue("name"), Website: c.FormValue("website"), Phone: c.FormValue("phone"),
		DoNotContact: c.FormValue("do_not_contact") != "",
		WasMarked:    c.FormValue("do_not_contact_was") == "1",
	}
}

// companyInput passes the mark on only if the box was changed. The web is where
// a mark is cleared.
func companyInput(f views.CompanyForm) companies.Input {
	return companies.Input{Name: f.Name, Website: f.Website, Phone: f.Phone, DoNotContact: markChange(f.DoNotContact, f.WasMarked)}
}

func init() {
	Register(func(app fiber.Router, d Deps) {
		app.Get("/companies", func(c *fiber.Ctx) error {
			q := c.Query("q")
			archived := c.Query("archived") == "1"
			list := companies.List
			if archived {
				list = companies.ListArchived
			}
			found, more, err := list(c.UserContext(), d.DB, q)
			if err != nil {
				return err
			}
			return Render(c, views.Companies(found, q, more, archived))
		})

		// Before /companies/:id, which would otherwise take "new" as an id.
		app.Get("/companies/new", func(c *fiber.Ctx) error {
			return Render(c, views.CompanyEdit("New company", "/companies", "/companies", views.CompanyForm{}, ""))
		})

		app.Post("/companies", func(c *fiber.Ctx) error {
			f := companyForm(c)
			id, err := companies.Create(c.UserContext(), d.DB, companyInput(f))
			if err != nil {
				return fail(c, err, func(msg string) error {
					return Render(c, views.CompanyEdit("New company", "/companies", "/companies", f, msg))
				})
			}
			return seeOther(c, links.Company(id).Path())
		})

		load := func(c *fiber.Ctx) (companies.Company, error) {
			id, err := ParamID(c, "id")
			if err != nil {
				return companies.Company{}, err
			}
			return companies.Get(c.UserContext(), d.DB, id)
		}

		app.Get("/companies/:id", func(c *fiber.Ctx) error {
			company, err := load(c)
			if err != nil {
				return err
			}
			id := uuid.NullUUID{UUID: company.ID, Valid: true}
			people, _, err := contacts.List(c.UserContext(), d.DB, contacts.Filter{CompanyID: id})
			if err != nil {
				return err
			}
			work, _, err := leads.List(c.UserContext(), d.DB, leads.Filter{CompanyID: id})
			if err != nil {
				return err
			}
			r, err := related(c, d, links.Company(company.ID))
			if err != nil {
				return err
			}
			return Render(c, views.CompanyShow(company, people, work, r))
		})

		app.Get("/companies/:id/edit", func(c *fiber.Ctx) error {
			company, err := load(c)
			if err != nil {
				return err
			}
			path := links.Company(company.ID).Path()
			return Render(c, views.CompanyEdit("Edit company", path, path,
				views.CompanyForm{Name: company.Name, Website: company.Website, Phone: company.Phone,
					DoNotContact: company.DoNotContact, WasMarked: company.DoNotContact}, ""))
		})

		app.Post("/companies/:id", func(c *fiber.Ctx) error {
			id, err := ParamID(c, "id")
			if err != nil {
				return err
			}
			path, f := links.Company(id).Path(), companyForm(c)
			if err := companies.Update(c.UserContext(), d.DB, id, companyInput(f)); err != nil {
				return fail(c, err, func(msg string) error {
					return Render(c, views.CompanyEdit("Edit company", path, path, f, msg))
				})
			}
			return seeOther(c, path)
		})
	})
}
