// Package deps is what controllers are handed.
package deps

import (
	"database/sql"
	"github.com/drkgrntt/appkit/account"
	"github.com/drkgrntt/appkit/mail"
	"github.com/drkgrntt/appkit/oauth"
	"github.com/drkgrntt/appkit/usage"
	"github.com/google/uuid"
	"log/slog"
	"time"

	"github.com/drkgrntt/appkit/httpx"

	"pipeline/internal/auth"
	"pipeline/internal/desk"
)

// Deps is shared by every controller. Use Now instead of time.Now so tests can
// control the clock.
type Deps struct {
	DB   *sql.DB
	Auth *auth.Service
	Now  func() time.Time
	// Location is the configured zone: what MCP and jobs use, and the fallback
	// for a browser that sends none. Web handlers use Zone and Today.
	Location      *time.Location
	SecureCookies bool
	// AccessFormURL is the request-access form's URL. Empty means the page is off.
	AccessFormURL string
	// TurnstileSiteKey is the public key of the human check on that form. "" leaves
	// the check off, which the forms service refuses if it requires one.
	TurnstileSiteKey string
	Desk             *desk.Link // nil hides the Feedback link
	// Tasks sends account email after the response has gone.
	Tasks *account.Tasks
	// OAuth keeps the connections made by signing in from an MCP client.
	OAuth   oauth.Store
	Mail    mail.Sender // nil when email is off
	BaseURL string      // for links in email
	// Usage counts which pages and MCP tools are used. main closes it.
	Usage *usage.Recorder
}

// connections is sign-in for MCP clients. The demo account and org never
// connect one.
var connections = oauth.New(oauth.Options{
	Name: "pipeline", Orgs: true,
	BlockedUsers: []uuid.UUID{auth.DemoUserID, auth.DemoColleagueID},
	BlockedOrgs:  []uuid.UUID{auth.DemoOrgID},
})

// New wires the standard dependencies with the real clock.
func New(db *sql.DB, secureCookies bool, loc *time.Location) Deps {
	return Deps{DB: db, OAuth: connections, Usage: usage.New(db, usage.Options{Orgs: true}), Tasks: account.NewTasks(), Mail: mail.FromEnv(), Auth: auth.New(db), Now: time.Now, Location: loc, SecureCookies: secureCookies, Desk: desk.FromEnv()}
}

// ParseAccessFormURL returns raw if it is an absolute https URL. Anything else
// is logged and treated as unset, so a typo turns the page off instead of
// breaking it. The value itself is never logged.
func ParseAccessFormURL(raw string) string {
	if raw == "" {
		return ""
	}
	if !httpx.ValidFormURL(raw) {
		slog.Warn("ACCESS_FORM_URL is not an absolute https URL; request-access is off")
		return ""
	}
	return raw
}

// AccessFormOrigin is the scheme and host of a form URL that ParseAccessFormURL
// accepted. It is what the request-access page allows form posts to.
func AccessFormOrigin(formURL string) string {
	return httpx.FormOrigin(formURL)
}
