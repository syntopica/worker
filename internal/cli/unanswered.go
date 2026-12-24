package cli

import (
	"errors"
	"net/http"
	"net/url"

	"github.com/syntopica/worker/internal/client"
)

// unanswered reports a request the coordinator never answered or failed on
// itself, which may succeed later; a refusal will not.
func unanswered(err error) bool {
	if refusal, refused := errors.AsType[*client.Error](err); refused {
		return refusal.Status >= http.StatusInternalServerError
	}

	_, transport := errors.AsType[*url.Error](err)

	return errors.Is(err, client.ErrCutAnswer) || transport && !errors.Is(err, errRedirect)
}
