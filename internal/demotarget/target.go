// Package demotarget implements a disposable, synthetic fulfillment service.
package demotarget

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"invar/internal/config"
)

const Template = `# Start the target application before running this scenario.
# POST reset clears test state. GET observe returns a synchronous JSON snapshot.
version: 1
name: fulfillment
target: http://127.0.0.1:8080
webhook: /webhook
reset: /test/reset
observe: /test/state
events:
  - id: request
    payload: '{"id":"request","revision":1,"fulfill":true}'
  - id: complete
    payload: '{"id":"complete","revision":2,"fulfill":false}'
faults: [duplicate, reorder]
assertions:
  - name: exactly_one_fulfillment
    field: fulfillment_count
    op: eq
    value: 1
  - name: latest_revision_retained
    field: revision
    op: eq
    value: 2
`

type State struct {
	Fulfillments int64 `json:"fulfillment_count"`
	Revision     int64 `json:"revision"`
}

func Handler(corrected bool) http.Handler {
	var mu sync.Mutex
	state := State{}
	seen := make(map[string]bool)
	mux := http.NewServeMux()
	mux.HandleFunc("POST /webhook", func(w http.ResponseWriter, r *http.Request) {
		var event struct {
			ID       string
			Revision int64
			Fulfill  bool
		}
		body := http.MaxBytesReader(w, r.Body, config.MaxFixtureBytes)
		decoder := json.NewDecoder(body)
		if err := decoder.Decode(&event); err != nil || event.ID == "" || event.Revision < 1 ||
			decoder.Decode(new(any)) != io.EOF {
			http.Error(w, "invalid synthetic event", http.StatusBadRequest)
			return
		}
		mu.Lock()
		defer mu.Unlock()
		if !corrected || !seen[event.ID] {
			seen[event.ID] = true
			if event.Fulfill {
				state.Fulfillments++
			}
			if !corrected || event.Revision > state.Revision {
				state.Revision = event.Revision
			}
		}
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("POST /test/reset", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		state = State{}
		clear(seen)
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("GET /test/state", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		snapshot := state
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(snapshot)
	})
	return mux
}

// Start runs an isolated target on an ephemeral loopback port for one workflow.
func Start(corrected bool) (*config.Config, func() error, error) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return nil, nil, fmt.Errorf("start demo target: %w", err)
	}
	origin := "http://" + listener.Addr().String()
	cfg, err := config.Parse([]byte(strings.Replace(Template, "http://127.0.0.1:8080", origin, 1)), os.TempDir())
	if err != nil {
		return nil, nil, errors.Join(err, listener.Close())
	}
	server := &http.Server{
		Handler:           Handler(corrected),
		ReadHeaderTimeout: 2 * time.Second,
		ReadTimeout:       3 * time.Second,
		WriteTimeout:      3 * time.Second,
	}
	done := make(chan error, 1)
	go func() { done <- server.Serve(listener) }()
	closeTarget := func() error {
		closeErr := server.Close()
		serveErr := <-done
		if errors.Is(serveErr, http.ErrServerClosed) {
			serveErr = nil
		}
		return errors.Join(closeErr, serveErr)
	}
	return cfg, closeTarget, nil
}
