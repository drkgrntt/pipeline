package controllers

import (
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"pipeline/internal/activities"
	"pipeline/internal/apperr"
	"pipeline/internal/links"
	"pipeline/internal/reminders"
	"pipeline/internal/views"
)

// optionalID reads a picker's value, where empty means none.
func optionalID(s string) (uuid.NullUUID, error) {
	if s == "" {
		return uuid.NullUUID{}, nil
	}
	id, err := uuid.Parse(s)
	if err != nil {
		return uuid.NullUUID{}, apperr.Invalid("Pick an entry from the list.")
	}
	return links.ID(id), nil
}

// formRef reads which record a new note or reminder is attached to.
func formRef(c *fiber.Ctx) (ref links.Ref, err error) {
	for name, dst := range map[string]*uuid.NullUUID{
		"lead_id": &ref.LeadID, "contact_id": &ref.ContactID, "company_id": &ref.CompanyID,
	} {
		if *dst, err = optionalID(c.FormValue(name)); err != nil {
			return ref, err
		}
	}
	return ref, nil
}

// fail re-renders a form for the user's mistakes and passes other errors on.
func fail(c *fiber.Ctx, err error, render func(message string) error) error {
	msg, ok := apperr.Message(err)
	if !ok {
		return err
	}
	c.Status(fiber.StatusUnprocessableEntity)
	return render(msg)
}

func seeOther(c *fiber.Ctx, path string) error { return c.Redirect(path, fiber.StatusSeeOther) }

// related loads what a record's page shows below its details.
func related(c *fiber.Ctx, d Deps, ref links.Ref) (r views.Related, err error) {
	r = views.Related{Ref: ref, Today: d.Today(), Location: d.Location}
	if r.Reminders, r.MoreReminders, err = reminders.List(c.UserContext(), d.DB, ref, false); err != nil {
		return r, err
	}
	r.Activities, r.MoreHistory, err = activities.Timeline(c.UserContext(), d.DB, ref)
	return r, err
}
