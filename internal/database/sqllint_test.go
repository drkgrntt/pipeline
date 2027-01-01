package database_test

import (
	"testing"

	"github.com/drkgrntt/appkit/sqllint"
)

// Rule 2 of the tenancy rules: every SQL statement that touches an owned table
// filters or inserts org_id. The scan itself is appkit's sqllint; this file says
// what this app owns.

var rules = sqllint.Rules{
	Tables:         []string{"companies", "contacts", "leads", "reminders", "activities", "api_tokens", "sessions", "invites", "oauth_grants", "oauth_tokens", "usage_counts"},
	DynamicAllowed: []string{"internal/field/"},
}

func dynamicProblem(path, sql string) string { return rules.DynamicProblem(path, sql) }

func sqlProblem(sql string) string { return rules.Problem(sql) }

func TestEverySQLStatementFiltersByOrg(t *testing.T) {
	rules.Scan(t, 28, "../../internal", "../../cmd")
}

// The lint must be able to fail, or it protects nothing.
func TestSQLLintCanFail(t *testing.T) {
	bad := map[string]string{
		"unfiltered read":      `SELECT id FROM companies WHERE id = $1`,
		"unfiltered update":    `UPDATE leads SET stage = $2 WHERE id = $1`,
		"unfiltered delete":    `DELETE FROM reminders WHERE id = $1`,
		"insert without org":   `INSERT INTO contacts (name, email) VALUES ($1, $2)`,
		"join missing a side":  `SELECT l.id FROM leads l JOIN companies c ON c.id = l.company_id WHERE l.org_id = $1`,
		"one of three subsels": `t.lead_id IN (SELECT id FROM leads WHERE org_id = $2) OR t.contact_id IN (SELECT id FROM contacts WHERE company_id = $1)`,
		"org only selected":    `SELECT org_id, id FROM companies WHERE id = $1`,
	}
	for name, q := range bad {
		if sqlProblem(q) == "" {
			t.Errorf("%s was not flagged: %s", name, q)
		}
	}
	good := map[string]string{
		"filtered read":   `SELECT id FROM companies WHERE id = $1 AND org_id = $2`,
		"insert with org": `INSERT INTO contacts (org_id, name) VALUES ($1, $2)`,
		"join both sides": `SELECT l.id FROM leads l JOIN companies c ON c.id = l.company_id AND c.org_id = l.org_id WHERE l.org_id = $1`,
		"by secret":       `SELECT user_id FROM sessions WHERE token_hash = $1`,
		"other table":     `SELECT id FROM users WHERE email = $1`,
	}
	for _, q := range []string{"DELETE FROM ", "UPDATE ", "SELECT id FROM "} {
		if dynamicProblem("../../internal/leads/x.go", q) == "" {
			t.Errorf("a run-time table name %q outside internal/field was not flagged", q)
		}
	}
	if dynamicProblem("../../internal/leads/x.go", "FOR UPDATE") != "" || dynamicProblem("../../x.go", "from") != "" {
		t.Error("ordinary text was flagged")
	}
	if dynamicProblem("../../internal/field/field.go", "DELETE FROM ") != "" {
		t.Error("the shared helper was flagged")
	}
	for name, q := range good {
		if why := sqlProblem(q); why != "" {
			t.Errorf("%s was flagged: %s (%s)", name, why, q)
		}
	}
}
