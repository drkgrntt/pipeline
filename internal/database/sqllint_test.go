package database_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// Rule 2 of the tenancy rules: every SQL statement that touches an owned table
// filters or inserts org_id. This scans the SQL string literals in the Go code.
// It cannot see SQL built from pieces at run time, so a statement assembled
// that way needs its own cross-tenant test.

var (
	ownedRef = regexp.MustCompile(`(?is)\b(FROM|JOIN|UPDATE|INTO)\s+(companies|contacts|leads|reminders|activities|api_tokens|sessions)\b`)
	// insertCols matches the column list of an INSERT, to check org_id is in it.
	insertCols = regexp.MustCompile(`(?is)\bINSERT\s+INTO\s+(companies|contacts|leads|reminders|activities|api_tokens|sessions)\s*\(([^)]*)\)`)
	orgFilter  = regexp.MustCompile(`(?i)\borg_id\s*=`)
	// A row found by its secret hash decides the org, so it cannot be filtered
	// by an org it does not know yet.
	bySecret = regexp.MustCompile(`(?is)\bWHERE\b[^;]*\b(previous_)?token_hash\s*=\s*\$`)
)

// A literal that ends in a keyword has its table name added at run time, which
// the checks below cannot see. Only the shared archive and delete helpers do
// that, and their routes have cross-tenant tests.
var dynamicTable = regexp.MustCompile(`(?is)(^\s*(SELECT|DELETE|INSERT)\b.*\b(FROM|JOIN|INTO)\s*$)|(^\s*UPDATE\s*$)`)

// dynamicProblem flags run-time table names outside the allowed package.
func dynamicProblem(path, sql string) string {
	if dynamicTable.MatchString(sql) && !strings.Contains(filepath.ToSlash(path), "internal/field/") {
		return "builds a table name at run time; scope it by org and add a cross-tenant test"
	}
	return ""
}

// sqlProblem explains why one literal breaks the rule, or returns "".
func sqlProblem(sql string) string {
	refs := ownedRef.FindAllStringSubmatch(sql, -1)
	if len(refs) == 0 {
		return ""
	}
	var reads int
	for _, r := range refs {
		if !strings.EqualFold(r[1], "INTO") {
			reads++
		}
	}
	for _, m := range insertCols.FindAllStringSubmatch(sql, -1) {
		if !regexp.MustCompile(`(?i)\borg_id\b`).MatchString(m[2]) {
			return "INSERT into " + m[1] + " does not set org_id"
		}
	}
	if reads == 0 || bySecret.MatchString(sql) {
		return ""
	}
	if got := len(orgFilter.FindAllString(sql, -1)); got < reads {
		return "reads or changes an owned table " + plural(reads) + " but filters org_id " + plural(got)
	}
	return ""
}

func plural(n int) string { return strconv.Itoa(n) + " time(s)" }

func TestEverySQLStatementFiltersByOrg(t *testing.T) {
	var checked int
	fset := token.NewFileSet()
	for _, root := range []string{"../../internal", "../../cmd"} {
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return err
			}
			file, err := parser.ParseFile(fset, path, nil, 0)
			if err != nil {
				return err
			}
			ast.Inspect(file, func(n ast.Node) bool {
				lit, ok := n.(*ast.BasicLit)
				if !ok || lit.Kind != token.STRING {
					return true
				}
				sql, err := strconv.Unquote(lit.Value)
				if err != nil {
					return true
				}
				if why := dynamicProblem(path, sql); why != "" {
					t.Errorf("%s: %s:\n%s", fset.Position(lit.Pos()), why, strings.TrimSpace(sql))
				}
				if !ownedRef.MatchString(sql) {
					return true
				}
				checked++
				if why := sqlProblem(sql); why != "" {
					t.Errorf("%s: %s:\n%s", fset.Position(lit.Pos()), why, strings.TrimSpace(sql))
				}
				return true
			})
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	// A scan that finds almost nothing is broken, not clean.
	if checked < 30 {
		t.Errorf("only %d SQL statements on owned tables were found", checked)
	}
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
