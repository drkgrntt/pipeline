package auth

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"

	"pipeline/internal/apitokens"
	"pipeline/internal/apperr"
)

// Roles. An owner may change org settings, API tokens and members; a member has
// the same access to the org's records.
const (
	RoleOwner  = "owner"
	RoleMember = "member"
)

// ErrNotMember means the user has no membership in the org. It is reported as
// not found, so an org id the user cannot use looks like one that does not exist.
var ErrNotMember = errors.New("not a member of that org")

// DemoOrgNameMessage is why the demo org keeps its name.
const DemoOrgNameMessage = "This is the demo account, so the org can't be renamed."

// Org is an org a user belongs to.
type Org struct {
	ID   uuid.UUID
	Name string
	Role string
}

// orgName trims and checks a name, for a new org and a rename alike.
func orgName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 100 || !utf8.ValidString(name) || strings.ContainsFunc(name, unicode.IsControl) {
		return "", apperr.Invalid("An org name is 1 to 100 characters.")
	}
	return name, nil
}

// CreateOrg makes an empty org.
func (s *Service) CreateOrg(ctx context.Context, name string) (uuid.UUID, error) {
	name, err := orgName(name)
	if err != nil {
		return uuid.Nil, err
	}
	var id uuid.UUID
	if err := s.db.QueryRowContext(ctx, `INSERT INTO orgs (name) VALUES ($1) RETURNING id`, name).Scan(&id); err != nil {
		return uuid.Nil, fmt.Errorf("create org: %w", err)
	}
	return id, nil
}

// RenameOrg changes the org's name. The demo login is shared, so its org keeps
// its name. The caller checks that the person is an owner of orgID.
func (s *Service) RenameOrg(ctx context.Context, orgID uuid.UUID, name string) error {
	if orgID == DemoOrgID {
		return apperr.Invalid(DemoOrgNameMessage)
	}
	name, err := orgName(name)
	if err != nil {
		return err
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE orgs SET name = $2, updated_at = now() WHERE id = $1`, orgID, name); err != nil {
		return fmt.Errorf("rename org: %w", err)
	}
	return nil
}

// AddMember puts a user in an org with a role, or changes the role they have.
func (s *Service) AddMember(ctx context.Context, userID, orgID uuid.UUID, role string) error {
	if role != RoleOwner && role != RoleMember {
		return apperr.Invalid("A role is owner or member.")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("add member: %w", err)
	}
	defer tx.Rollback() //nolint:errcheck // no-op after Commit
	if role == RoleMember {
		if err := guardLastOwner(ctx, tx, orgID, userID); err != nil {
			return err
		}
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO memberships (user_id, org_id, role) VALUES ($1, $2, $3)
		ON CONFLICT (user_id, org_id) DO UPDATE SET role = EXCLUDED.role`, userID, orgID, role)
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23503" {
		return apperr.Invalid("That user or org does not exist.")
	}
	if err != nil {
		return fmt.Errorf("add member: %w", err)
	}
	return tx.Commit()
}

// HasOwner reports whether an org has an owner.
func (s *Service) HasOwner(ctx context.Context, orgID uuid.UUID) (bool, error) {
	var ok bool
	err := s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM memberships WHERE org_id = $1 AND role = 'owner')`, orgID).Scan(&ok)
	return ok, err
}

// UserByEmail finds an account's id.
func (s *Service) UserByEmail(ctx context.Context, email string) (uuid.UUID, error) {
	var id uuid.UUID
	err := s.db.QueryRowContext(ctx, `SELECT id FROM users WHERE lower(email) = lower($1)`,
		strings.TrimSpace(email)).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return uuid.Nil, ErrNoUser
	}
	return id, err
}

// OrgsOf lists the orgs a user belongs to, oldest membership first. The first
// is where a new login starts.
func (s *Service) OrgsOf(ctx context.Context, userID uuid.UUID) ([]Org, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT o.id, o.name, m.role FROM memberships m JOIN orgs o ON o.id = m.org_id
		WHERE m.user_id = $1 ORDER BY m.created_at, o.name, o.id`, userID)
	if err != nil {
		return nil, fmt.Errorf("list orgs: %w", err)
	}
	defer rows.Close()
	var out []Org
	for rows.Next() {
		var o Org
		if err := rows.Scan(&o.ID, &o.Name, &o.Role); err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

// RoleIn is the user's role in an org, or ErrNotMember.
func (s *Service) RoleIn(ctx context.Context, userID, orgID uuid.UUID) (string, error) {
	var role string
	err := s.db.QueryRowContext(ctx,
		`SELECT role FROM memberships WHERE user_id = $1 AND org_id = $2`, userID, orgID).Scan(&role)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotMember
	}
	return role, err
}

// SwitchOrg points a session at another org the session's user belongs to.
func (s *Service) SwitchOrg(ctx context.Context, sessionID, userID, orgID uuid.UUID) error {
	return sessions.Switch(ctx, s.db, sessionID, userID, orgID)
}

// guardLastOwner refuses a change that would leave the org with no owner, if
// userID is the org's only owner. It locks the owners, so two concurrent
// demotions cannot both pass. Call it inside the transaction that makes the change.
func guardLastOwner(ctx context.Context, tx *sql.Tx, orgID, userID uuid.UUID) error {
	// An org keeps at least one owner: without one nobody can manage its API
	// tokens.
	rows, err := tx.QueryContext(ctx, `SELECT user_id FROM memberships WHERE org_id = $1 AND role = 'owner' FOR UPDATE`, orgID)
	if err != nil {
		return fmt.Errorf("check owners: %w", err)
	}
	var owners []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		owners = append(owners, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	if len(owners) == 1 && owners[0] == userID {
		return apperr.Invalid("An org needs at least one owner. Make someone else an owner first.")
	}
	return nil
}

// Member is one person in an org.
type Member struct {
	UserID uuid.UUID
	Email  string
	Role   string
	Joined time.Time
}

// maxMembers caps the list; an org this size is far past what the screen is for.
const maxMembers = 500

// Members lists an org's people, oldest first.
func (s *Service) Members(ctx context.Context, orgID uuid.UUID) ([]Member, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT u.id, u.email, m.role, m.created_at FROM memberships m JOIN users u ON u.id = m.user_id
		WHERE m.org_id = $1 ORDER BY m.created_at, u.email, u.id LIMIT $2`, orgID, maxMembers)
	if err != nil {
		return nil, fmt.Errorf("list members: %w", err)
	}
	defer rows.Close()
	var out []Member
	for rows.Next() {
		var m Member
		if err := rows.Scan(&m.UserID, &m.Email, &m.Role, &m.Joined); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// SetMemberRole changes the role of someone already in the org. A person who is
// not in it is ErrNotMember, the same as one who does not exist. The last owner
// cannot be demoted.
func (s *Service) SetMemberRole(ctx context.Context, orgID, userID uuid.UUID, role string) error {
	if role != RoleOwner && role != RoleMember {
		return apperr.Invalid("A role is owner or member.")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("set role: %w", err)
	}
	defer tx.Rollback() //nolint:errcheck // no-op after Commit
	if role == RoleMember {
		if err := guardLastOwner(ctx, tx, orgID, userID); err != nil {
			return err
		}
	}
	res, err := tx.ExecContext(ctx, `UPDATE memberships SET role = $3 WHERE user_id = $1 AND org_id = $2`, userID, orgID, role)
	if err != nil {
		return fmt.Errorf("set role: %w", err)
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		if err == nil {
			err = ErrNotMember
		}
		return err
	}
	return tx.Commit()
}

// RemoveMember takes someone out of the org, and in the same transaction moves
// their sessions in this org to the oldest other org they belong to, or ends
// them if there is none. The next request on such a session is already in
// the new org (or signed out). It also revokes the live API tokens this person
// made in this org and returns how many; tokens with no recorded creator, and
// the person's tokens in other orgs, are not touched. The last owner cannot be
// removed. The CLI and the members screen both come through here.
func (s *Service) RemoveMember(ctx context.Context, orgID, userID uuid.UUID) (int, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("remove member: %w", err)
	}
	defer tx.Rollback() //nolint:errcheck // no-op after Commit
	if err := guardLastOwner(ctx, tx, orgID, userID); err != nil {
		return 0, err
	}
	res, err := tx.ExecContext(ctx, `DELETE FROM memberships WHERE user_id = $1 AND org_id = $2`, userID, orgID)
	if err != nil {
		return 0, fmt.Errorf("remove member: %w", err)
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		if err == nil {
			err = ErrNotMember
		}
		return 0, err
	}
	var next uuid.NullUUID
	err = tx.QueryRowContext(ctx, `
		SELECT org_id FROM memberships WHERE user_id = $1 AND org_id <> $2
		ORDER BY created_at, org_id LIMIT 1`, userID, orgID).Scan(&next)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return 0, fmt.Errorf("remove member: %w", err)
	}
	if errors.Is(err, sql.ErrNoRows) {
		_, err = tx.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = $1 AND org_id = $2`, userID, orgID)
	} else {
		_, err = tx.ExecContext(ctx, `UPDATE sessions SET org_id = $3, updated_at = now() WHERE user_id = $1 AND org_id = $2`, userID, orgID, next.UUID)
	}
	if err != nil {
		return 0, fmt.Errorf("remove member: %w", err)
	}
	revoked, err := apitokens.RevokeCreatedBy(ctx, tx, orgID, userID)
	if err != nil {
		return 0, err
	}
	return revoked, tx.Commit()
}
