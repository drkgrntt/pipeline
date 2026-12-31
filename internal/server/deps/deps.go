// Package deps is what controllers are handed.
package deps

import (
	"database/sql"
	"log/slog"
	"net/url"
	"strings"
	"time"

	"pipeline/internal/auth"
	"pipeline/internal/dates"
	"pipeline/internal/desk"
)

// Deps is shared by every controller. Use Now instead of time.Now so tests can
// control the clock.
type Deps struct {
	DB            *sql.DB
	Auth          *auth.Service
	Now           func() time.Time
	Location      *time.Location // decides what "today" means
	SecureCookies bool
	// AccessFormURL is the request-access form's URL. Empty means the page is off.
	AccessFormURL string
	// TurnstileSiteKey is the public key of the human check on that form. "" leaves
	// the check off, which the forms service refuses if it requires one.
	TurnstileSiteKey string
	Desk             *desk.Link // nil hides the Feedback link
}

// Today is the current date where the user is.
func (d Deps) Today() dates.Date { return dates.Today(d.Now(), d.Location) }

// New wires the standard dependencies with the real clock.
func New(db *sql.DB, secureCookies bool, loc *time.Location) Deps {
	return Deps{DB: db, Auth: auth.New(db), Now: time.Now, Location: loc, SecureCookies: secureCookies, Desk: desk.FromEnv()}
}

// ParseAccessFormURL returns raw if it is an absolute https URL. Anything else
// is logged and treated as unset, so a typo turns the page off instead of
// breaking it. The value itself is never logged.
func ParseAccessFormURL(raw string) string {
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	// A quote, comma or semicolon in the host would add a directive to the CSP.
	if err != nil || u.Scheme != "https" || u.Host == "" || strings.ContainsAny(u.Host, "'\";,") {
		slog.Warn("ACCESS_FORM_URL is not an absolute https URL; request-access is off")
		return ""
	}
	return raw
}

// AccessFormOrigin is the scheme and host of a form URL that ParseAccessFormURL
// accepted. It is what the request-access page allows form posts to.
func AccessFormOrigin(formURL string) string {
	u, err := url.Parse(formURL)
	if err != nil {
		return ""
	}
	return u.Scheme + "://" + u.Host
}
