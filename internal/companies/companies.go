// Package companies holds the organisations being talked to.
package companies

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"github.com/google/uuid"

	"pipeline/internal/field"
	"pipeline/internal/orgctx"
)

type Company struct {
	ID      uuid.UUID `json:"id"`
	Name    string    `json:"name"`
	Website string    `json:"website,omitempty"`
	Phone   string    `json:"phone,omitempty"`
	// DoNotContact marks a business that must not be called or written to.
	DoNotContact bool `json:"do_not_contact"`
	// MarkedBy and MarkedAt say who marked it and when, where that is known and
	// the org has two or more people.
	MarkedBy string     `json:"marked_by,omitempty"`
	MarkedAt *time.Time `json:"marked_at,omitempty"`
	// Archived records are hidden from lists and pickers but keep their history.
	Archived bool `json:"archived,omitempty"`
}

type Input struct {
	Name, Website, Phone string
	DoNotContact         *bool // nil leaves it as it is, which on create is off
}

func (in Input) clean() (Input, error) {
	var err error
	if in.Name, err = field.Required("Name", in.Name, field.Short); err != nil {
		return in, err
	}
	if in.Website, err = field.Optional("Website", in.Website, field.Short); err != nil {
		return in, err
	}
	in.Phone, err = field.Optional("Phone", in.Phone, field.Short)
	return in, err
}

var columns = `id, name, website, COALESCE(phone, ''), archived_at IS NOT NULL, do_not_contact, ` +
	field.Person("companies.do_not_contact_by_user_id", "companies.org_id") + `,
	CASE WHEN ` + field.Shared("companies.org_id") + ` THEN do_not_contact_at END`

func scan(r field.Scanner, c *Company) error {
	return r.Scan(&c.ID, &c.Name, &c.Website, &c.Phone, &c.Archived, &c.DoNotContact, &c.MarkedBy, &c.MarkedAt)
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
	var id uuid.UUID
	err = db.QueryRowContext(ctx,
		`INSERT INTO companies (org_id, name, website, phone, do_not_contact, do_not_contact_by_user_id, do_not_contact_at)
		 VALUES ($1, $2, $3, $4, COALESCE($5::boolean, false), CASE WHEN $5::boolean THEN $6::uuid END,
		         CASE WHEN $5::boolean THEN now() END) RETURNING id`,
		org, in.Name, in.Website, in.Phone, in.DoNotContact, orgctx.User(ctx)).Scan(&id)
	return id, err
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
	return field.OneRow(db.ExecContext(ctx,
		`UPDATE companies SET name = $2, website = $3, phone = $6,
		        do_not_contact = COALESCE($5::boolean, do_not_contact),
		        do_not_contact_by_user_id = CASE WHEN $5::boolean AND NOT do_not_contact THEN $7::uuid
		            WHEN NOT $5::boolean THEN NULL ELSE do_not_contact_by_user_id END,
		        do_not_contact_at = CASE WHEN $5::boolean AND NOT do_not_contact THEN now()
		            WHEN NOT $5::boolean THEN NULL ELSE do_not_contact_at END,
		        updated_at = now()
		 WHERE id = $1 AND org_id = $4`,
		id, in.Name, in.Website, org, in.DoNotContact, in.Phone, orgctx.User(ctx)))
}

func Get(ctx context.Context, db *sql.DB, id uuid.UUID) (Company, error) {
	org, err := orgctx.From(ctx)
	if err != nil {
		return Company{}, err
	}
	return field.One(db.QueryRowContext(ctx,
		`SELECT `+columns+` FROM companies WHERE id = $1 AND org_id = $2`, id, org), scan)
}

// List returns active companies whose name contains q, or whose phone has its
// digits. A search also finds archived ones marked do not contact, so nobody
// adds them again unmarked. more means the list was cut.
func List(ctx context.Context, db *sql.DB, q string) (list []Company, more bool, err error) {
	return listBy(ctx, db, q, false)
}

// ListArchived is List for the archived ones.
func ListArchived(ctx context.Context, db *sql.DB, q string) (list []Company, more bool, err error) {
	return listBy(ctx, db, q, true)
}

func listBy(ctx context.Context, db *sql.DB, q string, archived bool) (list []Company, more bool, err error) {
	org, err := orgctx.From(ctx)
	if err != nil {
		return nil, false, err
	}
	list, err = field.Collect(ctx, db, scan, `SELECT `+columns+` FROM companies
		WHERE org_id = $4 AND (name ILIKE $1 OR `+field.PhoneLike("phone", "$5")+`)
		  AND ((archived_at IS NOT NULL) = $2 OR ($6 AND do_not_contact))
		ORDER BY lower(name), id LIMIT $3`,
		field.Like(q), archived, field.ListLimit+1, org, field.Digits(q), !archived && strings.TrimSpace(q) != "")
	list, more = field.Cap(list)
	return list, more, err
}

// Options is every active company, for pickers.
func Options(ctx context.Context, db *sql.DB) ([]field.Option, error) {
	org, err := orgctx.From(ctx)
	if err != nil {
		return nil, err
	}
	return field.Options(ctx, db,
		`SELECT id, name FROM companies WHERE org_id = $1 AND archived_at IS NULL ORDER BY lower(name), id`, org)
}

// Archive hides a company from lists and pickers, or brings it back.
func Archive(ctx context.Context, db *sql.DB, id uuid.UUID, archived bool) error {
	return field.SetArchived(ctx, db, "companies", id, archived)
}

// Delete removes a company that is not marked and has no contacts, leads, notes
// or reminders.
func Delete(ctx context.Context, db *sql.DB, id uuid.UUID) error {
	return field.RemoveUnmarked(ctx, db, "companies", id, "company")
}
