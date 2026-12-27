package server_test

import (
	"regexp"
	"strings"
	"testing"
)

// Phones only see the menu, so it has to reach everything the nav bar does.
func TestPhoneMenuHasEveryDestination(t *testing.T) {
	c := signIn(t)

	menu := regexp.MustCompile(`(?s)<details class="menu">.*?</details>`).FindString(c.get("/leads"))
	for _, want := range []string{
		`href="/"`, `href="/leads" aria-current="page"`, `href="/contacts"`, `href="/companies"`,
		`href="/reminders"`, `href="/search"`, `href="/tokens"`, `href="/members"`, `action="/logout"`,
	} {
		if !strings.Contains(menu, want) {
			t.Errorf("menu is missing %s", want)
		}
	}
}
