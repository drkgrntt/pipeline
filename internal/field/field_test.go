package field_test

import (
	"strings"
	"testing"

	"pipeline/internal/apperr"
	"pipeline/internal/field"
)

func TestInputChecks(t *testing.T) {
	if got, err := field.Required("Name", "  Ann  ", 3); err != nil || got != "Ann" {
		t.Errorf("trim: %q %v", got, err)
	}
	// Length counts characters, not bytes.
	if _, err := field.Required("Name", "ééé", 3); err != nil {
		t.Errorf("three characters refused: %v", err)
	}
	for _, s := range []string{"", "   ", "abcd", "a\x00b", "a\xffb"} {
		_, err := field.Required("Name", s, 3)
		if _, ok := apperr.Message(err); !ok {
			t.Errorf("%q: %v", s, err)
		}
	}
}

func TestLikeMatchesLiterally(t *testing.T) {
	if got := field.Like(` 50%_\ `); got != `%50\%\_\\%` {
		t.Errorf("got %s", got)
	}
	if got := field.Like(strings.Repeat(" ", 3)); got != "%%" {
		t.Errorf("blank: %s", got)
	}
}
