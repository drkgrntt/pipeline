package mcp

import (
	"context"
	"strings"

	"github.com/google/uuid"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"pipeline/internal/activities"
	"pipeline/internal/apperr"
	"pipeline/internal/companies"
	"pipeline/internal/contacts"
	"pipeline/internal/dates"
	"pipeline/internal/leads"
	"pipeline/internal/links"
	"pipeline/internal/money"
	"pipeline/internal/reminders"
)

// On updates a field left out is unchanged, and "" clears an optional one.

type companyInput struct {
	ID      string  `json:"id,omitempty" jsonschema:"required to update"`
	Name    *string `json:"name,omitempty"`
	Website *string `json:"website,omitempty"`

	DoNotContact *bool `json:"do_not_contact,omitempty" jsonschema:"true marks it do not contact; only the web app can clear the mark"`
}

type contactInput struct {
	ID        string  `json:"id,omitempty" jsonschema:"required to update"`
	Name      *string `json:"name,omitempty"`
	CompanyID *string `json:"company_id,omitempty"`
	Email     *string `json:"email,omitempty"`
	Phone     *string `json:"phone,omitempty"`

	DoNotContact *bool `json:"do_not_contact,omitempty" jsonschema:"true marks them do not contact; only the web app can clear the mark"`
}

type leadInput struct {
	ID        string  `json:"id,omitempty" jsonschema:"required to update"`
	Title     *string `json:"title,omitempty"`
	CompanyID *string `json:"company_id,omitempty"`
	ContactID *string `json:"contact_id,omitempty"`
	Stage     *string `json:"stage,omitempty" jsonschema:"new, contacted, qualified, proposal, won or lost"`
	Value     *string `json:"value,omitempty" jsonschema:"estimated value in dollars"`
}

type target struct {
	LeadID    string `json:"lead_id,omitempty"`
	ContactID string `json:"contact_id,omitempty"`
	CompanyID string `json:"company_id,omitempty"`
}

func (in target) ref() (r links.Ref, err error) {
	if r.LeadID, err = id("lead_id", in.LeadID); err != nil {
		return r, err
	}
	if r.ContactID, err = id("contact_id", in.ContactID); err != nil {
		return r, err
	}
	if r.CompanyID, err = id("company_id", in.CompanyID); err != nil {
		return r, err
	}
	n := 0
	for _, v := range []uuid.NullUUID{r.LeadID, r.ContactID, r.CompanyID} {
		if v.Valid {
			n++
		}
	}
	if n > 1 {
		return r, apperr.Invalid("Give only one of lead_id, contact_id and company_id.")
	}
	return r, nil
}

type noteInput struct {
	target
	Body string `json:"body"`
}

type noteEdit struct {
	ID   string `json:"id"`
	Body string `json:"body"`
}

type newReminder struct {
	target
	DueOn string `json:"due_on"`
	Note  string `json:"note"`
}

type reminderEdit struct {
	ID    string  `json:"id"`
	DueOn *string `json:"due_on,omitempty"`
	Note  *string `json:"note,omitempty"`
	Done  *bool   `json:"done,omitempty" jsonschema:"true ticks it off, false reopens it"`
}

type created struct {
	ID uuid.UUID `json:"id"`
}

func set(dst *string, v *string) {
	if v != nil {
		*dst = *v
	}
}

func setID(label string, dst *uuid.NullUUID, v *string) (err error) {
	if v != nil {
		*dst, err = id(label, *v)
	}
	return err
}

// mark is the only way these tools touch do_not_contact: they can set it, never
// clear it, so outside text cannot talk a model into unflagging someone. Asking
// to clear a mark is an error, so the model doesn't report it as done.
func mark(v *bool, marked bool) (*bool, error) {
	switch {
	case v != nil && *v:
		return v, nil
	case v != nil && marked:
		return nil, apperr.Invalid("do_not_contact can only be cleared in the web app.")
	}
	return nil, nil
}

func (t tools) createCompany(ctx context.Context, in companyInput) (any, error) {
	var c companies.Input
	set(&c.Name, in.Name)
	set(&c.Website, in.Website)
	var err error
	if c.DoNotContact, err = mark(in.DoNotContact, false); err != nil {
		return nil, err
	}
	v, err := companies.Create(ctx, t.DB, c)
	return created{v}, err
}

func (t tools) updateCompany(ctx context.Context, in companyInput) (any, error) {
	v, err := requiredID("id", in.ID)
	if err != nil {
		return nil, err
	}
	old, err := companies.Get(ctx, t.DB, v)
	if err != nil {
		return nil, err
	}
	c := companies.Input{Name: old.Name, Website: old.Website}
	set(&c.Name, in.Name)
	set(&c.Website, in.Website)
	if c.DoNotContact, err = mark(in.DoNotContact, old.DoNotContact); err != nil {
		return nil, err
	}
	return created{v}, companies.Update(ctx, t.DB, v, c)
}

func (t tools) saveContact(in contactInput, c contacts.Input) (contacts.Input, error) {
	set(&c.Name, in.Name)
	set(&c.Email, in.Email)
	set(&c.Phone, in.Phone)
	err := setID("company_id", &c.CompanyID, in.CompanyID)
	return c, err
}

func (t tools) createContact(ctx context.Context, in contactInput) (any, error) {
	c, err := t.saveContact(in, contacts.Input{})
	if err != nil {
		return nil, err
	}
	if c.DoNotContact, err = mark(in.DoNotContact, false); err != nil {
		return nil, err
	}
	v, err := contacts.Create(ctx, t.DB, c)
	return created{v}, err
}

func (t tools) updateContact(ctx context.Context, in contactInput) (any, error) {
	v, err := requiredID("id", in.ID)
	if err != nil {
		return nil, err
	}
	old, err := contacts.Get(ctx, t.DB, v)
	if err != nil {
		return nil, err
	}
	c, err := t.saveContact(in, contacts.Input{CompanyID: old.CompanyID, Name: old.Name, Email: old.Email, Phone: old.Phone})
	if err != nil {
		return nil, err
	}
	if c.DoNotContact, err = mark(in.DoNotContact, old.DoNotContact); err != nil {
		return nil, err
	}
	return created{v}, contacts.Update(ctx, t.DB, v, c)
}

func mergeLead(in leadInput, l leads.Input) (leads.Input, error) {
	set(&l.Title, in.Title)
	set(&l.Stage, in.Stage)
	if err := setID("company_id", &l.CompanyID, in.CompanyID); err != nil {
		return l, err
	}
	if err := setID("contact_id", &l.ContactID, in.ContactID); err != nil {
		return l, err
	}
	if in.Value == nil {
		return l, nil
	}
	l.ValueCents = nil
	if strings.TrimSpace(*in.Value) != "" {
		cents, err := money.Parse(*in.Value)
		if err != nil {
			return l, apperr.Invalid(`value must be an amount such as "2500.00".`)
		}
		l.ValueCents = &cents
	}
	return l, nil
}

func (t tools) createLead(ctx context.Context, in leadInput) (any, error) {
	l, err := mergeLead(in, leads.Input{})
	if err != nil {
		return nil, err
	}
	v, err := leads.Create(ctx, t.DB, l)
	return created{v}, err
}

func (t tools) updateLead(ctx context.Context, in leadInput) (any, error) {
	v, err := requiredID("id", in.ID)
	if err != nil {
		return nil, err
	}
	old, err := leads.Get(ctx, t.DB, v)
	if err != nil {
		return nil, err
	}
	// Stage stays empty, meaning unchanged, unless the call names one.
	l, err := mergeLead(in, leads.Input{CompanyID: old.CompanyID, ContactID: old.ContactID, Title: old.Title, ValueCents: old.ValueCents})
	if err != nil {
		return nil, err
	}
	return created{v}, leads.Update(ctx, t.DB, v, l)
}

func (t tools) addNote(ctx context.Context, in noteInput) (any, error) {
	ref, err := in.ref()
	if err != nil {
		return nil, err
	}
	v, err := activities.AddNote(ctx, t.DB, ref, in.Body)
	return created{v}, err
}

func (t tools) updateNote(ctx context.Context, in noteEdit) (any, error) {
	v, err := requiredID("id", in.ID)
	if err != nil {
		return nil, err
	}
	return created{v}, activities.UpdateNote(ctx, t.DB, v, in.Body)
}

func (t tools) addReminder(ctx context.Context, in newReminder) (any, error) {
	ref, err := in.ref()
	if err != nil {
		return nil, err
	}
	due, err := day("due_on", in.DueOn, dates.Date{})
	if err != nil {
		return nil, err
	}
	v, err := reminders.Create(ctx, t.DB, reminders.Input{Ref: ref, DueOn: due, Note: in.Note})
	return created{v}, err
}

func (t tools) updateReminder(ctx context.Context, in reminderEdit) (any, error) {
	v, err := requiredID("id", in.ID)
	if err != nil {
		return nil, err
	}
	old, err := reminders.Get(ctx, t.DB, v)
	if err != nil {
		return nil, err
	}
	if in.DueOn != nil || in.Note != nil {
		r := reminders.Input{DueOn: old.DueOn, Note: old.Note}
		set(&r.Note, in.Note)
		if in.DueOn != nil {
			if r.DueOn, err = day("due_on", *in.DueOn, dates.Date{}); err != nil {
				return nil, err
			}
		}
		if err := reminders.Update(ctx, t.DB, v, r); err != nil {
			return nil, err
		}
	}
	if in.Done != nil {
		if err := reminders.SetDone(ctx, t.DB, v, *in.Done, t.Now()); err != nil {
			return nil, err
		}
	}
	return created{v}, nil
}

func (t tools) addWriteTools(s *sdk.Server) {
	add(s, "create_company", "Add a company.", false, t.createCompany)
	add(s, "update_company", "Change a company.", false, t.updateCompany)
	add(s, "create_contact", "Add a person, with or without a company.", false, t.createContact)
	add(s, "update_contact", "Change a contact.", false, t.updateContact)
	add(s, "create_lead", "Add a lead. It needs a company or a contact.", false, t.createLead)
	add(s, "update_lead", "Change a lead, including moving it to another stage.", false, t.updateLead)
	add(s, "add_note", "Log a note on one lead, contact or company.", false, t.addNote)
	add(s, "update_note", "Rewrite a hand-written note.", false, t.updateNote)
	add(s, "add_reminder", "Add a follow-up reminder, optionally about one lead, contact or company.", false, t.addReminder)
	add(s, "update_reminder", "Change, finish or reopen a reminder.", false, t.updateReminder)
}
