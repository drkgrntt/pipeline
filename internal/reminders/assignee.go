package reminders

import (
	"context"
	"database/sql"
	"slices"
	"strings"

	"github.com/google/uuid"

	"pipeline/internal/apperr"
	"pipeline/internal/field"
	"pipeline/internal/orgctx"
)

// maxPeople matches the cap on the members screen.
const maxPeople = 500

var errAssignee = apperr.Invalid("The assignee must be a member of this org.")

// checkAssignee refuses anyone outside the org. Nobody is always allowed.
func checkAssignee(ctx context.Context, db *sql.DB, org uuid.UUID, user uuid.NullUUID) error {
	if !user.Valid {
		return nil
	}
	var ok bool
	err := db.QueryRowContext(ctx,
		`SELECT EXISTS (SELECT 1 FROM memberships WHERE user_id = $1 AND org_id = $2)`, user.UUID, org).Scan(&ok)
	if err == nil && !ok {
		err = errAssignee
	}
	return err
}

type person struct {
	id          uuid.UUID
	email, name string
}

func members(ctx context.Context, db *sql.DB) ([]person, error) {
	org, err := orgctx.From(ctx)
	if err != nil {
		return nil, err
	}
	return field.Collect(ctx, db, func(r field.Scanner, p *person) error { return r.Scan(&p.id, &p.email, &p.name) },
		`SELECT u.id, u.email, split_part(u.email, '@', 1) FROM memberships m JOIN users u ON u.id = m.user_id
		 WHERE m.org_id = $1 ORDER BY lower(u.email), u.id LIMIT $2`, org, maxPeople)
}

// People is who a reminder can be given to, for the picker. An org with one
// person has no choice to make, so it gets none.
func People(ctx context.Context, db *sql.DB) ([]field.Option, error) {
	list, err := members(ctx, db)
	if err != nil || len(list) < 2 {
		return nil, err
	}
	out := make([]field.Option, len(list))
	for i, p := range list {
		out[i] = field.Option{ID: p.id, Name: p.name}
	}
	return out, nil
}

// Assignee finds a member by email, or by the part before the "@". Blank means
// nobody.
func Assignee(ctx context.Context, db *sql.DB, who string) (uuid.NullUUID, error) {
	who = strings.TrimSpace(who)
	if who == "" {
		return uuid.NullUUID{}, nil
	}
	list, err := members(ctx, db)
	if err != nil {
		return uuid.NullUUID{}, err
	}
	match := func(by func(person) string) []person {
		return slices.DeleteFunc(slices.Clone(list), func(p person) bool { return !strings.EqualFold(by(p), who) })
	}
	found := match(func(p person) string { return p.email })
	if len(found) == 0 {
		found = match(func(p person) string { return p.name })
	}
	switch len(found) {
	case 1:
		return uuid.NullUUID{UUID: found[0].id, Valid: true}, nil
	case 0:
		return uuid.NullUUID{}, errAssignee
	}
	return uuid.NullUUID{}, apperr.Invalid("More than one member has that name. Use their email.")
}
