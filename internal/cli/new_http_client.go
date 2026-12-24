package cli

import "net/http"

// newHTTPClient is a client that goes only where it was sent: a redirect could
// carry job content, or a token, to another host.
func newHTTPClient() *http.Client {
	return &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return errRedirect }}
}
