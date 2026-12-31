package controllers

import (
	"errors"
	"slices"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"pipeline/internal/activities"
	"pipeline/internal/apperr"
	"pipeline/internal/field"
	"pipeline/internal/links"
	"pipeline/internal/reminders"
	"pipeline/internal/server/middleware"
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

// parent reads the record a create form was opened from. Anything that is not
// an id counts as none.
func parent(c *fiber.Ctx, name string) (uuid.UUID, bool) {
	id, err := uuid.Parse(c.Query(name))
	return id, err == nil
}

// keepSelected adds the record a form already points at when the picker leaves
// it out because it is archived; otherwise saving would drop the link. name is
// scoped to the org, so another org's id stays unknown.
func keepSelected(options []field.Option, selected string, name func(uuid.UUID) (string, error)) ([]field.Option, error) {
	id, err := uuid.Parse(selected)
	if err != nil || slices.ContainsFunc(options, func(o field.Option) bool { return o.ID == id }) {
		return options, nil
	}
	n, err := name(id)
	if errors.Is(err, apperr.ErrNotFound) {
		return options, nil
	}
	return append(options, field.Option{ID: id, Name: n + " (archived)"}), err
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

// me is the signed-in person's id, to preselect in the assignee picker.
func me(c *fiber.Ctx) string { return middleware.UserID(c).String() }

// fail re-renders a form for the user's mistakes and passes other errors on.
func fail(c *fiber.Ctx, err error, render func(message string) error) error {
	msg, ok := apperr.Message(err)
	if !ok {
		return err
	}
	c.Status(fiber.StatusUnprocessableEntity)
	return render(msg)
}

// markChange is the do-not-contact box if the person changed it from what the
// form loaded with, else nil, so a stale form leaves someone else's change
// alone.
func markChange(ticked, was bool) *bool {
	if ticked == was {
		return nil
	}
	return &ticked
}

func seeOther(c *fiber.Ctx, path string) error { return c.Redirect(path, fiber.StatusSeeOther) }

// related loads what a record's page shows below its details.
func related(c *fiber.Ctx, d Deps, ref links.Ref) (r views.Related, err error) {
	r = views.Related{Ref: ref, Today: d.Today(c), Location: d.Zone(c), Me: me(c)}
	if r.People, err = reminders.People(c.UserContext(), d.DB); err != nil {
		return r, err
	}
	if r.Reminders, r.MoreReminders, err = reminders.List(c.UserContext(), d.DB, ref, false); err != nil {
		return r, err
	}
	r.Activities, r.MoreHistory, err = activities.Timeline(c.UserContext(), d.DB, ref)
	return r, err
}
