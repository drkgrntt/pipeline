package jobs

import (
	"testing"
	"time"
)

func TestNextRun(t *testing.T) {
	loc, err := time.LoadLocation("America/Chicago")
	if err != nil {
		t.Fatal(err)
	}
	at := func(month time.Month, day, hour, min int) time.Time {
		return time.Date(2026, month, day, hour, min, 0, 0, loc)
	}
	for name, c := range map[string]struct{ now, want time.Time }{
		"before":            {at(5, 1, 1, 0), at(5, 1, 3, 40)},
		"exactly":           {at(5, 1, 3, 40), at(5, 2, 3, 40)},
		"after":             {at(5, 1, 12, 0), at(5, 2, 3, 40)},
		"month end":         {at(5, 31, 12, 0), at(6, 1, 3, 40)},
		"clocks go forward": {at(3, 7, 12, 0), at(3, 8, 3, 40)},
		// The same instant given in UTC.
		"utc input": {at(5, 1, 1, 0).UTC(), at(5, 1, 3, 40)},
	} {
		if got := next(c.now, loc); !got.Equal(c.want) {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
}
