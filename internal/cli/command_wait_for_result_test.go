package cli_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/syntopica/worker/internal/cli"
)

func TestRunReturnsTheJobOutcome(t *testing.T) {
	for _, tc := range []struct {
		name, answer, output, diagnostic, ack string
		code                                  int
	}{
		{
			"JSON wins over text", `{"state":"succeeded","result":{"result_id":"answer","usage":{"tokens_in":1.0},"output":{"json":{"ok":true},"text":"ignored"},"executor":{"provider":"codex","model":"example"}}}`,
			"{\"ok\":true}\n", "result answer executor codex example", `{"result_id":"answer","decline":false}`, 0,
		},
		{
			"control", `{"state":"failed","result":{"result_id":"answer","control":"failed","detail":{"error":"no_eligible_executor"}}}`,
			"", "ended failed no_eligible_executor", `{"result_id":"answer","decline":false}`, 1,
		},
		{
			"declined split", `{"state":"awaiting_split","result":{"result_id":"answer","control":"split_requested"}}`,
			"", "still awaiting_split", `{"result_id":"answer","decline":true}`, 4,
		},
		{"parked", `{"state":"queued","result":null,"cooling_until":12345}`, "", "parked behind a quota wall", "", 3},
		{"pending", `{"state":"queued","result":null}`, "", "still queued after 0s", "", 4},
		{"already collected", `{"state":"succeeded","result":null}`, "", "with nothing to collect", "", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var acks atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				serveRunOutcome(t, w, r, tc.answer, tc.ack, &acks)
			}))
			defer server.Close()
			newInstance(t, server.Listener.Addr().String())

			code, stdout, stderr := invoke(t, `{"kind":"task"}`, "run", "-", "--producer", "producer", "--wait", "0")
			if code != tc.code || stdout != tc.output || !strings.Contains(stderr, tc.diagnostic) {
				t.Fatalf("run = %d, %q, %q", code, stdout, stderr)
			}
			if got := acks.Load(); got > 1 || (got == 0) != (tc.ack == "") {
				t.Errorf("unexpected ACK count %d", got)
			}
		})
	}
}

type closedPipe struct{}

func (closedPipe) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }

func TestAResultThatCannotBePrintedStaysUnacknowledged(t *testing.T) {
	const answer = `{"state":"succeeded","result":{"result_id":"answer","output":{"json":null,"text":"kept"},"executor":{"provider":"codex","model":"example"}}}`
	var acks atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		serveRunOutcome(t, w, r, answer, "", &acks)
	}))
	defer server.Close()
	newInstance(t, server.Listener.Addr().String())

	args := []string{"run", "-", "--producer", "producer", "--wait", "0"}
	if code := cli.Run(t.Context(), args, strings.NewReader(`{"kind":"task"}`), closedPipe{}, io.Discard); code != 1 || acks.Load() != 0 {
		t.Fatalf("run = %d with %d acknowledgements; want 1 and none", code, acks.Load())
	}
}

func serveRunOutcome(t *testing.T, w http.ResponseWriter, r *http.Request, answer, ack string, acks *atomic.Int32) {
	t.Helper()
	switch r.URL.Path {
	case "/v1/jobs":
		assertRequest(t, r, http.MethodPost, "/v1/jobs", `{"kind":"task"}`)
		reply(t, w, `{"id":"job","created":true}`)
	case "/v1/jobs/job":
		assertRequest(t, r, http.MethodGet, "/v1/jobs/job", "")
		reply(t, w, answer)
	case "/v1/jobs/job/ack":
		acks.Add(1)
		assertRequest(t, r, http.MethodPost, "/v1/jobs/job/ack", ack)
		w.WriteHeader(http.StatusNoContent)
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func TestAPollTheCoordinatorDoesNotAnswerIsTriedAgain(t *testing.T) {
	const answer = `{"state":"succeeded","result":{"result_id":"answer","output":{"json":null,"text":"kept"},"executor":{"provider":"codex","model":"example"}}}`
	for name, tc := range map[string]struct {
		wait, output, diagnostic string
		status, code             int
		failures                 int32
	}{
		"dropped":         {"30", "kept\n", "", 0, 0, 3},
		"cut short":       {"30", "kept\n", "", http.StatusOK, 0, 1},
		"failed":          {"30", "kept\n", "", http.StatusBadGateway, 0, 1},
		"redirected":      {"30", "", "coordinator unreachable", http.StatusTemporaryRedirect, 1, 1},
		"refused":         {"30", "", "404", http.StatusNotFound, 1, 1},
		"out of patience": {"0", "", "is unknown", 0, 4, 99},
	} {
		t.Run(name, func(t *testing.T) {
			var acks, polls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/v1/jobs/job" || polls.Add(1) > tc.failures {
					serveRunOutcome(t, w, r, answer, `{"result_id":"answer","decline":false}`, &acks)
					return
				}
				failPoll(w, tc.status)
			}))
			defer server.Close()
			newInstance(t, server.Listener.Addr().String())

			args := []string{"run", "-", "--producer", "producer", "--poll", "0.01", "--wait", tc.wait}
			code, stdout, stderr := invoke(t, `{"kind":"task"}`, args...)
			if code != tc.code || stdout != tc.output || !strings.Contains(stderr, tc.diagnostic) {
				t.Fatalf("run = %d, %q, %q", code, stdout, stderr)
			}
		})
	}
}

// failPoll drops the connection, or answers with status: a redirect leads
// elsewhere and a 200 stops short of the length it announced.
func failPoll(w http.ResponseWriter, status int) {
	switch status {
	case 0:
		panic(http.ErrAbortHandler)
	case http.StatusOK:
		w.Header().Set("Content-Length", "99")
	default:
		w.Header().Set("Location", "/v1/jobs/other")
	}
	w.WriteHeader(status)
}
