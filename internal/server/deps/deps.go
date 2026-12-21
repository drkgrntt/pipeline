// Package deps is what controllers are handed.
package deps

import (
	"database/sql"
	"time"

	"pipeline/internal/auth"
	"pipeline/internal/dates"
)

// Deps is shared by every controller. Use Now instead of time.Now so tests can
// control the clock.
type Deps struct {
	DB            *sql.DB
	Auth          *auth.Service
	Now           func() time.Time
	Location      *time.Location // decides what "today" means
	SecureCookies bool
}

// Today is the current date where the user is.
func (d Deps) Today() dates.Date { return dates.Today(d.Now(), d.Location) }

// New wires the standard dependencies with the real clock.
func New(db *sql.DB, secureCookies bool, loc *time.Location) Deps {
	return Deps{DB: db, Auth: auth.New(db), Now: time.Now, Location: loc, SecureCookies: secureCookies}
}
