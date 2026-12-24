package jobs

import "errors"

// unreadablePayload tells one job's corrupt stored payload from a store failure,
// so that a batch can settle that job and go on.
func unreadablePayload(err error) bool {
	return errors.Is(err, errInvalidInput) || errors.Is(err, errInvalidOutput) || errors.Is(err, errInvalidResult)
}
