// Package reminders is the follow-up list.
package reminders

import (
	"context"
	"database/sql"
	"time"

	"github.com/google/uuid"

	"pipeline/internal/apperr"
	"pipeline/internal/dates"
	"pipeline/internal/field"
	"pipeline/internal/links"
	"pipeline/internal/orgctx"
)

type Reminder struct {
	ID      uuid.UUID
	Ref     links.Ref
	Subject string // name of the record it is attached to
	DueOn   dates.Date
	Note    string
	DoneAt  *time.Time
	// DoNotContact is true when who the reminder is about is marked: the record
	// it is on, or the company or contact behind it.
	DoNotContact bool
	// Author made it and Assignee is to do it. Both are empty when unknown,
	// gone from the org, or the org has one person.
	Author, Assignee string
	AssigneeID       uuid.NullUUID // set while the assignee is a member
}

type Input struct {
	Ref   links.Ref // ignored by Update: a reminder stays where it was made
	DueOn dates.Date
	Note  string
	// Assignee is who is to do it. nil means the person creating it on create,
	// and no change on update; an invalid id means nobody.
	Assignee *uuid.NullUUID
}

func (in Input) clean() (Input, error) {
	if in.DueOn.IsZero() {
		return in, apperr.Invalid("Pick a due date.")
	}
	var err error
	in.Note, err = field.Required("Note", in.Note, field.Long)
	return in, err
}

var selectAll = `
	SELECT t.id, t.lead_id, t.contact_id, t.company_id, COALESCE(l.title, c.name, co.name, ''),
	       t.due_on, t.note, t.done_at,
	       EXISTS (SELECT 1 FROM companies dc
	               WHERE dc.id IN (t.company_id, l.company_id) AND dc.org_id = t.org_id AND dc.do_not_contact)
	       OR EXISTS (SELECT 1 FROM contacts dp
	                  LEFT JOIN companies de ON de.id = dp.company_id AND de.org_id = dp.org_id
	                  WHERE dp.id IN (t.contact_id, l.contact_id) AND dp.org_id = t.org_id
	                    AND (dp.do_not_contact OR de.do_not_contact)),
	       ` + field.Person("t.created_by_user_id", "t.org_id") + `,
	       ` + field.Person("t.assignee_user_id", "t.org_id") + `,
	       ` + field.Member("t.assignee_user_id", "t.org_id") + `
	FROM reminders t
	LEFT JOIN leads l ON l.id = t.lead_id AND l.org_id = t.org_id
	LEFT JOIN contacts c ON c.id = t.contact_id AND c.org_id = t.org_id
	LEFT JOIN companies co ON co.id = t.company_id AND co.org_id = t.org_id
	WHERE t.org_id = $1`

func scan(r field.Scanner, v *Reminder) error {
	return r.Scan(&v.ID, &v.Ref.LeadID, &v.Ref.ContactID, &v.Ref.CompanyID, &v.Subject, &v.DueOn, &v.Note, &v.DoneAt, &v.DoNotContact,
		&v.Author, &v.Assignee, &v.AssigneeID)
}

func Create(ctx context.Context, db *sql.DB, in Input) (uuid.UUID, error) {
	in, err := in.clean()
	if err != nil {
		return uuid.Nil, err
	}
	org, err := orgctx.From(ctx)
	if err != nil {
		return uuid.Nil, err
	}
	author := orgctx.User(ctx)
	assignee := author
	if in.Assignee != nil {
		assignee = *in.Assignee
		if err := checkAssignee(ctx, db, org, assignee); err != nil {
			return uuid.Nil, err
		}
	}
	var id uuid.UUID
	err = db.QueryRowContext(ctx, `
		INSERT INTO reminders (org_id, lead_id, contact_id, company_id, due_on, note, created_by_user_id, assignee_user_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8) RETURNING id`,
		org, in.Ref.LeadID, in.Ref.ContactID, in.Ref.CompanyID, in.DueOn, in.Note, author, assignee).Scan(&id)
	return id, field.SaveError(err)
}

func Update(ctx context.Context, db *sql.DB, id uuid.UUID, in Input) error {
	in, err := in.clean()
	if err != nil {
		return err
	}
	org, err := orgctx.From(ctx)
	if err != nil {
		return err
	}
	var assignee uuid.NullUUID
	if in.Assignee != nil {
		assignee = *in.Assignee
		if err := checkAssignee(ctx, db, org, assignee); err != nil {
			return err
		}
	}
	return field.OneRow(db.ExecContext(ctx,
		`UPDATE reminders SET due_on = $2, note = $3,
		        assignee_user_id = CASE WHEN $5 THEN $6::uuid ELSE assignee_user_id END, updated_at = now()
		 WHERE id = $1 AND org_id = $4`,
		id, in.DueOn, in.Note, org, in.Assignee != nil, assignee))
}

// SetDone ticks a reminder off, or reopens it.
func SetDone(ctx context.Context, db *sql.DB, id uuid.UUID, done bool, now time.Time) error {
	org, err := orgctx.From(ctx)
	if err != nil {
		return err
	}
	var at *time.Time
	if done {
		at = &now
	}
	return field.OneRow(db.ExecContext(ctx,
		`UPDATE reminders SET done_at = $2, updated_at = now() WHERE id = $1 AND org_id = $3`, id, at, org))
}

func Get(ctx context.Context, db *sql.DB, id uuid.UUID) (Reminder, error) {
	org, err := orgctx.From(ctx)
	if err != nil {
		return Reminder{}, err
	}
	return field.One(db.QueryRowContext(ctx, selectAll+` AND t.id = $2`, org, id), scan)
}

// List returns reminders for a record and everything under it; the zero Ref
// means all. Open ones come soonest first, done ones latest first. more means
// the list was cut.
func List(ctx context.Context, db *sql.DB, ref links.Ref, done bool) (list []Reminder, more bool, err error) {
	org, err := orgctx.From(ctx)
	if err != nil {
		return nil, false, err
	}
	where, args := ref.Where(org)
	state, order := `t.done_at IS NULL`, `t.due_on, t.created_at, t.id`
	if done {
		state, order = `t.done_at IS NOT NULL`, `t.done_at DESC, t.id`
	}
	list, err = field.Collect(ctx, db, scan,
		selectAll+` AND `+where+` AND `+state+` ORDER BY `+order+` LIMIT 501`, args...)
	list, more = field.Cap(list)
	return list, more, err
}
