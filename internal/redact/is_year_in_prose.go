package redact

import "regexp"

var (
	year = regexp.MustCompile(`^(?:19|20)\d{2}$`)
	// A gap that hands the value over: "code: 2024", "code is 2024".
	handsOver = regexp.MustCompile(`(?i)[:=]|\P{L}(?:is|es)\P{L}+$`)
	anyWord   = regexp.MustCompile(`\p{L}`)
)

// isYearInProse reports whether digits after a one-time-code label are a year
// in a sentence, as in "VS Code in 2026": words lie between the two and none
// hands the value over. "code 2026", with no word between, stays a code.
func isYearInProse(gap, digits string) bool {
	return year.MatchString(digits) && anyWord.MatchString(gap) && !handsOver.MatchString(gap)
}
