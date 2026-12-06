package simulation_test

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

type simulation struct {
	acceptStale   bool
	repeatPayment bool
	refuseReset   bool
	rejectEarly   bool
	malformed     bool
}

// checkout implements the application state independently from the demo and
// retains an HTTP trace across resets so the test can verify actual requests.
type checkout struct {
	mode     simulation
	mu       sync.Mutex
	trace    []string
	revision int
	payments int
}

func (app *checkout) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	app.mu.Lock()
	defer app.mu.Unlock()
	switch {
	case r.Method == http.MethodPost && r.URL.Path == "/reset":
		app.trace = append(app.trace, "reset")
		if app.mode.refuseReset {
			w.WriteHeader(http.StatusConflict)
			return
		}
		app.revision, app.payments = 0, 0
		w.WriteHeader(http.StatusNoContent)
	case r.Method == http.MethodPost && r.URL.Path == "/webhook":
		var event struct {
			ID       string
			Revision int
		}
		if err := json.NewDecoder(r.Body).Decode(&event); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		app.trace = append(app.trace, event.ID)
		if app.mode.rejectEarly && event.ID == "shipped" && app.revision == 0 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		if app.mode.acceptStale || event.Revision > app.revision {
			app.revision = event.Revision
		}
		if event.ID == "paid" && (app.mode.repeatPayment || app.payments == 0) {
			app.payments++
		}
		w.WriteHeader(http.StatusOK)
	case r.Method == http.MethodGet && r.URL.Path == "/state":
		app.trace = append(app.trace, "state")
		w.Header().Set("Content-Type", "application/json")
		if app.mode.malformed {
			fmt.Fprint(w, `{"order":`)
			return
		}
		fmt.Fprintf(w, `{"order":{"revision":%d,"payments":%d}}`, app.revision, app.payments)
	default:
		http.NotFound(w, r)
	}
}

func (app *checkout) assertTrace(t *testing.T, want []string) {
	t.Helper()
	app.mu.Lock()
	defer app.mu.Unlock()
	if !slices.Equal(app.trace, want) {
		t.Fatalf("actual HTTP trace:\n%v\nwant:\n%v", app.trace, want)
	}
}

type deliveryCase struct {
	ID         string
	Deliveries []string
}

type failure struct {
	Assertion string
	Expected  int
	Observed  int
}

type result struct {
	Case     deliveryCase
	Statuses []int `json:"http_statuses"`
	Failures []failure
	Error    string `json:"execution_error"`
	Artifact string
}

var plans = []deliveryCase{
	{"ordered", []string{"placed", "paid", "shipped"}},
	{"reversed", []string{"shipped", "paid", "placed"}},
	{"duplicate-placed", []string{"placed", "placed", "paid", "shipped"}},
	{"duplicate-paid", []string{"placed", "paid", "paid", "shipped"}},
	{"duplicate-shipped", []string{"placed", "paid", "shipped", "shipped"}},
}

func TestCheckoutSimulations(t *testing.T) {
	binary := buildCLI(t)
	for _, tc := range []struct {
		name     string
		mode     simulation
		wantExit int
		budget   int
		badCase  string
		failure  failure
	}{
		{name: "reordered_stale_event", mode: simulation{acceptStale: true}, wantExit: 1, badCase: "reversed", failure: failure{"latest_revision", 30, 10}},
		{name: "duplicate_payment", mode: simulation{repeatPayment: true}, wantExit: 1, badCase: "duplicate-paid", failure: failure{"one_payment", 1, 2}},
		{name: "corrected_receiver"},
		{name: "bounded_case_budget", budget: 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app, scenario, dir := startCheckout(t, tc.mode)
			results := runScenario(t, binary, scenario, dir, tc.wantExit, tc.budget)
			wantPlans := plans
			if tc.budget > 0 {
				wantPlans = plans[:tc.budget]
			}
			checkPlans(t, results, wantPlans)
			app.assertTrace(t, completeTrace(wantPlans))
			for _, result := range results {
				if result.Error != "" || !allOK(result) {
					t.Fatalf("expected only successful deliveries for %s: %+v", result.Case.ID, result)
				}
				if result.Case.ID == tc.badCase {
					checkFailure(t, result, tc.failure)
				} else if len(result.Failures) > 0 || result.Artifact != "" {
					t.Fatalf("unexpected business failure for %s: %+v", result.Case.ID, result)
				}
			}
			wantArtifacts := 0
			if tc.badCase != "" {
				wantArtifacts = 1
			}
			checkArtifactCount(t, dir, wantArtifacts)
		})
	}

	for _, tc := range []struct {
		name        string
		mode        simulation
		wantPlans   []deliveryCase
		wantTrace   []string
		wantStatus  []int
		wantMessage string
	}{
		{"reset_refused", simulation{refuseReset: true}, plans[:1], []string{"reset"}, nil, "reset returned HTTP 409"},
		{"webhook_rejected_after_ordered_control", simulation{rejectEarly: true}, plans[:2], append(completeTrace(plans[:1]), "reset", "shipped"), []int{503}, "webhook returned HTTP 503"},
		{"malformed_probe", simulation{malformed: true}, plans[:1], completeTrace(plans[:1]), []int{200, 200, 200}, "state probe must return one JSON object"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app, scenario, dir := startCheckout(t, tc.mode)
			results := runScenario(t, binary, scenario, dir, 2, 0)
			checkPlans(t, results, tc.wantPlans)
			app.assertTrace(t, tc.wantTrace)
			for _, result := range results[:len(results)-1] {
				if result.Error != "" || !allOK(result) {
					t.Fatalf("expected a passing control: %+v", result)
				}
			}
			last := results[len(results)-1]
			if !strings.Contains(last.Error, tc.wantMessage) || !slices.Equal(last.Statuses, tc.wantStatus) {
				t.Fatalf("unexpected execution error: %+v", last)
			}
			for _, result := range results {
				if len(result.Failures) != 0 || result.Artifact != "" {
					t.Fatalf("execution error reported as a business failure: %+v", result)
				}
			}
			checkArtifactCount(t, dir, 0)
		})
	}
}

func TestSimulationReplay(t *testing.T) {
	binary := buildCLI(t)
	_, scenario, dir := startCheckout(t, simulation{acceptStale: true})
	results := runScenario(t, binary, scenario, dir, 1, 2)
	checkPlans(t, results, plans[:2])
	artifact := results[1].Artifact
	// Use the same scenario contract and bytes with a fresh target on another
	// port. Only the receiver's treatment of stale updates changes.
	corrected, fixedScenario, _ := startCheckout(t, simulation{})
	stdout := runCLI(t, binary, 0, "replay", artifact, "--scenario", fixedScenario, "--format", "json")
	replayed := readResults(t, stdout)
	checkPlans(t, replayed, plans[1:2])
	corrected.assertTrace(t, completeTrace(plans[1:2]))
	if replayed[0].Error != "" || len(replayed[0].Failures) != 0 || !allOK(replayed[0]) {
		t.Fatalf("corrected receiver did not pass the saved sequence: %+v", replayed[0])
	}

	var report struct {
		Tests    int `xml:"tests,attr"`
		Failures int `xml:"failures,attr"`
		Errors   int `xml:"errors,attr"`
		Case     struct {
			Name    string `xml:"name,attr"`
			Failure string `xml:"failure"`
		} `xml:"testcase"`
	}
	stdout = runCLI(t, binary, 0, "report", artifact, "--format", "junit")
	if err := xml.Unmarshal(stdout, &report); err != nil {
		t.Fatalf("parse JUnit report: %v", err)
	}
	if report.Tests != 1 || report.Failures != 1 || report.Errors != 0 || report.Case.Name != "reversed" ||
		!strings.Contains(report.Case.Failure, "latest_revision") {
		t.Fatalf("JUnit report did not preserve the original failure:\n%s", stdout)
	}
}

func buildCLI(t *testing.T) string {
	t.Helper()
	goName, binaryName := "go", "invar"
	if runtime.GOOS == "windows" {
		goName += ".exe"
		binaryName += ".exe"
	}
	binary := filepath.Join(t.TempDir(), binaryName)
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, filepath.Join(runtime.GOROOT(), "bin", goName), "build", "-o", binary, "./cmd/invar")
	cmd.Dir = "../.."
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build Invar CLI: %v\n%s", err, output)
	}
	return binary
}

func startCheckout(t *testing.T, mode simulation) (*checkout, string, string) {
	t.Helper()
	app := &checkout{mode: mode}
	server := httptest.NewServer(app)
	t.Cleanup(server.Close)
	template, err := os.ReadFile("testdata/checkout.yaml")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	scenario := filepath.Join(dir, "checkout.yaml")
	yaml := strings.Replace(string(template), "http://127.0.0.1:8080", server.URL, 1)
	if err := os.WriteFile(scenario, []byte(yaml), 0600); err != nil {
		t.Fatal(err)
	}
	return app, scenario, dir
}

func runScenario(t *testing.T, binary, scenario, dir string, exit, budget int) []result {
	t.Helper()
	stdout := runCLI(t, binary, exit, "run", scenario, "--artifact-dir", dir, "--format", "json", "--cases", strconv.Itoa(budget))
	return readResults(t, stdout)
}

func runCLI(t *testing.T, binary string, wantExit int, args ...string) []byte {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	stdout, err := exec.CommandContext(ctx, binary, args...).Output()
	if err == nil && wantExit == 0 {
		return stdout
	}
	var status *exec.ExitError
	if !errors.As(err, &status) {
		t.Fatalf("run %v: %v\n%s", args, err, stdout)
	}
	if status.ExitCode() != wantExit {
		t.Fatalf("run %v: exit %d, want %d\n%s\n%s", args, status.ExitCode(), wantExit, stdout, status.Stderr)
	}
	return stdout
}

func readResults(t *testing.T, data []byte) []result {
	t.Helper()
	var report struct {
		Version int
		Cases   []result
	}
	if err := json.Unmarshal(data, &report); err != nil || report.Version != 1 {
		t.Fatalf("expected a version 1 JSON report: %v\n%s", err, data)
	}
	return report.Cases
}

func checkPlans(t *testing.T, results []result, want []deliveryCase) {
	t.Helper()
	if len(results) != len(want) {
		t.Fatalf("got %d results, want %d: %+v", len(results), len(want), results)
	}
	for i, result := range results {
		if !reflect.DeepEqual(result.Case, want[i]) {
			t.Fatalf("case %d = %+v, want %+v", i, result.Case, want[i])
		}
	}
}

func checkFailure(t *testing.T, got result, want failure) {
	t.Helper()
	if len(got.Failures) != 1 || got.Failures[0] != want || got.Artifact == "" {
		t.Fatalf("unexpected assertion failure: %+v, want %+v", got, want)
	}
	data, err := os.ReadFile(got.Artifact)
	if err != nil {
		t.Fatal(err)
	}
	var record struct {
		Profile string
		Result  result
	}
	if err := json.Unmarshal(data, &record); err != nil {
		t.Fatalf("parse failure artifact: %v", err)
	}
	got.Artifact = ""
	if record.Profile != "local" || !reflect.DeepEqual(record.Result, got) {
		t.Fatalf("saved failure differs from JSON report: got %+v, want %+v", record.Result, got)
	}
}

func checkArtifactCount(t *testing.T, dir string, want int) {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(dir, "failure-*.json"))
	if err != nil || len(files) != want {
		t.Fatalf("found artifacts %v, want %d: %v", files, want, err)
	}
}

func completeTrace(cases []deliveryCase) []string {
	var trace []string
	for _, plan := range cases {
		trace = append(trace, "reset")
		trace = append(trace, plan.Deliveries...)
		trace = append(trace, "state")
	}
	return trace
}

func allOK(result result) bool {
	if len(result.Statuses) != len(result.Case.Deliveries) {
		return false
	}
	for _, status := range result.Statuses {
		if status != http.StatusOK {
			return false
		}
	}
	return true
}
