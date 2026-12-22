package controllers

import (
	"context"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"pipeline/internal/companies"
	"pipeline/internal/contacts"
	"pipeline/internal/leads"
	"pipeline/internal/views"
)

// recordKind is what archive and delete need to know about one kind of record.
type recordKind struct {
	plural  string
	name    func(ctx context.Context, d Deps, id uuid.UUID) (string, error)
	archive func(ctx context.Context, d Deps, id uuid.UUID, archived bool) error
	remove  func(ctx context.Context, d Deps, id uuid.UUID) error
}

var recordKinds = []recordKind{
	{
		plural: "companies",
		name: func(ctx context.Context, d Deps, id uuid.UUID) (string, error) {
			r, err := companies.Get(ctx, d.DB, id)
			return r.Name, err
		},
		archive: func(ctx context.Context, d Deps, id uuid.UUID, a bool) error {
			return companies.Archive(ctx, d.DB, id, a)
		},
		remove: func(ctx context.Context, d Deps, id uuid.UUID) error { return companies.Delete(ctx, d.DB, id) },
	},
	{
		plural: "contacts",
		name: func(ctx context.Context, d Deps, id uuid.UUID) (string, error) {
			r, err := contacts.Get(ctx, d.DB, id)
			return r.Name, err
		},
		archive: func(ctx context.Context, d Deps, id uuid.UUID, a bool) error {
			return contacts.Archive(ctx, d.DB, id, a)
		},
		remove: func(ctx context.Context, d Deps, id uuid.UUID) error { return contacts.Delete(ctx, d.DB, id) },
	},
	{
		plural: "leads",
		name: func(ctx context.Context, d Deps, id uuid.UUID) (string, error) {
			r, err := leads.Get(ctx, d.DB, id)
			return r.Title, err
		},
		archive: func(ctx context.Context, d Deps, id uuid.UUID, a bool) error { return leads.Archive(ctx, d.DB, id, a) },
		remove:  func(ctx context.Context, d Deps, id uuid.UUID) error { return leads.Delete(ctx, d.DB, id) },
	},
}

// Archiving and deleting change data, so they are POST only. Deleting asks
// first: the confirm page is a GET that changes nothing.
func init() {
	Register(func(app fiber.Router, d Deps) {
		for _, k := range recordKinds {
			base := "/" + k.plural + "/:id"
			page := func(c *fiber.Ctx, id uuid.UUID, name, msg string) error {
				return Render(c, views.ConfirmDelete(k.plural, "Delete "+name, name, id, msg))
			}

			setArchived := func(archived bool) fiber.Handler {
				return func(c *fiber.Ctx) error {
					id, err := ParamID(c, "id")
					if err != nil {
						return err
					}
					if err := k.archive(c.UserContext(), d, id, archived); err != nil {
						return err
					}
					return seeOther(c, "/"+k.plural+"/"+id.String())
				}
			}
			app.Post(base+"/archive", setArchived(true))
			app.Post(base+"/unarchive", setArchived(false))

			app.Get(base+"/delete", func(c *fiber.Ctx) error {
				id, err := ParamID(c, "id")
				if err != nil {
					return err
				}
				name, err := k.name(c.UserContext(), d, id)
				if err != nil {
					return err
				}
				return page(c, id, name, "")
			})

			app.Post(base+"/delete", func(c *fiber.Ctx) error {
				id, err := ParamID(c, "id")
				if err != nil {
					return err
				}
				name, err := k.name(c.UserContext(), d, id)
				if err != nil {
					return err
				}
				if err := k.remove(c.UserContext(), d, id); err != nil {
					return fail(c, err, func(msg string) error { return page(c, id, name, msg) })
				}
				return seeOther(c, "/"+k.plural)
			})
		}
	})
}
