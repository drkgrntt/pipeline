package mcp

import (
	"context"

	"github.com/drkgrntt/appkit/usage"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"pipeline/internal/activities"
	"pipeline/internal/companies"
	"pipeline/internal/contacts"
	"pipeline/internal/dates"
	"pipeline/internal/leads"
	"pipeline/internal/links"
	"pipeline/internal/money"
	"pipeline/internal/reminders"
)

type leadView struct {
	leads.Lead
	Value string `json:"value,omitempty"`
	Stale bool   `json:"stale,omitempty"`
}

func viewLeads(in []leads.Lead) []leadView {
	out := make([]leadView, len(in))
	for i, l := range in {
		out[i] = leadView{Lead: l, Stale: l.Stale()}
		if l.ValueCents != nil {
			out[i].Value = money.Format(*l.ValueCents)
		}
	}
	return out
}

type reminderView struct {
	ID      string `json:"id"`
	DueOn   string `json:"due_on"`
	Note    string `json:"note"`
	Done    bool   `json:"done"`
	Subject string `json:"about,omitempty"`
	Path    string `json:"record,omitempty"`

	DoNotContact bool `json:"do_not_contact,omitempty"`

	Assignee string `json:"assignee,omitempty"`
	By       string `json:"by,omitempty"`
}

func viewReminders(in []reminders.Reminder) []reminderView {
	out := make([]reminderView, len(in))
	for i, r := range in {
		out[i] = reminderView{r.ID.String(), r.DueOn.String(), r.Note, r.DoneAt != nil, r.Subject, r.Ref.Path(), r.DoNotContact, r.Assignee, r.Author}
	}
	return out
}

type noteView struct {
	ID      string `json:"id"`
	At      string `json:"at"`
	Kind    string `json:"kind"`
	Body    string `json:"body"`
	Subject string `json:"about,omitempty"`
	Path    string `json:"record,omitempty"`
	By      string `json:"by,omitempty"`
}

func (t tools) viewNotes(in []activities.Activity) []noteView {
	out := make([]noteView, len(in))
	for i, a := range in {
		out[i] = noteView{a.ID.String(), a.CreatedAt.In(t.Location).Format("2006-01-02 15:04"),
			a.Kind, a.Body, a.Subject, a.Ref.Path(), a.Author}
	}
	return out
}

type searchInput struct {
	Query string `json:"query,omitempty" jsonschema:"part of a name, email, lead title or note, or a phone number (7 or more digits); blank lists everything"`
}

type leadSearch struct {
	Query string `json:"query,omitempty" jsonschema:"part of the title, company or contact name"`
	Stage string `json:"stage,omitempty" jsonschema:"new, contacted, qualified, proposal, won or lost; blank for all"`
	Stale bool   `json:"stale,omitempty" jsonschema:"true lists only open leads with no note, stage change or edit for 14 days or more, longest idle first"`
	Limit int    `json:"limit,omitempty" jsonschema:"most leads to return, up to 50"`
}

type reminderSearch struct {
	Done      bool   `json:"done,omitempty" jsonschema:"true lists finished reminders instead of open ones"`
	DueBefore string `json:"due_before,omitempty" jsonschema:"only reminders due on or before this date"`
}

type recordRef struct {
	ID string `json:"id"`
}

func (t tools) search(ctx context.Context, in searchInput) (any, error) {
	orgs, moreOrgs, err := companies.List(ctx, t.DB, in.Query)
	if err != nil {
		return nil, err
	}
	people, morePeople, err := contacts.List(ctx, t.DB, contacts.Filter{Query: in.Query})
	if err != nil {
		return nil, err
	}
	work, moreWork, err := leads.List(ctx, t.DB, leads.Filter{Query: in.Query})
	if err != nil {
		return nil, err
	}
	notes, moreNotes, err := activities.SearchNotes(ctx, t.DB, in.Query)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"companies": limit(orgs, moreOrgs),
		"contacts":  limit(people, morePeople),
		"leads":     limit(viewLeads(work), moreWork),
		"notes":     limit(t.viewNotes(notes), moreNotes),
	}, nil
}

func (t tools) listLeads(ctx context.Context, in leadSearch) (any, error) {
	work, more, err := leads.List(ctx, t.DB, leads.Filter{Query: in.Query, Stage: in.Stage, StaleOnly: in.Stale})
	if err != nil {
		return nil, err
	}
	if in.Limit > 0 && in.Limit < len(work) {
		work, more = work[:in.Limit], true
	}
	return limit(viewLeads(work), more), nil
}

func (t tools) listReminders(ctx context.Context, in reminderSearch) (any, error) {
	before, err := day("due_before", in.DueBefore, dates.Date{})
	if err != nil {
		return nil, err
	}
	all, more, err := reminders.List(ctx, t.DB, links.Ref{}, in.Done)
	if err != nil {
		return nil, err
	}
	if !before.IsZero() {
		kept := all[:0]
		for _, r := range all {
			if !r.DueOn.After(before) {
				kept = append(kept, r)
			}
		}
		all = kept
	}
	return limit(viewReminders(all), more), nil
}

// history adds a record's open reminders and timeline to out.
func (t tools) history(ctx context.Context, ref links.Ref, out map[string]any) (any, error) {
	due, moreDue, err := reminders.List(ctx, t.DB, ref, false)
	if err != nil {
		return nil, err
	}
	log, moreLog, err := activities.Timeline(ctx, t.DB, ref)
	if err != nil {
		return nil, err
	}
	out["open_reminders"] = limit(viewReminders(due), moreDue)
	out["activity"] = limit(t.viewNotes(log), moreLog)
	return out, nil
}

func (t tools) getCompany(ctx context.Context, in recordRef) (any, error) {
	v, err := requiredID("id", in.ID)
	if err != nil {
		return nil, err
	}
	company, err := companies.Get(ctx, t.DB, v)
	if err != nil {
		return nil, err
	}
	people, morePeople, err := contacts.List(ctx, t.DB, contacts.Filter{CompanyID: links.ID(v)})
	if err != nil {
		return nil, err
	}
	work, moreWork, err := leads.List(ctx, t.DB, leads.Filter{CompanyID: links.ID(v)})
	if err != nil {
		return nil, err
	}
	return t.history(ctx, links.Company(v), map[string]any{
		"company": company, "contacts": limit(people, morePeople), "leads": limit(viewLeads(work), moreWork),
	})
}

func (t tools) getContact(ctx context.Context, in recordRef) (any, error) {
	v, err := requiredID("id", in.ID)
	if err != nil {
		return nil, err
	}
	person, err := contacts.Get(ctx, t.DB, v)
	if err != nil {
		return nil, err
	}
	work, more, err := leads.List(ctx, t.DB, leads.Filter{ContactID: links.ID(v)})
	if err != nil {
		return nil, err
	}
	return t.history(ctx, links.Contact(v), map[string]any{"contact": person, "leads": limit(viewLeads(work), more)})
}

func (t tools) getLead(ctx context.Context, in recordRef) (any, error) {
	v, err := requiredID("id", in.ID)
	if err != nil {
		return nil, err
	}
	lead, err := leads.Get(ctx, t.DB, v)
	if err != nil {
		return nil, err
	}
	return t.history(ctx, links.Lead(v), map[string]any{"lead": viewLeads([]leads.Lead{lead})[0]})
}

type usageInput struct {
	Days  int  `json:"days,omitempty"`
	ByDay bool `json:"by_day,omitempty"`
}

func (t tools) addReadTools(s *sdk.Server) {
	add(s, "usage_report", "How often each signed-in page (by route pattern) and tool was used over the last days (default 30, at most 365; by_day splits them by UTC day). Owners only: your org's, by member.", true,
		func(ctx context.Context, in usageInput) (any, error) { return usage.Read(ctx, in.Days, in.ByDay) })
	add(s, "search", "Find companies, contacts, leads and notes, with their ids.", true, t.search)
	add(s, "list_leads", "The pipeline: leads by stage, most recently changed first. Each has days_idle since its last note, stage change or edit; stale=true lists open leads idle 14+ days, longest first.", true, t.listLeads)
	add(s, "list_reminders", "Follow-up reminders, soonest first.", true, t.listReminders)
	add(s, "get_company", "One company with its contacts, leads, reminders and history.", true, t.getCompany)
	add(s, "get_contact", "One contact with their leads, reminders and history.", true, t.getContact)
	add(s, "get_lead", "One lead with its reminders and history.", true, t.getLead)
}
