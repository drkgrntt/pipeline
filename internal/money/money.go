// Package money handles amounts as integer cents. No floating point anywhere.
package money

import (
	"errors"
	"regexp"
	"strconv"
	"strings"
)

var (
	ErrFormat   = errors.New("money: not a valid number")
	ErrOverflow = errors.New("money: amount is too large")
)

// maxInput bounds how much user input is parsed.
const maxInput = 40

var (
	amountRe = regexp.MustCompile(`^(-\$?|\$-?)?((\d{1,3}(,\d{3})+|\d+)(\.\d{1,2})?|\.\d{1,2})$`)
)

// Parse reads "1,234.50", "$5" or "-.07" into cents. More than two decimals is
// an error rather than being rounded away.
func Parse(s string) (int64, error) {
	s = strings.TrimSpace(s)
	if len(s) > maxInput || !amountRe.MatchString(s) {
		return 0, ErrFormat
	}
	neg := strings.Contains(s, "-")
	s = strings.NewReplacer("-", "", "$", "", ",", "").Replace(s)
	whole, frac, _ := strings.Cut(s, ".")
	digits := whole + (frac + "00")[:2]
	if neg {
		digits = "-" + digits
	}
	cents, err := strconv.ParseInt(digits, 10, 64)
	if err != nil {
		return 0, ErrOverflow
	}
	return cents, nil
}

// Format writes cents as "1,234.50" or "-1.00".
func Format(cents int64) string {
	sign, u := "", uint64(cents)
	if cents < 0 {
		sign, u = "-", -u // unsigned negation is correct for MinInt64 too
	}
	whole := strconv.FormatUint(u/100, 10)
	for i := len(whole) - 3; i > 0; i -= 3 {
		whole = whole[:i] + "," + whole[i:]
	}
	frac := strconv.FormatUint(u%100+100, 10)[1:]
	return sign + whole + "." + frac
}
