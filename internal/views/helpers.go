package views

import (
	"strings"
	"time"

	"github.com/a-h/templ"
	"github.com/google/uuid"

	"pipeline/internal/activities"
	"pipeline/internal/dates"
	"pipeline/internal/field"
	"pipeline/internal/links"
	"pipeline/internal/money"
	"pipeline/internal/reminders"
)

// Related is the reminders and history shown on a record's page.
type Related struct {
	Ref                        links.Ref
	Reminders                  []reminders.Reminder
	Activities                 []activities.Activity
	MoreReminders, MoreHistory bool
	Today                      dates.Date
	Location                   *time.Location
	Message                    string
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
