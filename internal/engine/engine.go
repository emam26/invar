// Package engine plans sequential delivery variations and checks final state.
package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"

	"invar/internal/config"
)

const (
	GeneratorVersion = 1
	RunLimit         = 60 * time.Second
	deliveryInterval = 10 * time.Millisecond
)

type Case struct {
	ID         string   `json:"id"`
	Deliveries []string `json:"deliveries"`
}

type Failure struct {
	Assertion string `json:"assertion"`
	Field     string `json:"field"`
	Operator  string `json:"operator"`
	Expected  int64  `json:"expected"`
	Observed  int64  `json:"observed"`
}

type Result struct {
	Case     Case      `json:"case"`
	Statuses []int     `json:"http_statuses"`
	Failures []Failure `json:"failures,omitempty"`
	Error    string    `json:"execution_error,omitempty"`
	Artifact string    `json:"artifact,omitempty"`
}

// Plan preserves the original event history and varies only delivery order and
// multiplicity. A positive budget includes the ordered control.
func Plan(cfg *config.Config, budget int) ([]Case, error) {
	if budget < 0 || budget > config.MaxEvents+2 {
		return nil, fmt.Errorf("cases must be between 1 and %d (0 selects all planned cases)", config.MaxEvents+2)
	}
	ordered := make([]string, 0, len(cfg.Events))
	for _, event := range cfg.Events {
		ordered = append(ordered, event.ID)
	}
	cases := []Case{{ID: "ordered", Deliveries: ordered}}
	if slices.Contains(cfg.Faults, "reorder") {
		reversed := slices.Clone(ordered)
		slices.Reverse(reversed)
		cases = append(cases, Case{ID: "reversed", Deliveries: reversed})
	}
	if slices.Contains(cfg.Faults, "duplicate") {
		for i, event := range ordered {
			deliveries := make([]string, 0, len(ordered)+1)
			deliveries = append(deliveries, ordered[:i+1]...)
			deliveries = append(deliveries, ordered[i:]...)
			cases = append(cases, Case{ID: "duplicate-" + event, Deliveries: deliveries})
		}
	}
	if budget > 0 && budget < len(cases) {
		cases = cases[:budget]
	}
	return cases, nil
}

type Runner struct {
	cfg      *config.Config
	client   *http.Client
	fixtures map[string][]byte
	nextSend time.Time
}

// NewRunner creates a sequential runner for one isolated local target.
func NewRunner(cfg *config.Config) *Runner {
	fixtures := make(map[string][]byte, len(cfg.Events))
	for _, event := range cfg.Events {
		fixtures[event.ID] = event.Body
	}
	return &Runner{
		cfg: cfg,
		client: &http.Client{
			Transport: &http.Transport{DisableKeepAlives: true},
			Timeout:   cfg.Deadline,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
		fixtures: fixtures,
	}
}

func (r *Runner) Close() { r.client.CloseIdleConnections() }

func (r *Runner) Run(ctx context.Context, plan Case) Result {
	result := Result{Case: plan, Statuses: make([]int, 0, len(plan.Deliveries))}
	_, _, err := r.request(ctx, "reset", http.MethodPost, r.cfg.Reset, nil, false)
	if err != nil {
		result.Error = err.Error() + "; provide a reset route that clears the disposable test state"
		return result
	}
	for _, event := range plan.Deliveries {
		if wait := time.Until(r.nextSend); wait > 0 {
			timer := time.NewTimer(wait)
			select {
			case <-timer.C:
			case <-ctx.Done():
				timer.Stop()
				result.Error = "webhook delivery interrupted: " + ctx.Err().Error()
				return result
			}
		}
		r.nextSend = time.Now().Add(deliveryInterval)
		_, status, err := r.request(ctx, "webhook", http.MethodPost, r.cfg.Webhook, r.fixtures[event], false)
		if status != 0 {
			result.Statuses = append(result.Statuses, status)
		}
		if err != nil {
			result.Error = fmt.Sprintf("event %s: %v", event, err)
			return result
		}
	}
	failures, err := r.Observe(ctx)
	if err != nil {
		result.Error = err.Error()
		return result
	}
	result.Failures = failures
	return result
}

// Observe reads the probe and validates its assertion fields. Doctor uses the
// same parser without sending either kind of POST.
func (r *Runner) Observe(ctx context.Context) ([]Failure, error) {
	body, _, err := r.request(ctx, "state probe", http.MethodGet, r.cfg.Observe, nil, true)
	if err != nil {
		return nil, err
	}
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.UseNumber()
	var state map[string]any
	if err := decoder.Decode(&state); err != nil || state == nil || decoder.Decode(new(any)) != io.EOF {
		return nil, errors.New("state probe must return one JSON object")
	}
	var failures []Failure
	for _, rule := range r.cfg.Assertions {
		var node any = state
		for _, segment := range strings.Split(rule.Field, ".") {
			object, _ := node.(map[string]any)
			node = object[segment]
		}
		number, ok := node.(json.Number)
		if !ok {
			return nil, fmt.Errorf("state probe field %s is missing or needs a JSON integer", rule.Field)
		}
		actual, err := number.Int64()
		if err != nil {
			return nil, fmt.Errorf("state probe field %s needs a signed 64-bit JSON integer", rule.Field)
		}
		expected := int64(*rule.Value)
		if rule.Op == "eq" && actual != expected || rule.Op == "lte" && actual > expected ||
			rule.Op == "gte" && actual < expected {
			failures = append(failures, Failure{rule.Name, rule.Field, rule.Op, expected, actual})
		}
	}
	return failures, nil
}

func (r *Runner) request(ctx context.Context, label, method, path string, body []byte, read bool) ([]byte, int, error) {
	req, err := http.NewRequestWithContext(ctx, method, r.cfg.Origin+path, bytes.NewReader(body))
	if err != nil {
		return nil, 0, fmt.Errorf("invalid %s request path", label)
	}
	if method == http.MethodPost && body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if read {
		req.Header.Set("Accept", "application/json")
	}
	res, err := r.client.Do(req)
	switch {
	case errors.Is(err, context.Canceled):
		return nil, 0, fmt.Errorf("%s request canceled", label)
	case errors.Is(err, context.DeadlineExceeded):
		return nil, 0, fmt.Errorf("%s request timed out; check application health or adjust timeout", label)
	case err != nil:
		return nil, 0, fmt.Errorf("%s unreachable; start the application and check the configured port", label)
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode > 299 {
		return nil, res.StatusCode, fmt.Errorf("%s returned HTTP %d; check the route and application logs", label, res.StatusCode)
	}
	if !read {
		return nil, res.StatusCode, nil
	}
	data, err := config.ReadBounded(res.Body, config.MaxStateBytes)
	if err != nil {
		return nil, res.StatusCode, fmt.Errorf("cannot read %s response within the timeout and 256 KiB limit", label)
	}
	return data, res.StatusCode, nil
}
