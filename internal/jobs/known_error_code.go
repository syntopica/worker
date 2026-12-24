package jobs

import (
	"regexp"
	"slices"
)

var httpCode = regexp.MustCompile(`^http_\d{3}$`)

// knownErrorCode holds a reported error code to the fixed vocabulary
// (spec 9): the code itself when known, else executor_error, so free text
// never reaches storage. An empty code means none was reported.
func knownErrorCode(code string) string {
	if code == "" || slices.Contains(errorCodes(), code) || httpCode.MatchString(code) {
		return code
	}

	return codeExecutorError
}
