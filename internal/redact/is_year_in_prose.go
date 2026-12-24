package redact

import "regexp"

var (
	year = regexp.MustCompile(`^(?:19|20)\d{2}$`)
	// A gap whose last word introduces a date, as in "Code in 2026".
	introducesYear = regexp.MustCompile(`(?i)^[^:=]*\P{L}(?:in|for|from|since|during|until|en|de|desde|hasta)[ \t]+$`)
)

// isYearInProse reports whether digits after a one-time-code label are a year
// in a sentence, as in "VS Code in 2026". Only a preposition right before the
// digits says so: in "security code 2026" the word between the first label and
// the digits is a second label, and the digits are a code.
func isYearInProse(gap, digits string) bool {
	return year.MatchString(digits) && introducesYear.MatchString(gap)
}
