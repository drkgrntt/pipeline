package main

import (
	"bytes"
	"context"
	"database/sql"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"pipeline/internal/apitokens"
	"pipeline/internal/auth"
	"pipeline/internal/orgctx"
	"pipeline/internal/testutil"
)

func TestFirstLine(t *testing.T) {
	for in, want := range map[string]string{"pw 1 \n": "pw 1 ", "pw\r\nmore": "pw", "pw": "pw", "": ""} {
		if got, err := firstLine(strings.NewReader(in)); err != nil || got != want {
			t.Errorf("firstLine(%q) = %q, %v", in, got, err)
		}
	}
}

func TestEmailRequired(t *testing.T) {
	if run(options{}) == nil {
		t.Fatal("expected an error")
	}
}

func TestOrgRequiredToCreateOrJoin(t *testing.T) {
	for _, o := range []options{
		{email: "a@b.co"},
		{email: "a@b.co", org: "not-an-id"},
		{email: "a@b.co", join: true},
		{email: "a@b.co", reset: true, join: true},
	} {
		if run(o) == nil {
			t.Errorf("%+v: expected an error", o)
		}
	}
}

func TestRemoveCannotBeCombined(t *testing.T) {
	org := "0b5c1a1e-0000-4000-8000-000000000001"
	for name, o := range map[string]options{
		"reset":  {email: "a@b.co", org: org, remove: true, reset: true},
		"join":   {email: "a@b.co", org: org, remove: true, join: true},
		"role":   {email: "a@b.co", org: org, remove: true, role: "member"},
		"no org": {email: "a@b.co", remove: true},
	} {
		if err := validate(o); err == nil && name != "no org" {
			t.Errorf("%s: expected an error", name)
		}
		if err := run(o); err == nil {
			t.Errorf("%s: run accepted it", name)
		}
	}
	if err := validate(options{email: "a@b.co", org: org, remove: true}); err != nil {
		t.Errorf("plain -remove: %v", err)
	}
}

type fixture struct {
	svc               *auth.Service
	db                *sql.DB
	orgX, orgY        uuid.UUID
	owner, member, lo uuid.UUID // lo: a member of org Y only
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	db := testutil.NewDB(t)
	ctx := context.Background()
	f := fixture{svc: auth.New(db), db: db}
	var err error
	if f.orgX, err = f.svc.CreateOrg(ctx, "X"); err != nil {
		t.Fatal(err)
	}
	if f.orgY, err = f.svc.CreateOrg(ctx, "Y"); err != nil {
		t.Fatal(err)
	}
	mk := func(email string, org uuid.UUID, role string) uuid.UUID {
		id, err := f.svc.CreateUserInOrg(ctx, email, "password123", org, role)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	f.owner = mk("owner@b.co", f.orgX, auth.RoleOwner)
	f.member = mk("member@b.co", f.orgX, auth.RoleMember)
	f.lo = mk("only-y@b.co", f.orgY, auth.RoleOwner)
	if err := f.svc.AddMember(ctx, f.member, f.orgY, auth.RoleMember); err != nil {
		t.Fatal(err)
	}
	return f
}

func (f fixture) token(t *testing.T, org, by uuid.UUID, name string) string {
	t.Helper()
	s, err := apitokens.Create(orgctx.With(context.Background(), org), f.db, name, true, by)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func (f fixture) works(secret string) bool {
	_, err := apitokens.Authenticate(context.Background(), f.db, secret, time.Now())
	return err == nil
}

func TestRemoveFromOrg(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	mineX := f.token(t, f.orgX, f.member, "mine in X")
	mineY := f.token(t, f.orgY, f.member, "mine in Y")
	ownersX := f.token(t, f.orgX, f.owner, "owner's")
	unknownX := f.token(t, f.orgX, uuid.Nil, "unknown")

	var out bytes.Buffer
	if err := removeFromOrg(ctx, f.svc, "MEMBER@b.co", f.orgX, &out); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.RoleIn(ctx, f.member, f.orgX); err == nil {
		t.Error("still a member of X")
	}
	if _, err := f.svc.RoleIn(ctx, f.member, f.orgY); err != nil {
		t.Error("removal from X took them out of Y")
	}
	if f.works(mineX) || !f.works(mineY) || !f.works(ownersX) || !f.works(unknownX) {
		t.Errorf("wrong tokens revoked: mineX=%v mineY=%v owner=%v unknown=%v", f.works(mineX), f.works(mineY), f.works(ownersX), f.works(unknownX))
	}
	for _, want := range []string{"Removed MEMBER@b.co", "Revoked 1 API token", "1 other org"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("output missing %q:\n%s", want, out.String())
		}
	}
}

// Removed from their only org: the account stays, cannot log in, and the output says so.
func TestRemoveFromOnlyOrgLeavesAnOrphan(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	// Make a second owner in Y so the only-Y account can go.
	if err := f.svc.AddMember(ctx, f.member, f.orgY, auth.RoleOwner); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := removeFromOrg(ctx, f.svc, "only-y@b.co", f.orgY, &out); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.UserByEmail(ctx, "only-y@b.co"); err != nil {
		t.Errorf("the account was deleted: %v", err)
	}
	if orgs, _ := f.svc.OrgsOf(ctx, f.lo); len(orgs) != 0 {
		t.Errorf("orgs left: %v", orgs)
	}
	for _, want := range []string{"still exists", "cannot log in", "-join"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("output missing %q:\n%s", want, out.String())
		}
	}
}

func TestRemoveRefusals(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	tok := f.token(t, f.orgX, f.owner, "owner's")
	for name, c := range map[string]struct {
		email string
		org   uuid.UUID
		want  string
	}{
		"last owner":     {"owner@b.co", f.orgX, "at least one owner"},
		"not in the org": {"only-y@b.co", f.orgX, "not in that org"},
		"no such user":   {"nobody@b.co", f.orgX, "no account"},
		"no such org":    {"member@b.co", uuid.New(), "not in that org"},
	} {
		var out bytes.Buffer
		err := removeFromOrg(ctx, f.svc, c.email, c.org, &out)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want %q", name, err, c.want)
		}
		if out.Len() != 0 {
			t.Errorf("%s: printed %q", name, out.String())
		}
	}
	if !f.works(tok) {
		t.Error("a refused removal revoked a token")
	}
	if _, err := f.svc.RoleIn(ctx, f.owner, f.orgX); err != nil {
		t.Error("the last owner was removed")
	}
}
