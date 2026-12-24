package database_test

import (
	"context"
	"testing"

	"pipeline/internal/database"
	"pipeline/internal/testutil"
)

// The deployed database has one account and no orgs. Moving to the org schema
// must put all of it in one org, lose nothing, and roll back cleanly.
func TestMigrationPutsExistingDataInOneOrgAndRollsBack(t *testing.T) {
	ctx := context.Background()
	db := testutil.NewDB(t)
	if err := database.MigrateTo(ctx, db, 3); err != nil {
		t.Fatal(err)
	}
	exec := func(q string) {
		t.Helper()
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("%v\n%s", err, q)
		}
	}
	// The data as it is in production: made by the old code, with no org.
	exec(`INSERT INTO users (email, password_hash) VALUES ('old@example.test', 'x'), ('second@example.test', 'x')`)
	exec(`INSERT INTO companies (id, name) VALUES ('00000000-0000-0000-0000-00000000c001', 'Old Co')`)
	exec(`INSERT INTO contacts (id, company_id, name) VALUES ('00000000-0000-0000-0000-00000000c002', '00000000-0000-0000-0000-00000000c001', 'Old Contact')`)
	exec(`INSERT INTO leads (id, company_id, title) VALUES ('00000000-0000-0000-0000-00000000c003', '00000000-0000-0000-0000-00000000c001', 'Old Deal')`)
	exec(`INSERT INTO reminders (lead_id, due_on, note) VALUES ('00000000-0000-0000-0000-00000000c003', '2026-01-01', 'old reminder')`)
	exec(`INSERT INTO activities (lead_id, kind, body) VALUES ('00000000-0000-0000-0000-00000000c003', 'note', 'old note')`)
	exec(`INSERT INTO api_tokens (name, token_hash) VALUES ('old token', 'old-hash')`)
	exec(`INSERT INTO sessions (user_id, token_hash, rotated_at, expires_at)
		SELECT id, 'old-session', now(), now() + interval '1 day' FROM users WHERE email = 'old@example.test'`)

	counts := func() map[string]int {
		out := map[string]int{}
		for _, table := range []string{"users", "companies", "contacts", "leads", "reminders", "activities", "api_tokens", "sessions"} {
			var n int
			if err := db.QueryRow("SELECT count(*) FROM " + table).Scan(&n); err != nil {
				t.Fatal(err)
			}
			out[table] = n
		}
		return out
	}
	before := counts()

	for round := 1; round <= 2; round++ { // up, down, and up again
		if err := database.MigrateTo(ctx, db, 7); err != nil {
			t.Fatalf("round %d up: %v", round, err)
		}
		var orgs, members, owners int
		if err := db.QueryRow(`SELECT (SELECT count(*) FROM orgs), (SELECT count(*) FROM memberships),
			(SELECT count(*) FROM memberships WHERE role = 'owner')`).Scan(&orgs, &members, &owners); err != nil {
			t.Fatal(err)
		}
		if orgs != 1 || members != 2 || owners != 2 {
			t.Errorf("round %d: orgs=%d memberships=%d owners=%d, want 1, 2, 2", round, orgs, members, owners)
		}
		for table, n := range counts() {
			if n != before[table] {
				t.Errorf("round %d: %s has %d rows, had %d", round, table, n, before[table])
			}
		}
		for _, table := range []string{"companies", "contacts", "leads", "reminders", "activities", "api_tokens", "sessions"} {
			var stray int
			if err := db.QueryRow(`SELECT count(*) FROM ` + table + ` WHERE org_id IS DISTINCT FROM (SELECT id FROM orgs)`).Scan(&stray); err != nil {
				t.Fatal(err)
			}
			if stray != 0 {
				t.Errorf("round %d: %d rows of %s are not in the org", round, stray, table)
			}
		}
		if round == 1 {
			if err := database.MigrateTo(ctx, db, 3); err != nil {
				t.Fatalf("down: %v", err)
			}
			for table, n := range counts() {
				if n != before[table] {
					t.Errorf("after down: %s has %d rows, had %d", table, n, before[table])
				}
			}
			var tables int
			if err := db.QueryRow(`SELECT count(*) FROM information_schema.tables WHERE table_name IN ('orgs', 'memberships')`).Scan(&tables); err != nil || tables != 0 {
				t.Errorf("after down: %d org tables remain (%v)", tables, err)
			}
			// The old code's inserts work again against the rolled-back schema.
			exec(`INSERT INTO companies (name) VALUES ('Written after rollback')`)
			exec(`DELETE FROM companies WHERE name = 'Written after rollback'`)
		}
	}
}

// A new install, or a test, has no data and so gets no org.
func TestMigrationMakesNoOrgForAnEmptyDatabase(t *testing.T) {
	db := testutil.NewDB(t)
	var n int
	if err := db.QueryRow(`SELECT count(*) FROM orgs`).Scan(&n); err != nil || n != 0 {
		t.Errorf("%d orgs in a new database (%v)", n, err)
	}
}

// A reminder with no parent is the one row the old trigger list missed: it still
// gets the backfill, instead of a NULL org_id that stops the NOT NULL step.
func TestMigrationBackfillsADatabaseWithOnlyAReminder(t *testing.T) {
	ctx := context.Background()
	db := testutil.NewDB(t)
	if err := database.MigrateTo(ctx, db, 3); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO reminders (due_on, note) VALUES ('2026-01-01', 'lonely')`); err != nil {
		t.Skipf("a parentless reminder is not allowed by the schema: %v", err)
	}
	if err := database.MigrateTo(ctx, db, 7); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	var orgs, inOrg int
	if err := db.QueryRow(`SELECT (SELECT count(*) FROM orgs), (SELECT count(*) FROM reminders WHERE org_id IN (SELECT id FROM orgs))`).Scan(&orgs, &inOrg); err != nil || orgs != 1 || inOrg != 1 {
		t.Errorf("orgs=%d reminders in the org=%d (%v)", orgs, inOrg, err)
	}
}

// Rolling back once a second org exists would merge two orgs' data, so it is
// refused and nothing changes.
func TestRollbackIsRefusedOnceASecondOrgExists(t *testing.T) {
	ctx := context.Background()
	db := testutil.NewDB(t)
	if _, err := db.Exec(`INSERT INTO orgs (name) VALUES ('One'), ('Two')`); err != nil {
		t.Fatal(err)
	}
	if err := database.MigrateTo(ctx, db, 3); err == nil {
		t.Fatal("rollback with two orgs was allowed")
	}
	var n int
	if err := db.QueryRow(`SELECT count(*) FROM orgs`).Scan(&n); err != nil || n != 2 {
		t.Errorf("orgs after the refused rollback: %d (%v)", n, err)
	}
}
