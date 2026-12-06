package simulation_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// TestNativeCheckout is the Go standard library baseline. The comparison
// driver starts the same HTTP checkout service used by all tools.
func TestNativeCheckout(t *testing.T) {
	origin := os.Getenv("INVAR_COMPARISON_ORIGIN")
	if origin == "" {
		t.Skip("checkout origin for comparison was not supplied")
	}
	endpoint, err := url.Parse(origin)
	if err != nil {
		t.Fatal("invalid checkout origin")
	}
	ip, err := netip.ParseAddr(endpoint.Hostname())
	if err != nil || !ip.IsLoopback() || endpoint.Scheme != "http" || endpoint.User != nil ||
		endpoint.Port() == "" || endpoint.Path != "" || endpoint.RawQuery != "" ||
		endpoint.ForceQuery || endpoint.Fragment != "" {
		t.Fatal("checkout origin must be a loopback HTTP address with a port")
	}
	stage := os.Getenv("INVAR_COMPARISON_STAGE")
	if stage != "base" && stage != "extended" {
		t.Fatal("comparison stage must be base or extended")
	}
	var config struct {
		Events   []string
		Revision int
		Payments int
	}
	root := "comparison_data"
	data, err := os.ReadFile(filepath.Join(root, "go", stage+".json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &config); err != nil {
		t.Fatal(err)
	}
	fixtures := make(map[string][]byte, len(config.Events))
	for _, id := range config.Events {
		fixtures[id], err = os.ReadFile(filepath.Join(root, "fixtures", id+".json"))
		if err != nil {
			t.Fatal(err)
		}
	}
	transport := &http.Transport{}
	t.Cleanup(transport.CloseIdleConnections)
	client := &http.Client{
		Timeout:   2 * time.Second,
		Transport: transport,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	request := func(t *testing.T, method, path string, body []byte, status int) []byte {
		t.Helper()
		req, err := http.NewRequestWithContext(t.Context(), method, origin+path, bytes.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		response, err := client.Do(req)
		if err != nil {
			t.Fatalf("%s %s: %v", method, path, err)
		}
		defer response.Body.Close()
		if response.StatusCode != status {
			t.Fatalf("%s %s: expected HTTP %d, observed %d", method, path, status, response.StatusCode)
		}
		data, err := io.ReadAll(io.LimitReader(response.Body, 64<<10))
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	run := func(name string, deliveries []string) {
		t.Run(name, func(t *testing.T) {
			request(t, http.MethodPost, "/reset", nil, http.StatusNoContent)
			for _, id := range deliveries {
				request(t, http.MethodPost, "/webhook", fixtures[id], http.StatusOK)
			}
			var state struct {
				Order struct {
					Revision *int
					Payments *int
				}
			}
			data := request(t, http.MethodGet, "/state", nil, http.StatusOK)
			if err := json.Unmarshal(data, &state); err != nil || state.Order.Revision == nil || state.Order.Payments == nil {
				t.Fatalf("invalid checkout state: %v", err)
			}
			if *state.Order.Revision != config.Revision {
				t.Errorf("latest_revision: expected %d, observed %d", config.Revision, *state.Order.Revision)
			}
			if *state.Order.Payments != config.Payments {
				t.Errorf("one_payment: expected %d, observed %d", config.Payments, *state.Order.Payments)
			}
		})
	}
	run("ordered", config.Events)
	reversed := slices.Clone(config.Events)
	slices.Reverse(reversed)
	run("reversed", reversed)
	for i, id := range config.Events {
		run("duplicate-"+id, slices.Insert(slices.Clone(config.Events), i+1, id))
	}
}
