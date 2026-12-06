package engine

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"invar/internal/config"
)

func testScenario(t *testing.T, target string) *config.Config {
	t.Helper()
	spec := fmt.Sprintf(`version: 1
name: delivery
target: %s
webhook: /webhook
reset: /reset
observe: /state
events:
  - id: first
    payload: '{"event":"first"}'
  - id: second
    payload: '{"event":"second"}'
faults: [duplicate, reorder]
assertions:
  - name: exact_counter
    field: account.count
    op: eq
    value: 9007199254740993
`, target)
	cfg, err := config.Parse([]byte(spec), t.TempDir())
	if err != nil {
		t.Fatalf("parse test scenario: %v", err)
	}
	return cfg
}

func TestPlanPreservesHistoryAndBudget(t *testing.T) {
	cfg := testScenario(t, "http://127.0.0.1:8081")
	want := []Case{
		{ID: "ordered", Deliveries: []string{"first", "second"}},
		{ID: "reversed", Deliveries: []string{"second", "first"}},
		{ID: "duplicate-first", Deliveries: []string{"first", "first", "second"}},
		{ID: "duplicate-second", Deliveries: []string{"first", "second", "second"}},
	}
	for _, budget := range []int{0, 1, 3, 4, config.MaxEvents + 2} {
		got, err := Plan(cfg, budget)
		n := len(want)
		if budget > 0 {
			n = min(n, budget)
		}
		if err != nil || !reflect.DeepEqual(got, want[:n]) {
			t.Errorf("Plan with budget %d = %#v, %v; want %#v", budget, got, err, want[:n])
		}
	}
	for _, budget := range []int{-1, config.MaxEvents + 3} {
		if _, err := Plan(cfg, budget); err == nil {
			t.Errorf("Plan accepted invalid budget %d", budget)
		}
	}
	if cfg.Events[0].ID != "first" || cfg.Events[1].ID != "second" {
		t.Fatal("planning modified the event history")
	}
}

func TestResetErrorPreventsDelivery(t *testing.T) {
	var resets, unexpected atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Method == http.MethodPost && req.URL.Path == "/reset" {
			resets.Add(1)
			http.Error(w, "private-reset-body", http.StatusServiceUnavailable)
			return
		}
		unexpected.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()
	runner := NewRunner(testScenario(t, server.URL))
	defer runner.Close()
	result := runner.Run(t.Context(), Case{ID: "ordered", Deliveries: []string{"first", "second"}})
	if !strings.Contains(result.Error, "reset returned HTTP 503") ||
		strings.Contains(result.Error, "private-reset-body") || len(result.Statuses) != 0 || len(result.Failures) != 0 {
		t.Fatalf("expected an execution error and no deliveries or leaked body, got %+v", result)
	}
	if resets.Load() != 1 || unexpected.Load() != 0 {
		t.Fatalf("requests after reset failure: reset=%d other=%d", resets.Load(), unexpected.Load())
	}
}

func TestRunnerDoesNotUseProxyOrFollowRedirect(t *testing.T) {
	var trapRequests, stateRequests atomic.Int32
	trap := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		trapRequests.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer trap.Close()
	t.Setenv("HTTP_PROXY", trap.URL)
	t.Setenv("NO_PROXY", "")
	mux := http.NewServeMux()
	mux.HandleFunc("POST /reset", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("POST /webhook", func(w http.ResponseWriter, req *http.Request) {
		http.Redirect(w, req, trap.URL, http.StatusTemporaryRedirect)
	})
	mux.HandleFunc("GET /state", func(w http.ResponseWriter, _ *http.Request) {
		stateRequests.Add(1)
		w.WriteHeader(http.StatusOK)
	})
	server := httptest.NewServer(mux)
	defer server.Close()
	runner := NewRunner(testScenario(t, server.URL))
	defer runner.Close()
	transport, ok := runner.client.Transport.(*http.Transport)
	if !ok || transport.Proxy != nil {
		t.Fatal("runner client must explicitly operate without a proxy")
	}
	result := runner.Run(t.Context(), Case{ID: "ordered", Deliveries: []string{"first"}})
	if !strings.Contains(result.Error, "webhook returned HTTP 307") ||
		!slices.Equal(result.Statuses, []int{307}) || trapRequests.Load() != 0 || stateRequests.Load() != 0 {
		t.Fatalf("redirect did not terminate delivery: result=%+v trap=%d probe=%d",
			result, trapRequests.Load(), stateRequests.Load())
	}
}

func TestObserveComparesExactIntegers(t *testing.T) {
	tests := []struct {
		name    string
		body    string
		wantErr string
		want    []Failure
	}{
		{name: "exact pass", body: `{"account":{"count":9007199254740993}}`},
		{
			name: "adjacent integer fails", body: `{"account":{"count":9007199254740992}}`,
			want: []Failure{{
				Assertion: "exact_counter", Field: "account.count", Operator: "eq",
				Expected: 9007199254740993, Observed: 9007199254740992,
			}},
		},
		{name: "missing", body: `{"account":{}}`, wantErr: "account.count is missing or needs a JSON integer"},
		{name: "wrong type", body: `{"account":{"count":"private-state-text"}}`, wantErr: "needs a JSON integer"},
		{name: "overflow", body: `{"account":{"count":9223372036854775808}}`, wantErr: "signed 64-bit JSON integer"},
		{name: "two objects", body: `{"account":{"count":9007199254740993}}{}`, wantErr: "one JSON object"},
		{name: "oversize", body: strings.Repeat(" ", config.MaxStateBytes+1), wantErr: "256 KiB limit"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				_, _ = io.WriteString(w, tc.body)
			}))
			defer server.Close()
			runner := NewRunner(testScenario(t, server.URL))
			defer runner.Close()
			got, err := runner.Observe(t.Context())
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) ||
					strings.Contains(err.Error(), "private-state-text") || len(got) != 0 {
					t.Fatalf("Observe = %+v, %v; want execution error mentioning %q", got, err, tc.wantErr)
				}
				return
			}
			if err != nil || !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("Observe = %+v, %v; want %+v", got, err, tc.want)
			}
		})
	}
}

func TestDeliveryTimeoutAndCancellation(t *testing.T) {
	tests := []struct {
		name    string
		timeout time.Duration
		cancel  bool
		want    string
	}{
		{name: "request deadline", timeout: 250 * time.Millisecond, want: "webhook request timed out"},
		{name: "context cancellation", timeout: 4 * time.Second, cancel: true, want: "webhook request canceled"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			started, release := make(chan struct{}), make(chan struct{})
			var posts, probes atomic.Int32
			mux := http.NewServeMux()
			mux.HandleFunc("POST /reset", func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusNoContent)
			})
			mux.HandleFunc("POST /webhook", func(w http.ResponseWriter, r *http.Request) {
				if posts.Add(1) == 1 {
					close(started)
				}
				select {
				case <-r.Context().Done():
				case <-release:
				}
			})
			mux.HandleFunc("GET /state", func(w http.ResponseWriter, _ *http.Request) {
				probes.Add(1)
				w.WriteHeader(http.StatusNoContent)
			})
			server := httptest.NewServer(mux)
			defer server.Close()
			defer close(release)
			cfg := testScenario(t, server.URL)
			cfg.Deadline = tc.timeout
			runner := NewRunner(cfg)
			defer runner.Close()
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			results := make(chan Result, 1)
			go func() {
				results <- runner.Run(ctx, Case{ID: "ordered", Deliveries: []string{"first", "second"}})
			}()
			select {
			case <-started:
			case early := <-results:
				t.Fatalf("expected a webhook request, got %+v", early)
			case <-time.After(5 * time.Second):
				t.Fatal("webhook request did not start")
			}
			if tc.cancel {
				cancel()
			}
			select {
			case result := <-results:
				if !strings.Contains(result.Error, tc.want) || posts.Load() != 1 || probes.Load() != 0 ||
					len(result.Statuses) != 0 || len(result.Failures) != 0 {
					t.Fatalf("unexpected timeout/cancellation result: %+v, POST=%d, probe=%d",
						result, posts.Load(), probes.Load())
				}
			case <-time.After(5 * time.Second):
				t.Fatal("runner did not return after interruption")
			}
		})
	}
}
