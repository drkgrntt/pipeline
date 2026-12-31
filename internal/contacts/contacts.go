// Package contacts holds people. A contact need not belong to a company.
package contacts

import (
	"context"
	"database/sql"
	"net/mail"

	"github.com/google/uuid"

	"pipeline/internal/apperr"
	"pipeline/internal/field"
	"pipeline/internal/orgctx"
)

type Contact struct {
	ID        uuid.UUID     `json:"id"`
	CompanyID uuid.NullUUID `json:"company_id"`
	Company   string        `json:"company,omitempty"`
	Name      string        `json:"name"`
	Email     string        `json:"email,omitempty"`
	Phone     string        `json:"phone,omitempty"`
	Archived  bool          `json:"archived,omitempty"`
	// DoNotContact is this person's own mark. Their company's is separate.
	DoNotContact        bool `json:"do_not_contact"`
	CompanyDoNotContact bool `json:"company_do_not_contact,omitempty"`
}

// Flagged reports whether this person must not be contacted, for either reason.
func (c Contact) Flagged() bool { return c.DoNotContact || c.CompanyDoNotContact }

type Input struct {
	CompanyID          uuid.NullUUID
	Name, Email, Phone string
	DoNotContact       *bool // nil leaves it as it is, which on create is off
}

func (in Input) clean() (Input, error) {
	var err error
	if in.Name, err = field.Required("Name", in.Name, field.Short); err != nil {
		return in, err
	}
	if in.Email, err = field.Optional("Email", in.Email, field.Short); err != nil {
		return in, err
	}
	if in.Email != "" {
		if a, err := mail.ParseAddress(in.Email); err != nil || a.Address != in.Email {
			return in, apperr.Invalid("Enter a valid email address.")
		}
	}
	in.Phone, err = field.Optional("Phone", in.Phone, field.Short)
	return in, err
}

const selectAll = `
	SELECT c.id, c.company_id, COALESCE(co.name, ''), c.name, c.email, c.phone, c.archived_at IS NOT NULL,
	       c.do_not_contact, COALESCE(co.do_not_contact, false)
	FROM contacts c LEFT JOIN companies co ON co.id = c.company_id AND co.org_id = c.org_id
	WHERE c.org_id = $1`

func scan(r field.Scanner, c *Contact) error {
	return r.Scan(&c.ID, &c.CompanyID, &c.Company, &c.Name, &c.Email, &c.Phone, &c.Archived, &c.DoNotContact, &c.CompanyDoNotContact)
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
		`INSERT INTO contacts (org_id, company_id, name, email, phone, do_not_contact)
		 VALUES ($1, $2, $3, $4, $5, COALESCE($6::boolean, false)) RETURNING id`,
		org, in.CompanyID, in.Name, in.Email, in.Phone, in.DoNotContact).Scan(&id)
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
	return field.OneRow(db.ExecContext(ctx, `
		UPDATE contacts SET company_id = $2, name = $3, email = $4, phone = $5,
		       do_not_contact = COALESCE($7::boolean, do_not_contact), updated_at = now()
		WHERE id = $1 AND org_id = $6`, id, in.CompanyID, in.Name, in.Email, in.Phone, org, in.DoNotContact))
}

func Get(ctx context.Context, db *sql.DB, id uuid.UUID) (Contact, error) {
	org, err := orgctx.From(ctx)
	if err != nil {
		return Contact{}, err
	}
	return field.One(db.QueryRowContext(ctx, selectAll+` AND c.id = $2`, org, id), scan)
}

type Filter struct {
	Query     string // part of the name or email
	CompanyID uuid.NullUUID
	Archived  bool // list the archived ones instead of the active ones
}

// List returns matching contacts. more means the list was cut.
func List(ctx context.Context, db *sql.DB, f Filter) (list []Contact, more bool, err error) {
	org, err := orgctx.From(ctx)
	if err != nil {
		return nil, false, err
	}
	list, err = field.Collect(ctx, db, scan, selectAll+`
		  AND (c.name ILIKE $2 OR c.email ILIKE $2) AND ($3::uuid IS NULL OR c.company_id = $3)
		  AND (c.archived_at IS NOT NULL) = $4
		ORDER BY lower(c.name), c.id LIMIT $5`, org, field.Like(f.Query), f.CompanyID, f.Archived, field.ListLimit+1)
	list, more = field.Cap(list)
	return list, more, err
}

// Options is every active contact, for pickers.
func Options(ctx context.Context, db *sql.DB) ([]field.Option, error) {
	org, err := orgctx.From(ctx)
	if err != nil {
		return nil, err
	}
	return field.Options(ctx, db,
		`SELECT id, name FROM contacts WHERE org_id = $1 AND archived_at IS NULL ORDER BY lower(name), id`, org)
}

// Archive hides a contact from lists and pickers, or brings it back.
func Archive(ctx context.Context, db *sql.DB, id uuid.UUID, archived bool) error {
	return field.SetArchived(ctx, db, "contacts", id, archived)
}

// Delete removes a contact that has no leads, notes or reminders.
func Delete(ctx context.Context, db *sql.DB, id uuid.UUID) error {
	return field.Remove(ctx, db, "contacts", id, "contact")
}
