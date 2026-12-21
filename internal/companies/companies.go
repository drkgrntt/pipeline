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

func scan(r field.Scanner, c *Company) error { return r.Scan(&c.ID, &c.Name, &c.Website) }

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
	return field.One(db.QueryRowContext(ctx, `SELECT id, name, website FROM companies WHERE id = $1`, id), scan)
}

// List returns companies whose name contains q. more means the list was cut.
func List(ctx context.Context, db *sql.DB, q string) (list []Company, more bool, err error) {
	list, err = field.Collect(ctx, db, scan, `
		SELECT id, name, website FROM companies WHERE name ILIKE $1
		ORDER BY lower(name), id LIMIT $2`, field.Like(q), field.ListLimit+1)
	list, more = field.Cap(list)
	return list, more, err
}

// Options is every company, for pickers.
func Options(ctx context.Context, db *sql.DB) ([]field.Option, error) {
	return field.Options(ctx, db, `SELECT id, name FROM companies ORDER BY lower(name), id`)
}
