package views

import (
	"strconv"
	"strings"
	"time"

	"github.com/a-h/templ"
	"github.com/google/uuid"

	"pipeline/internal/activities"
	"pipeline/internal/dates"
	"pipeline/internal/field"
	"pipeline/internal/leads"
	"pipeline/internal/links"
	"pipeline/internal/money"
	"pipeline/internal/reminders"
)

func flag(on bool) string {
	if on {
		return "1"
	}
	return "0"
}

// markedLine says who marked a record do not contact, and when.
func markedLine(by string, at time.Time, loc *time.Location) string {
	if by != "" {
		by = " by " + by
	}
	return "Marked" + by + " on " + at.In(loc).Format("2006-01-02") + "."
}

// Related is the reminders and history shown on a record's page.
type Related struct {
	Ref                        links.Ref
	Reminders                  []reminders.Reminder
	Activities                 []activities.Activity
	MoreReminders, MoreHistory bool
	Today                      dates.Date
	Location                   *time.Location
	Message                    string
	People                     []field.Option // who a reminder can go to
	Me                         string         // the signed-in person's id
}

func path(kind string, id uuid.UUID) string { return "/" + kind + "/" + id.String() }

func link(kind string, id uuid.UUID) templ.SafeURL { return templ.SafeURL(path(kind, id)) }

// refField is the hidden input that attaches a new note or reminder.
func refField(r links.Ref) (name, value string) {
	switch {
	case r.LeadID.Valid:
		return "lead_id", r.LeadID.UUID.String()
	case r.ContactID.Valid:
		return "contact_id", r.ContactID.UUID.String()
	case r.CompanyID.Valid:
		return "company_id", r.CompanyID.UUID.String()
	}
	return "", ""
}

// editReminder remembers which list the edit link was on, so saving returns
// there. A record's page is the default and needs no mark.
func editReminder(id uuid.UUID, from string) templ.SafeURL {
	p := path("reminders", id) + "/edit"
	if from == "home" || from == "reminders" {
		p += "?from=" + from
	}
	return templ.SafeURL(p)
}

// creating reports whether a form posts to a list ("/leads"), which makes a new
// record, rather than to one record ("/leads/{id}").
func creating(action string) bool {
	p, _, _ := strings.Cut(action, "?")
	return strings.Count(p, "/") == 1
}

// mainField is the attributes of a form's first field, focused on a new record.
func mainField(action string) templ.Attributes {
	return templ.Attributes{"required": true, "maxlength": "200", "autocomplete": "off", "autofocus": creating(action)}
}

// kept is a list filter a search must not drop.
type kept struct{ name, value string }

func keepArchived(archived bool) []kept {
	if archived {
		return []kept{{"archived", "1"}}
	}
	return nil
}

func keepLeadFilters(stage string, archived, stale, byIdle bool) []kept {
	out := keepArchived(archived)
	if stage != "" {
		out = append(out, kept{"stage", stage})
	}
	if stale {
		out = append(out, kept{"stale", "1"})
	}
	if byIdle {
		out = append(out, kept{"sort", leads.SortIdle})
	}
	return out
}

func dollars(cents *int64) string {
	if cents == nil {
		return ""
	}
	return "$" + money.Format(*cents)
}

func title(s string) string {
	if s == "" {
		return ""
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func isWeb(url string) bool {
	return strings.HasPrefix(url, "http://") || strings.HasPrefix(url, "https://")
}

func selected(id uuid.NullUUID, o field.Option) bool { return id.Valid && id.UUID == o.ID }

// stageClass dims an empty stage and sets the closed ones apart.
func stageClass(t leads.StageTotal) string {
	var c []string
	if t.Count == 0 {
		c = append(c, "stage-empty")
	}
	if !leads.Open(t.Stage) {
		c = append(c, "stage-closed")
	}
	return strings.Join(c, " ")
}

// openSummary adds up the stages still in play.
func openSummary(totals []leads.StageTotal) string {
	var n int
	var cents int64
	for _, t := range totals {
		if leads.Open(t.Stage) {
			n += t.Count
			cents += t.ValueCents
		}
	}
	return "$" + money.Format(cents) + " open across " + plural(n, "lead")
}

// sumOf says how many leads a list holds and what they add up to.
func sumOf(list []leads.Lead) string {
	var cents int64
	for _, l := range list {
		if l.ValueCents != nil {
			cents += *l.ValueCents
		}
	}
	return plural(len(list), "lead") + ", $" + money.Format(cents)
}

func plural(n int, word string) string {
	if n != 1 {
		word += "s"
	}
	return strconv.Itoa(n) + " " + word
}
