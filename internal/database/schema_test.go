package database_test

import (
	"testing"

	"pipeline/internal/testutil"
)

func TestSchemaRejectsBadRows(t *testing.T) {
	db := testutil.NewDB(t)
	for name, q := range map[string]string{
		"lead with nobody":     `INSERT INTO leads (title) VALUES ('x')`,
		"unknown stage":        `WITH c AS (INSERT INTO companies (name) VALUES ('c') RETURNING id) INSERT INTO leads (company_id, title, stage) SELECT id, 'x', 'maybe' FROM c`,
		"negative value":       `WITH c AS (INSERT INTO companies (name) VALUES ('c') RETURNING id) INSERT INTO leads (company_id, title, value_cents) SELECT id, 'x', -1 FROM c`,
		"activity with nobody": `INSERT INTO activities (kind, body) VALUES ('note', 'x')`,
		"blank company name":   `INSERT INTO companies (name) VALUES ('')`,
	} {
		if _, err := db.Exec(q); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}
