// Package links is what a note or reminder is attached to.
package links

import "github.com/google/uuid"

// Ref names at most one record. The zero value is attached to nothing.
type Ref struct {
	LeadID, ContactID, CompanyID uuid.NullUUID
}

// ID wraps a known id.
func ID(id uuid.UUID) uuid.NullUUID { return uuid.NullUUID{UUID: id, Valid: true} }

// Lead, Contact and Company make a Ref to one record.
func Lead(id uuid.UUID) Ref    { return Ref{LeadID: ID(id)} }
func Contact(id uuid.UUID) Ref { return Ref{ContactID: ID(id)} }
func Company(id uuid.UUID) Ref { return Ref{CompanyID: ID(id)} }

// Path is the record's page, or "" for none.
func (r Ref) Path() string {
	switch {
	case r.LeadID.Valid:
		return "/leads/" + r.LeadID.UUID.String()
	case r.ContactID.Valid:
		return "/contacts/" + r.ContactID.UUID.String()
	case r.CompanyID.Valid:
		return "/companies/" + r.CompanyID.UUID.String()
	}
	return ""
}

// Where is SQL matching rows of table t that belong to the record or to
// anything under it: a company includes its contacts and leads, a contact its
// leads. Every match stays inside the org, so the zero Ref means every row of
// the org, never of the database. The returned args start at $1 (the org); the
// record's id, when there is one, is $2.
func (r Ref) Where(org uuid.UUID) (string, []any) {
	switch {
	case r.LeadID.Valid:
		return `t.org_id = $1 AND t.lead_id = $2`, []any{org, r.LeadID.UUID}
	case r.ContactID.Valid:
		return `t.org_id = $1 AND (t.contact_id = $2
			OR t.lead_id IN (SELECT id FROM leads WHERE org_id = $1 AND contact_id = $2))`, []any{org, r.ContactID.UUID}
	case r.CompanyID.Valid:
		return `t.org_id = $1 AND (t.company_id = $2
			OR t.contact_id IN (SELECT id FROM contacts WHERE org_id = $1 AND company_id = $2)
			OR t.lead_id IN (SELECT id FROM leads WHERE org_id = $1 AND (company_id = $2
				OR contact_id IN (SELECT id FROM contacts WHERE org_id = $1 AND company_id = $2))))`, []any{org, r.CompanyID.UUID}
	}
	return `t.org_id = $1`, []any{org}
}
