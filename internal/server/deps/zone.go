package deps

import (
	"time"

	"github.com/gofiber/fiber/v2"

	"pipeline/internal/dates"
)

// zoneCookie holds the browser's timezone name. web/static/js/app.js sets it.
const zoneCookie = "tz"

// Zone is the timezone of the browser making a web request: its tz cookie, or
// the configured Location when that is missing or unusable. The cookie is
// client input and goes nowhere but LoadLocation.
func (d Deps) Zone(c *fiber.Ctx) *time.Location {
	name := c.Cookies(zoneCookie)
	// "" would load as UTC and "Local" as the server's zone.
	if name == "" || name == "Local" || len(name) > 64 {
		return d.Location
	}
	loc, err := time.LoadLocation(name)
	if err != nil {
		return d.Location
	}
	return loc
}

// Today is the current date where the user is.
func (d Deps) Today(c *fiber.Ctx) dates.Date { return dates.Today(d.Now(), d.Zone(c)) }
