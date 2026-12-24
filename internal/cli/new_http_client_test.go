package cli

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAnExecutorDoesNotFollowARedirect(t *testing.T) {
	t.Parallel()

	followed := false
	target := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { followed = true }))
	t.Cleanup(target.Close)
	server := httptest.NewServer(http.RedirectHandler(target.URL, http.StatusTemporaryRedirect))
	t.Cleanup(server.Close)

	request, err := http.NewRequestWithContext(t.Context(), http.MethodPost, server.URL, http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	response, err := newHTTPClient().Do(request)
	if response != nil {
		_ = response.Body.Close()
	}
	if !errors.Is(err, errRedirect) || followed {
		t.Fatalf("redirect: %v, followed %t; want it refused", err, followed)
	}
}
