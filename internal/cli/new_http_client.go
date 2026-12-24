package cli

import (
	"errors"
	"net/http"
)

var errRedirect = errors.New("redirect refused")

// newHTTPClient is a client that goes only where it was sent: a redirect could
// carry job content to another host.
func newHTTPClient() *http.Client {
	return &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return errRedirect }}
}
