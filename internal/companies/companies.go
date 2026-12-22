// Package companies holds the organisations being talked to.
package companies

import (
	"context"
	"database/sql"

	"github.com/google/uuid"

	"pipeline/internal/field"
)

type Company struct {
	ID      uuid.UUID `json:"id"`
	Name    string    `json:"name"`
	Website string    `json:"website,omitempty"`
	// Archived records are hidden from lists and pickers but keep their history.
	Archived bool `json:"archived,omitempty"`
}

type Input struct{ Name, Website string }

func (in Input) clean() (Input, error) {
	var err error
	if in.Name, err = field.Required("Name", in.Name, field.Short); err != nil {
		return in, err
	}
	in.Website, err = field.Optional("Website", in.Website, field.Short)
	return in, err
}

func scan(r field.Scanner, c *Company) error { return r.Scan(&c.ID, &c.Name, &c.Website, &c.Archived) }

func Create(ctx context.Context, db *sql.DB, in Input) (uuid.UUID, error) {
	in, err := in.clean()
	if err != nil {
		return uuid.Nil, err
	}
	var id uuid.UUID
	err = db.QueryRowContext(ctx,
		`INSERT INTO companies (name, website) VALUES ($1, $2) RETURNING id`, in.Name, in.Website).Scan(&id)
	return id, err
}

func Update(ctx context.Context, db *sql.DB, id uuid.UUID, in Input) error {
	in, err := in.clean()
	if err != nil {
		return err
	}
	return field.OneRow(db.ExecContext(ctx,
		`UPDATE companies SET name = $2, website = $3, updated_at = now() WHERE id = $1`, id, in.Name, in.Website))
}

func Get(ctx context.Context, db *sql.DB, id uuid.UUID) (Company, error) {
	return field.One(db.QueryRowContext(ctx, `SELECT id, name, website, archived_at IS NOT NULL FROM companies WHERE id = $1`, id), scan)
}

// List returns active companies whose name contains q. more means the list
// was cut.
func List(ctx context.Context, db *sql.DB, q string) (list []Company, more bool, err error) {
	return listBy(ctx, db, q, false)
}

// ListArchived is List for the archived ones.
func ListArchived(ctx context.Context, db *sql.DB, q string) (list []Company, more bool, err error) {
	return listBy(ctx, db, q, true)
}

func listBy(ctx context.Context, db *sql.DB, q string, archived bool) (list []Company, more bool, err error) {
	list, err = field.Collect(ctx, db, scan, `
		SELECT id, name, website, archived_at IS NOT NULL FROM companies
		WHERE name ILIKE $1 AND (archived_at IS NOT NULL) = $2
		ORDER BY lower(name), id LIMIT $3`, field.Like(q), archived, field.ListLimit+1)
	list, more = field.Cap(list)
	return list, more, err
}

// Options is every active company, for pickers.
func Options(ctx context.Context, db *sql.DB) ([]field.Option, error) {
	return field.Options(ctx, db, `SELECT id, name FROM companies WHERE archived_at IS NULL ORDER BY lower(name), id`)
}

// Archive hides a company from lists and pickers, or brings it back.
func Archive(ctx context.Context, db *sql.DB, id uuid.UUID, archived bool) error {
	return field.SetArchived(ctx, db, "companies", id, archived)
}

// Delete removes a company that has no contacts, leads, notes or reminders.
func Delete(ctx context.Context, db *sql.DB, id uuid.UUID) error {
	return field.Remove(ctx, db, "companies", id, "company")
}
