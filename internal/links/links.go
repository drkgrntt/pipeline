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
// leads. It takes the returned args as $1. The zero Ref matches every row.
func (r Ref) Where() (string, []any) {
	switch {
	case r.LeadID.Valid:
		return `t.lead_id = $1`, []any{r.LeadID.UUID}
	case r.ContactID.Valid:
		return `(t.contact_id = $1 OR t.lead_id IN (SELECT id FROM leads WHERE contact_id = $1))`, []any{r.ContactID.UUID}
	case r.CompanyID.Valid:
		return `(t.company_id = $1
			OR t.contact_id IN (SELECT id FROM contacts WHERE company_id = $1)
			OR t.lead_id IN (SELECT id FROM leads WHERE company_id = $1
				OR contact_id IN (SELECT id FROM contacts WHERE company_id = $1)))`, []any{r.CompanyID.UUID}
	}
	return `true`, nil
}
