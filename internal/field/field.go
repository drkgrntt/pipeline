// Package field is the input checks and query helpers the domain packages share.
package field

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"

	"pipeline/internal/apperr"
	"pipeline/internal/orgctx"
)

const (
	// Short is the longest single-line value, in characters.
	Short = 200
	// Long is the longest note.
	Long = 5000
	// ListLimit caps a list page.
	ListLimit = 500
)

// Optional trims s and checks its length. label starts the error message.
func Optional(label, s string, max int) (string, error) {
	s = strings.TrimSpace(s)
	// Postgres rejects both, which would surface as a server error.
	if !utf8.ValidString(s) || strings.ContainsRune(s, 0) {
		return "", apperr.Invalid(label + " has characters that can't be saved.")
	}
	if utf8.RuneCountInString(s) > max {
		return "", apperr.Invalid(label + " is too long.")
	}
	return s, nil
}

// Required is Optional that refuses an empty value.
func Required(label, s string, max int) (string, error) {
	s, err := Optional(label, s, max)
	if err == nil && s == "" {
		err = apperr.Invalid(label + " is required.")
	}
	return s, err
}

// Like turns typed text into an ILIKE pattern that matches it literally. An
// empty query matches everything.
func Like(q string) string {
	q = strings.ToValidUTF8(strings.ReplaceAll(q, "\x00", ""), "")
	return "%" + strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(strings.TrimSpace(q)) + "%"
}

// minPhoneDigits is how many digits make a search look for a phone number.
const minPhoneDigits = 7

// Digits is the digits of a search for a phone number, or "" when there are too
// few to be one.
func Digits(q string) string {
	d := strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, q)
	if len(d) < minPhoneDigits {
		return ""
	}
	return d
}

// PhoneLike is SQL matching the phone in column col against the parameter
// holding Digits, ignoring punctuation.
func PhoneLike(col, param string) string {
	return `(` + param + `::text <> '' AND regexp_replace(` + col + `, '[^0-9]', '', 'g') LIKE '%' || ` + param + `::text || '%')`
}

// Cap trims a list queried with LIMIT ListLimit+1, and reports whether there
// was more.
func Cap[T any](list []T) ([]T, bool) {
	if len(list) > ListLimit {
		return list[:ListLimit], true
	}
	return list, false
}

// Scanner is a row being read.
type Scanner interface{ Scan(...any) error }

// Collect runs a query and scans every row.
func Collect[T any](ctx context.Context, db *sql.DB, scan func(Scanner, *T) error, query string, args ...any) ([]T, error) {
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []T
	for rows.Next() {
		var v T
		if err := scan(rows, &v); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// One scans a single row, or returns apperr.ErrNotFound.
func One[T any](row *sql.Row, scan func(Scanner, *T) error) (T, error) {
	var v T
	err := scan(row, &v)
	if errors.Is(err, sql.ErrNoRows) {
		err = apperr.ErrNotFound
	}
	return v, err
}

// Option is one entry in a picker.
type Option struct {
	ID   uuid.UUID
	Name string
}

// Options lists every row of a picker query that selects an id and a name.
func Options(ctx context.Context, db *sql.DB, query string, args ...any) ([]Option, error) {
	return Collect(ctx, db, func(r Scanner, o *Option) error { return r.Scan(&o.ID, &o.Name) }, query, args...)
}

// SaveError explains a reference to a record that does not exist.
func SaveError(err error) error {
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23503" {
		return apperr.Invalid("That linked record no longer exists.")
	}
	return err
}

// OneRow turns an update that matched nothing into ErrNotFound.
func OneRow(res sql.Result, err error) error {
	if err != nil {
		return SaveError(err)
	}
	n, err := res.RowsAffected()
	if err == nil && n == 0 {
		return apperr.ErrNotFound
	}
	return err
}

// SetArchived hides a record from lists and pickers, or brings it back. table
// is a constant from the calling package, never user input. Archiving twice is
// not an error.
func SetArchived(ctx context.Context, db *sql.DB, table string, id uuid.UUID, archived bool) error {
	org, err := orgctx.From(ctx)
	if err != nil {
		return err
	}
	return OneRow(db.ExecContext(ctx, `UPDATE `+table+` SET
		archived_at = CASE WHEN $2 THEN COALESCE(archived_at, now()) END, updated_at = now()
		WHERE id = $1 AND org_id = $3`, id, archived, org))
}

// Remove deletes a record that nothing refers to. If something does, the
// database refuses and the user is told to archive instead.
func Remove(ctx context.Context, db *sql.DB, table string, id uuid.UUID, what string) error {
	org, err := orgctx.From(ctx)
	if err != nil {
		return err
	}
	res, err := db.ExecContext(ctx, `DELETE FROM `+table+` WHERE id = $1 AND org_id = $2`, id, org)
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23503" {
		return attached(what)
	}
	return OneRow(res, err)
}

// RemoveUnmarked is Remove for records that can be marked do not contact: a
// marked one is kept, so the mark can't be lost.
func RemoveUnmarked(ctx context.Context, db *sql.DB, table string, id uuid.UUID, what string) error {
	org, err := orgctx.From(ctx)
	if err != nil {
		return err
	}
	res, err := db.ExecContext(ctx, `DELETE FROM `+table+` WHERE id = $1 AND org_id = $2 AND NOT do_not_contact`, id, org)
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23503" {
		return attached(what)
	}
	err = OneRow(res, err)
	if !errors.Is(err, apperr.ErrNotFound) {
		return err
	}
	var marked bool
	switch scan := db.QueryRowContext(ctx, `SELECT do_not_contact FROM `+table+` WHERE id = $1 AND org_id = $2`, id, org).Scan(&marked); {
	case errors.Is(scan, sql.ErrNoRows):
		return err
	case scan != nil:
		return scan
	case marked:
		return apperr.Invalid("This " + what + " is marked do not contact, so it can't be deleted. Archive it instead.")
	}
	return err
}

func attached(what string) error {
	return apperr.Invalid("This " + what + " still has things attached (contacts, leads, notes or reminders). Archive it instead.")
}
