package cli_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/syntopica/worker/internal/cli"
	"github.com/syntopica/worker/internal/link"
)

func TestOnDemandSlotsShareSnapshotAndRespectFlags(t *testing.T) {
	var leases atomic.Int32
	var snapshot atomic.Pointer[float64]
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		leases.Add(1)
		var request link.TaskRequest
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Error(err)
		}
		checkOnDemandLease(t, r, &request, &snapshot)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	newInstance(t, server.Listener.Addr().String())

	code, stdout, stderr := invoke(t, "", "tasks", "--name", "local", "--profile", "fixture", "--snapshot", "--override-pins", "--slots", "3")
	if code != 0 || stdout != "worker: on-demand fixture ran 0 jobs\n" || stderr != "" || leases.Load() != 3 {
		t.Fatalf("tasks = %d, %q, %q, %d leases", code, stdout, stderr, leases.Load())
	}
}

func TestATaskSlotUsesTheNodesOwnCoordinatorURL(t *testing.T) {
	var leases atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		leases.Add(1)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		t.Error("the node token went to the listen address")
		w.WriteHeader(http.StatusNoContent)
	}))
	defer other.Close()
	path := filepath.Join(newInstance(t, other.Listener.Addr().String()), "config.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	cfg := strings.Replace(string(raw), `"task_slots":2`, `"task_slots":1,"coordinator_url":"`+server.URL+`"`, 1)
	if err := os.WriteFile(path, []byte(cfg), 0o600); err != nil {
		t.Fatal(err)
	}

	code, _, stderr := invoke(t, "", "tasks", "--name", "local", "--profile", "fixture")
	if code != 0 || stderr != "" || leases.Load() != 1 {
		t.Fatalf("tasks = %d, %q, %d leases", code, stderr, leases.Load())
	}
}

func checkOnDemandLease(t *testing.T, r *http.Request, request *link.TaskRequest, snapshot *atomic.Pointer[float64]) {
	t.Helper()
	if r.URL.Path != "/v1/leases" || r.Header.Get("Authorization") != "Bearer test-local" {
		t.Error("unexpected request path or authorization")
	}
	if request.Profile != "fixture" || !request.OverridePins || request.Node != "local" ||
		request.CreatedBefore == nil || *request.CreatedBefore <= 0 {
		t.Errorf("unexpected on-demand lease request: %+v", request)
		return
	}
	snapshot.CompareAndSwap(nil, request.CreatedBefore)
	if *snapshot.Load() != *request.CreatedBefore {
		t.Error("task slots used different snapshots")
	}
}

func TestEmptyProfileDoesNotStartTheBackgroundLoop(t *testing.T) {
	t.Parallel()
	code, stdout, stderr := invoke(t, "", "tasks", "--name", "local", "--profile=")
	if code != 2 || stdout != "" || !strings.Contains(stderr, "usage: worker tasks") {
		t.Fatalf("empty profile = %d, %q, %q", code, stdout, stderr)
	}
}

func TestTheNodeLoopUsesTheNodesOwnCoordinatorURL(t *testing.T) {
	ctx, stop := context.WithTimeout(t.Context(), 20*time.Second)
	defer stop()
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		w.WriteHeader(http.StatusNoContent)
		stop()
	}))
	defer server.Close()
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		t.Error("the node token went to the listen address")
		w.WriteHeader(http.StatusNoContent)
		stop()
	}))
	defer other.Close()
	path := filepath.Join(newInstance(t, other.Listener.Addr().String()), "config.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	cfg := strings.Replace(string(raw), `"task_slots":2`, `"task_slots":2,"coordinator_url":"`+server.URL+`"`, 1)
	if err := os.WriteFile(path, []byte(cfg), 0o600); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	cli.Run(ctx, []string{"node", "--name", "local"}, strings.NewReader(""), &stdout, &stderr)
	if requests.Load() == 0 {
		t.Fatalf("no request reached coordinator_url: %q", stderr.String())
	}
}
