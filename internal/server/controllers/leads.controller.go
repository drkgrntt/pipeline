package controllers

import (
	"errors"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"pipeline/internal/apperr"
	"pipeline/internal/companies"
	"pipeline/internal/contacts"
	"pipeline/internal/leads"
	"pipeline/internal/links"
	"pipeline/internal/money"
	"pipeline/internal/views"
)

func leadForm(c *fiber.Ctx) views.LeadForm {
	return views.LeadForm{
		CompanyID: c.FormValue("company_id"), ContactID: c.FormValue("contact_id"),
		Title: c.FormValue("title"), Stage: c.FormValue("stage"), Value: c.FormValue("value"),
		Source: c.FormValue("source"),
	}
}

func leadInput(f views.LeadForm) (in leads.Input, err error) {
	in = leads.Input{Title: f.Title, Stage: f.Stage, Source: f.Source}
	if in.CompanyID, err = optionalID(f.CompanyID); err != nil {
		return in, err
	}
	if in.ContactID, err = optionalID(f.ContactID); err != nil {
		return in, err
	}
	if strings.TrimSpace(f.Value) != "" {
		cents, err := money.Parse(f.Value)
		if err != nil {
			return in, apperr.Invalid("Enter the value in dollars, such as 2500 or 2500.50.")
		}
		in.ValueCents = &cents
	}
	return in, nil
}

func init() {
	Register(func(app fiber.Router, d Deps) {
		edit := func(c *fiber.Ctx, heading, action, cancel string, f views.LeadForm, msg string) error {
			orgs, err := companies.Options(c.UserContext(), d.DB)
			if err != nil {
				return err
			}
			people, err := contacts.Options(c.UserContext(), d.DB)
			if err != nil {
				return err
			}
			orgs, err = keepSelected(orgs, f.CompanyID, func(id uuid.UUID) (string, error) {
				r, err := companies.Get(c.UserContext(), d.DB, id)
				return r.Name, err
			})
			if err != nil {
				return err
			}
			people, err = keepSelected(people, f.ContactID, func(id uuid.UUID) (string, error) {
				r, err := contacts.Get(c.UserContext(), d.DB, id)
				return r.Name, err
			})
			if err != nil {
				return err
			}
			return Render(c, views.LeadEdit(heading, action, cancel, f, orgs, people, msg))
		}

		app.Get("/leads", func(c *fiber.Ctx) error {
			q, stage := c.Query("q"), c.Query("stage")
			archived := c.Query("archived") == "1"
			stale, byIdle := c.Query("stale") == "1" && !archived, c.Query("sort") == leads.SortIdle
			sortBy := ""
			if byIdle {
				sortBy = leads.SortIdle
			}
			list, more, err := leads.List(c.UserContext(), d.DB,
				leads.Filter{Query: q, Stage: stage, Archived: archived, StaleOnly: stale, Sort: sortBy})
			if err != nil {
				return err
			}
			return Render(c, views.Leads(list, stage, q, more, archived, stale, byIdle))
		})

		// create renders the new-lead form. The record it was opened from stays in
		// the address, so Cancel returns there even after a rejected save.
		create := func(c *fiber.Ctx, f views.LeadForm, msg string) error {
			action, cancel := "/leads", "/leads"
			if id, ok := parent(c, "contact_id"); ok {
				action, cancel = "/leads?contact_id="+id.String(), links.Contact(id).Path()
			} else if id, ok := parent(c, "company_id"); ok {
				action, cancel = "/leads?company_id="+id.String(), links.Company(id).Path()
			}
			return edit(c, "New lead", action, cancel, f, msg)
		}

		app.Get("/leads/new", func(c *fiber.Ctx) error {
			f := views.LeadForm{CompanyID: c.Query("company_id"), ContactID: c.Query("contact_id"), Stage: leads.Stages[0]}
			// Show the company that saving would take from the contact.
			if id, ok := parent(c, "contact_id"); ok && f.CompanyID == "" {
				person, err := contacts.Get(c.UserContext(), d.DB, id)
				if err != nil && !errors.Is(err, apperr.ErrNotFound) {
					return err
				}
				if person.CompanyID.Valid {
					f.CompanyID = person.CompanyID.UUID.String()
				}
			}
			return create(c, f, "")
		})

		app.Post("/leads", func(c *fiber.Ctx) error {
			f := leadForm(c)
			in, err := leadInput(f)
			var path string
			if err == nil {
				id, createErr := leads.Create(c.UserContext(), d.DB, in)
				path, err = links.Lead(id).Path(), createErr
			}
			if err != nil {
				return fail(c, err, func(msg string) error { return create(c, f, msg) })
			}
			return seeOther(c, path)
		})

		load := func(c *fiber.Ctx) (leads.Lead, error) {
			id, err := ParamID(c, "id")
			if err != nil {
				return leads.Lead{}, err
			}
			return leads.Get(c.UserContext(), d.DB, id)
		}

		app.Get("/leads/:id", func(c *fiber.Ctx) error {
			lead, err := load(c)
			if err != nil {
				return err
			}
			r, err := related(c, d, links.Lead(lead.ID))
			if err != nil {
				return err
			}
			return Render(c, views.LeadShow(lead, r))
		})

		app.Get("/leads/:id/edit", func(c *fiber.Ctx) error {
			l, err := load(c)
			if err != nil {
				return err
			}
			f := views.LeadForm{Title: l.Title, Stage: l.Stage, Source: l.Source}
			if l.CompanyID.Valid {
				f.CompanyID = l.CompanyID.UUID.String()
			}
			if l.ContactID.Valid {
				f.ContactID = l.ContactID.UUID.String()
			}
			if l.ValueCents != nil {
				f.Value = money.Format(*l.ValueCents)
			}
			path := links.Lead(l.ID).Path()
			return edit(c, "Edit lead", path, path, f, "")
		})

		app.Post("/leads/:id", func(c *fiber.Ctx) error {
			id, err := ParamID(c, "id")
			if err != nil {
				return err
			}
			path, f := links.Lead(id).Path(), leadForm(c)
			in, err := leadInput(f)
			if err == nil {
				err = leads.Update(c.UserContext(), d.DB, id, in)
			}
			if err != nil {
				return fail(c, err, func(msg string) error { return edit(c, "Edit lead", path, path, f, msg) })
			}
			return seeOther(c, path)
		})

		app.Post("/leads/:id/stage", func(c *fiber.Ctx) error {
			id, err := ParamID(c, "id")
			if err != nil {
				return err
			}
			if err := leads.SetStage(c.UserContext(), d.DB, id, c.FormValue("stage")); err != nil {
				return err
			}
			return seeOther(c, links.Lead(id).Path())
		})
	})
}
