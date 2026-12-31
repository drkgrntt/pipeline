// Package leads holds possible pieces of work and their pipeline stage.
package leads

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"

	"github.com/google/uuid"

	"pipeline/internal/apperr"
	"pipeline/internal/field"
	"pipeline/internal/orgctx"
)

// Stages in pipeline order. The schema has the same list.
var Stages = []string{"new", "contacted", "qualified", "proposal", "won", "lost"}

// Open reports whether a stage is still in play.
func Open(stage string) bool { return stage != "won" && stage != "lost" }

type Lead struct {
	ID         uuid.UUID     `json:"id"`
	CompanyID  uuid.NullUUID `json:"company_id"`
	ContactID  uuid.NullUUID `json:"contact_id"`
	Company    string        `json:"company,omitempty"`
	Contact    string        `json:"contact,omitempty"`
	Title      string        `json:"title"`
	Stage      string        `json:"stage"`
	ValueCents *int64        `json:"value_cents"` // nil when not estimated
	Archived   bool          `json:"archived,omitempty"`
	// Source is where the lead came from, such as "ad: SAL".
	Source string `json:"source,omitempty"`
	// IdleDays is whole days since the lead's last note, stage change or edit.
	IdleDays int `json:"days_idle"`
	// DoNotContact is true when the company, the contact or the contact's
	// company is marked.
	DoNotContact bool `json:"do_not_contact,omitempty"`
}

// StaleDays is how long an open lead can sit untouched before it counts as stale.
const StaleDays = 14

// Stale reports whether an open lead has been idle for StaleDays or more.
func (l Lead) Stale() bool { return Open(l.Stage) && l.IdleDays >= StaleDays }

// Sort orders for Filter.Sort.
const SortIdle = "idle" // longest idle first

type Input struct {
	CompanyID, ContactID uuid.NullUUID
	Title                string
	Stage                string // empty means new on create, unchanged on update
	ValueCents           *int64
	Source               string
}

var errStage = apperr.Invalid("Pick a stage from the list.")

func (in Input) clean() (Input, error) {
	var err error
	if in.Title, err = field.Required("Title", in.Title, field.Short); err != nil {
		return in, err
	}
	if in.Source, err = field.Optional("Source", in.Source, field.Short); err != nil {
		return in, err
	}
	if in.Stage != "" && !slices.Contains(Stages, in.Stage) {
		return in, errStage
	}
	if in.ValueCents != nil && *in.ValueCents < 0 {
		return in, apperr.Invalid("Value can't be negative.")
	}
	if !in.CompanyID.Valid && !in.ContactID.Valid {
		return in, apperr.Invalid("Pick a company or a contact.")
	}
	return in, nil
}

// lastTouch is when a lead last changed: its own row (edits and stage changes)
// or its newest note or log entry. The activities lookup uses
// activities_lead_id_idx.
const lastTouch = `GREATEST(l.updated_at, COALESCE(la.at, l.updated_at))`

const selectAll = `
	SELECT l.id, l.company_id, l.contact_id, COALESCE(co.name, ''), COALESCE(c.name, ''),
	       l.title, l.stage, l.value_cents, l.archived_at IS NOT NULL, COALESCE(l.source, ''),
	       GREATEST(floor(extract(epoch FROM now() - ` + lastTouch + `) / 86400), 0)::int,
	       EXISTS (SELECT 1 FROM companies dc
	               WHERE dc.id = l.company_id AND dc.org_id = l.org_id AND dc.do_not_contact)
	       OR EXISTS (SELECT 1 FROM contacts dp
	                  LEFT JOIN companies de ON de.id = dp.company_id AND de.org_id = dp.org_id
	                  WHERE dp.id = l.contact_id AND dp.org_id = l.org_id
	                    AND (dp.do_not_contact OR de.do_not_contact))
	FROM leads l
	LEFT JOIN LATERAL (
		SELECT max(GREATEST(a.created_at, a.updated_at)) AS at
		FROM activities a WHERE a.lead_id = l.id AND a.org_id = l.org_id
	) la ON true
	LEFT JOIN companies co ON co.id = l.company_id AND co.org_id = l.org_id
	LEFT JOIN contacts c ON c.id = l.contact_id AND c.org_id = l.org_id
	WHERE l.org_id = $1`

func scan(r field.Scanner, l *Lead) error {
	return r.Scan(&l.ID, &l.CompanyID, &l.ContactID, &l.Company, &l.Contact, &l.Title, &l.Stage, &l.ValueCents, &l.Archived, &l.Source, &l.IdleDays, &l.DoNotContact)
}

func Create(ctx context.Context, db *sql.DB, in Input) (uuid.UUID, error) {
	in, err := in.clean()
	if err != nil {
		return uuid.Nil, err
	}
	if in.Stage == "" {
		in.Stage = Stages[0]
	}
	org, err := orgctx.From(ctx)
	if err != nil {
		return uuid.Nil, err
	}
	var id uuid.UUID
	// A lead with only a contact takes the contact's company, so it shows there too.
	err = db.QueryRowContext(ctx, `
		INSERT INTO leads (org_id, company_id, contact_id, title, stage, value_cents, source)
		VALUES ($1, COALESCE($2, (SELECT company_id FROM contacts WHERE id = $3 AND org_id = $1)), $3, $4, $5, $6, $7)
		RETURNING id`,
		org, in.CompanyID, in.ContactID, in.Title, in.Stage, in.ValueCents, in.Source).Scan(&id)
	return id, field.SaveError(err)
}

// Update saves the lead and logs a stage change.
func Update(ctx context.Context, db *sql.DB, id uuid.UUID, in Input) error {
	in, err := in.clean()
	if err != nil {
		return err
	}
	org, err := orgctx.From(ctx)
	if err != nil {
		return err
	}
	return inTx(ctx, db, func(tx *sql.Tx) error {
		if err := changeStage(ctx, tx, org, id, in.Stage); err != nil {
			return err
		}
		return field.OneRow(tx.ExecContext(ctx, `
			UPDATE leads SET company_id = COALESCE($2, (SELECT company_id FROM contacts WHERE id = $3 AND org_id = $6)),
			       contact_id = $3, title = $4, value_cents = $5, source = $7, updated_at = now()
			WHERE id = $1 AND org_id = $6`, id, in.CompanyID, in.ContactID, in.Title, in.ValueCents, org, in.Source))
	})
}

// SetStage moves a lead along the pipeline and logs it.
func SetStage(ctx context.Context, db *sql.DB, id uuid.UUID, stage string) error {
	if !slices.Contains(Stages, stage) {
		return errStage
	}
	org, err := orgctx.From(ctx)
	if err != nil {
		return err
	}
	return inTx(ctx, db, func(tx *sql.Tx) error { return changeStage(ctx, tx, org, id, stage) })
}

// changeStage writes the stage and its log entry together. The row lock keeps
// two changes at once from logging the same starting stage.
func changeStage(ctx context.Context, tx *sql.Tx, org, id uuid.UUID, stage string) error {
	var old string
	err := tx.QueryRowContext(ctx, `SELECT stage FROM leads WHERE id = $1 AND org_id = $2 FOR UPDATE`, id, org).Scan(&old)
	if errors.Is(err, sql.ErrNoRows) {
		return apperr.ErrNotFound
	}
	if err != nil || stage == "" || stage == old {
		return err
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE leads SET stage = $2, updated_at = now() WHERE id = $1 AND org_id = $3`, id, stage, org); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx,
		`INSERT INTO activities (org_id, lead_id, kind, body, created_by_user_id) VALUES ($1, $2, 'stage_change', $3, $4)`,
		org, id, fmt.Sprintf("Stage changed from %s to %s", old, stage), orgctx.User(ctx))
	return err
}

func inTx(ctx context.Context, db *sql.DB, fn func(*sql.Tx) error) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}

func Get(ctx context.Context, db *sql.DB, id uuid.UUID) (Lead, error) {
	org, err := orgctx.From(ctx)
	if err != nil {
		return Lead{}, err
	}
	return field.One(db.QueryRowContext(ctx, selectAll+` AND l.id = $2`, org, id), scan)
}

type Filter struct {
	Query                string // part of the title, company or contact name
	Stage                string // empty for all
	CompanyID, ContactID uuid.NullUUID
	Archived             bool // list the archived ones instead of the active ones
	// StaleOnly keeps open leads idle for StaleDays or more, longest idle first.
	StaleOnly bool
	Sort      string // empty for most recently changed first, or SortIdle
}

// List returns matching leads, most recently changed first unless Sort or
// StaleOnly says otherwise. more means the list was cut.
func List(ctx context.Context, db *sql.DB, f Filter) (list []Lead, more bool, err error) {
	if f.Stage != "" && !slices.Contains(Stages, f.Stage) {
		return nil, false, errStage
	}
	if f.Sort != "" && f.Sort != SortIdle {
		return nil, false, apperr.Invalid("Sort by idle time or leave it blank.")
	}
	org, err := orgctx.From(ctx)
	if err != nil {
		return nil, false, err
	}
	order := `l.updated_at DESC, l.id`
	if f.StaleOnly || f.Sort == SortIdle {
		order = lastTouch + ` ASC, l.id`
	}
	list, err = field.Collect(ctx, db, scan, selectAll+`
		  AND (l.title ILIKE $2 OR co.name ILIKE $2 OR c.name ILIKE $2)
		  AND ($3 = '' OR l.stage = $3)
		  AND ($4::uuid IS NULL OR l.company_id = $4)
		  AND ($5::uuid IS NULL OR l.contact_id = $5)
		  AND (l.archived_at IS NOT NULL) = $6
		  AND (NOT $8 OR (l.stage NOT IN ('won', 'lost') AND `+lastTouch+` <= now() - make_interval(days => $9)))
		ORDER BY `+order+` LIMIT $7`,
		org, field.Like(f.Query), f.Stage, f.CompanyID, f.ContactID, f.Archived, field.ListLimit+1,
		f.StaleOnly, StaleDays)
	list, more = field.Cap(list)
	return list, more, err
}

// Archive hides a lead from lists and totals, or brings it back.
func Archive(ctx context.Context, db *sql.DB, id uuid.UUID, archived bool) error {
	return field.SetArchived(ctx, db, "leads", id, archived)
}

// Delete removes a lead that has no notes, reminders or stage changes.
func Delete(ctx context.Context, db *sql.DB, id uuid.UUID) error {
	return field.Remove(ctx, db, "leads", id, "lead")
}

type StageTotal struct {
	Stage      string
	Count      int
	ValueCents int64
}

// Totals counts every active lead by stage, in pipeline order.
func Totals(ctx context.Context, db *sql.DB) ([]StageTotal, error) {
	org, err := orgctx.From(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := field.Collect(ctx, db, func(r field.Scanner, t *StageTotal) error {
		return r.Scan(&t.Stage, &t.Count, &t.ValueCents)
	}, `SELECT stage, count(*), COALESCE(sum(value_cents), 0)::bigint FROM leads
		WHERE org_id = $1 AND archived_at IS NULL GROUP BY stage`, org)
	if err != nil {
		return nil, err
	}
	out := make([]StageTotal, len(Stages))
	for i, s := range Stages {
		out[i].Stage = s
		for _, r := range rows {
			if r.Stage == s {
				out[i] = r
			}
		}
	}
	return out, nil
}
