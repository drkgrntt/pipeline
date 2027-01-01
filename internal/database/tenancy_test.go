package database_test

import (
	"database/sql"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"

	"pipeline/internal/testutil"
)

// Every table is owned by an org or is on the short global list. There is no
// third kind. A new table must be added to one of these lists on purpose.
var (
	ownedTables  = []string{"companies", "contacts", "leads", "reminders", "activities", "api_tokens", "sessions", "invites", "oauth_grants", "oauth_tokens", "usage_counts"}
	globalTables = []string{"users", "orgs", "memberships", "goose_db_version", "oauth_clients"}
)

var firstIndexColumn = regexp.MustCompile(`USING \w+ \(([^,)]+)`)

// tenancyProblems lists every way the schema breaks the tenancy rules.
func tenancyProblems(db *sql.DB, owned, global []string) ([]string, error) {
	var problems []string

	rows, err := db.Query(`SELECT table_name FROM information_schema.tables
		WHERE table_schema = 'public' AND table_type = 'BASE TABLE' ORDER BY 1`)
	if err != nil {
		return nil, err
	}
	var tables []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		tables = append(tables, name)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()

	for _, name := range tables {
		if !slices.Contains(owned, name) && !slices.Contains(global, name) {
			problems = append(problems, fmt.Sprintf("table %s is neither owned nor global", name))
		}
	}
	for _, name := range append(slices.Clone(owned), "orgs", "memberships") {
		if !slices.Contains(tables, name) {
			problems = append(problems, fmt.Sprintf("table %s does not exist", name))
		}
	}

	for _, name := range owned {
		var typ, nullable string
		err := db.QueryRow(`SELECT data_type, is_nullable FROM information_schema.columns
			WHERE table_schema = 'public' AND table_name = $1 AND column_name = 'org_id'`, name).Scan(&typ, &nullable)
		switch {
		case err == sql.ErrNoRows:
			problems = append(problems, fmt.Sprintf("%s has no org_id", name))
		case err != nil:
			return nil, err
		case typ != "uuid" || nullable != "NO":
			problems = append(problems, fmt.Sprintf("%s.org_id is %s, nullable=%s; want uuid NOT NULL", name, typ, nullable))
		}
	}

	idx, err := db.Query(`SELECT c.relname, ic.relname, pg_get_indexdef(i.indexrelid)
		FROM pg_index i
		JOIN pg_class c ON c.oid = i.indrelid
		JOIN pg_class ic ON ic.oid = i.indexrelid
		JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname = 'public' AND i.indisunique AND NOT i.indisprimary ORDER BY 1, 2`)
	if err != nil {
		return nil, err
	}
	defer idx.Close()
	for idx.Next() {
		var table, index, def string
		if err := idx.Scan(&table, &index, &def); err != nil {
			return nil, err
		}
		if !slices.Contains(owned, table) {
			continue
		}
		m := firstIndexColumn.FindStringSubmatch(def)
		first := ""
		if m != nil {
			first = strings.TrimSpace(m[1])
		}
		// A secret is looked up before the org is known (the secret decides
		// the org), so a unique index on a token hash alone is allowed.
		if first == "org_id" || strings.HasSuffix(def, "(token_hash)") {
			continue
		}
		problems = append(problems, fmt.Sprintf("unique index %s on %s does not start with org_id: %s", index, table, def))
	}
	return problems, idx.Err()
}

func TestEveryTableIsOwnedByAnOrgOrIsGlobal(t *testing.T) {
	db := testutil.NewDB(t)
	problems, err := tenancyProblems(db, ownedTables, globalTables)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range problems {
		t.Error(p)
	}
}

// The check above must be able to fail, or it protects nothing.
func TestTenancyCheckCanFail(t *testing.T) {
	db := testutil.NewDB(t)
	for _, q := range []string{
		`CREATE TABLE stray (id uuid PRIMARY KEY)`,
		`CREATE TABLE sloppy (id uuid PRIMARY KEY, org_id uuid, name text UNIQUE)`,
		`CREATE TABLE tidy (id uuid PRIMARY KEY, org_id uuid NOT NULL, name text, UNIQUE (org_id, name))`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	problems, err := tenancyProblems(db, []string{"sloppy", "tidy", "missing"}, append(slices.Clone(globalTables), "companies", "contacts", "leads", "reminders", "activities", "api_tokens", "sessions", "invites", "oauth_grants", "oauth_tokens"))
	if err != nil {
		t.Fatal(err)
	}
	all := strings.Join(problems, "\n")
	for _, want := range []string{
		"table stray is neither owned nor global",
		"sloppy.org_id is uuid, nullable=YES",
		"unique index sloppy_name_key on sloppy does not start with org_id",
		"table missing does not exist",
		"missing has no org_id",
	} {
		if !strings.Contains(all, want) {
			t.Errorf("missing problem %q in:\n%s", want, all)
		}
	}
	if strings.Contains(all, "tidy") {
		t.Errorf("a correct table was flagged:\n%s", all)
	}
}

func TestMembershipsAreOneRolePerUserPerOrg(t *testing.T) {
	db := testutil.NewDB(t)
	var org, user string
	if err := db.QueryRow(`INSERT INTO orgs (name) VALUES ('Test Org') RETURNING id`).Scan(&org); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`INSERT INTO users (email, password_hash) VALUES ('m@example.test', 'x') RETURNING id`).Scan(&user); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO memberships (user_id, org_id, role) VALUES ($1, $2, 'owner')`, user, org); err != nil {
		t.Fatalf("a valid membership was refused: %v", err)
	}
	for name, q := range map[string]string{
		"same user and org twice": `INSERT INTO memberships (user_id, org_id, role) VALUES ($1, $2, 'member')`,
	} {
		if _, err := db.Exec(q, user, org); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	var other string
	if err := db.QueryRow(`INSERT INTO orgs (name) VALUES ('Second Org') RETURNING id`).Scan(&other); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO memberships (user_id, org_id, role) VALUES ($1, $2, 'boss')`, user, other); err == nil {
		t.Error("an unknown role was accepted")
	}
	// Many orgs per user is allowed.
	if _, err := db.Exec(`INSERT INTO memberships (user_id, org_id, role) VALUES ($1, $2, 'member')`, user, other); err != nil {
		t.Errorf("a user in two orgs was refused: %v", err)
	}
}
