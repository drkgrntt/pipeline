// Package activities is the notes and history log. Stage changes are written by
// package leads.
package activities

import (
	"context"
	"database/sql"
	"time"

	"github.com/google/uuid"

	"pipeline/internal/apperr"
	"pipeline/internal/field"
	"pipeline/internal/links"
	"pipeline/internal/orgctx"
)

// Note is the kind a person writes; the other is "stage_change".
const Note = "note"

type Activity struct {
	ID        uuid.UUID
	Ref       links.Ref
	Subject   string // name of the record it is attached to
	Kind      string
	Body      string
	CreatedAt time.Time
	Author    string // empty when unknown, or the org has one person
}

var selectAll = `
	SELECT t.id, t.lead_id, t.contact_id, t.company_id, COALESCE(l.title, c.name, co.name, ''),
	       t.kind, t.body, t.created_at, ` + field.Person("t.created_by_user_id", "t.org_id") + `
	FROM activities t
	LEFT JOIN leads l ON l.id = t.lead_id AND l.org_id = t.org_id
	LEFT JOIN contacts c ON c.id = t.contact_id AND c.org_id = t.org_id
	LEFT JOIN companies co ON co.id = t.company_id AND co.org_id = t.org_id
	WHERE t.org_id = $1`

func scan(r field.Scanner, a *Activity) error {
	return r.Scan(&a.ID, &a.Ref.LeadID, &a.Ref.ContactID, &a.Ref.CompanyID, &a.Subject, &a.Kind, &a.Body, &a.CreatedAt, &a.Author)
}

// AddNote logs a hand-written note against a record.
func AddNote(ctx context.Context, db *sql.DB, ref links.Ref, body string) (uuid.UUID, error) {
	body, err := field.Required("Note", body, field.Long)
	if err != nil {
		return uuid.Nil, err
	}
	if ref == (links.Ref{}) {
		return uuid.Nil, apperr.Invalid("A note needs a lead, contact or company.")
	}
	org, err := orgctx.From(ctx)
	if err != nil {
		return uuid.Nil, err
	}
	var id uuid.UUID
	err = db.QueryRowContext(ctx, `
		INSERT INTO activities (org_id, lead_id, contact_id, company_id, kind, body, created_by_user_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING id`,
		org, ref.LeadID, ref.ContactID, ref.CompanyID, Note, body, orgctx.User(ctx)).Scan(&id)
	return id, field.SaveError(err)
}

// UpdateNote rewrites a note. Automatic entries are history and can't change.
func UpdateNote(ctx context.Context, db *sql.DB, id uuid.UUID, body string) error {
	body, err := field.Required("Note", body, field.Long)
	if err != nil {
		return err
	}
	org, err := orgctx.From(ctx)
	if err != nil {
		return err
	}
	return field.OneRow(db.ExecContext(ctx,
		`UPDATE activities SET body = $2, updated_at = now() WHERE id = $1 AND kind = $3 AND org_id = $4`,
		id, body, Note, org))
}

// GetNote finds a hand-written note.
func GetNote(ctx context.Context, db *sql.DB, id uuid.UUID) (Activity, error) {
	org, err := orgctx.From(ctx)
	if err != nil {
		return Activity{}, err
	}
	return field.One(db.QueryRowContext(ctx, selectAll+` AND t.id = $2 AND t.kind = $3`, org, id, Note), scan)
}

// Timeline is the newest entries for a record and everything under it. more
// means older ones were left out.
func Timeline(ctx context.Context, db *sql.DB, ref links.Ref) (list []Activity, more bool, err error) {
	org, err := orgctx.From(ctx)
	if err != nil {
		return nil, false, err
	}
	where, args := ref.Where(org)
	list, err = field.Collect(ctx, db, scan,
		selectAll+` AND `+where+` ORDER BY t.created_at DESC, t.id LIMIT 501`, args...)
	list, more = field.Cap(list)
	return list, more, err
}

// SearchNotes finds notes containing q, newest first.
func SearchNotes(ctx context.Context, db *sql.DB, q string) (list []Activity, more bool, err error) {
	org, err := orgctx.From(ctx)
	if err != nil {
		return nil, false, err
	}
	list, err = field.Collect(ctx, db, scan,
		selectAll+` AND t.kind = $2 AND t.body ILIKE $3 ORDER BY t.created_at DESC, t.id LIMIT $4`,
		org, Note, field.Like(q), field.ListLimit+1)
	list, more = field.Cap(list)
	return list, more, err
}
