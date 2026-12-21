package money

import (
	"errors"
	"math"
	"testing"
)

func TestParse(t *testing.T) {
	ok := map[string]int64{
		"0": 0, "5": 500, "1,234.50": 123450, "1234.5": 123450, "$1,000,000": 100000000,
		"-1": -100, "-$2.50": -250, "$-2.50": -250, ".07": 7, "-.07": -7, "  12.34 ": 1234,
		"92233720368547758.07": math.MaxInt64, "-92233720368547758.08": math.MinInt64,
	}
	for in, want := range ok {
		if got, err := Parse(in); err != nil || got != want {
			t.Errorf("Parse(%q) = %d, %v; want %d", in, got, err, want)
		}
	}
	bad := map[string]error{
		"": ErrFormat, "-": ErrFormat, "$": ErrFormat, "abc": ErrFormat, "1.234": ErrFormat,
		"1.": ErrFormat, "1,23": ErrFormat, "1,2345": ErrFormat, "--1": ErrFormat, "-$-1": ErrFormat,
		"$$1": ErrFormat, "1e3": ErrFormat, "1 000": ErrFormat, "+1": ErrFormat,
		"92233720368547758.08": ErrOverflow, "-92233720368547758.09": ErrOverflow,
		"999999999999999999999999999999999999999999999": ErrFormat,
	}
	for in, want := range bad {
		if got, err := Parse(in); !errors.Is(err, want) {
			t.Errorf("Parse(%q) = %d, %v; want %v", in, got, err, want)
		}
	}
}

func TestFormat(t *testing.T) {
	for in, want := range map[int64]string{
		0: "0.00", 5: "0.05", -5: "-0.05", -100: "-1.00", 123450: "1,234.50",
		100000000: "1,000,000.00", -100000: "-1,000.00",
		math.MaxInt64: "92,233,720,368,547,758.07", math.MinInt64: "-92,233,720,368,547,758.08",
	} {
		if got := Format(in); got != want {
			t.Errorf("Format(%d) = %q, want %q", in, got, want)
		}
	}
}
