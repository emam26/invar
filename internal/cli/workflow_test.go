package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"invar/internal/artifact"
	"invar/internal/demotarget"
	"invar/internal/engine"
)

func TestDemoReplay(t *testing.T) {
	dir := t.TempDir()
	out := executeTest(t, 0, "demo", "--artifact-dir", dir)
	if strings.Count(out, "  FAIL ") != 2 || strings.Count(out, "  PASS ") != 6 {
		t.Fatalf("unexpected demo outcomes:\n%s", out)
	}
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	prefix := "Replay: "
	if runtime.GOOS == "windows" {
		prefix += "& "
	}
	if strings.Count(out, prefix+shellArg(executable)+" replay ") != 2 {
		t.Fatalf("expected copy-paste replay commands with the executable path:\n%s", out)
	}
	paths, err := filepath.Glob(filepath.Join(dir, "failure-*.json"))
	if err != nil || len(paths) != 2 {
		t.Fatalf("expected two replay artifacts, got %v, %v", paths, err)
	}
	for _, path := range paths {
		out := executeTest(t, 1, "replay", path, "--format", "json")
		var report struct{ Cases []engine.Result }
		if err := json.Unmarshal([]byte(out), &report); err != nil || len(report.Cases) != 1 ||
			len(report.Cases[0].Failures) != 1 {
			t.Fatalf("expected one replayed failure: %v, output %s", err, out)
		}
		original := report.Cases[0]
		corrected := executeTest(t, 0, "replay", path, "--format", "json", "--corrected")
		report.Cases = nil
		if err := json.Unmarshal([]byte(corrected), &report); err != nil || len(report.Cases) != 1 {
			t.Fatalf("expected one corrected replay result: %v, output %s", err, corrected)
		}
		pass := report.Cases[0]
		if pass.Case.ID != original.Case.ID || !slices.Equal(pass.Case.Deliveries, original.Case.Deliveries) ||
			!slices.Equal(pass.Statuses, original.Statuses) || len(pass.Failures) != 0 || pass.Error != "" {
			t.Fatalf("the same requests must pass on the corrected app: got %+v, original %+v", pass, original)
		}
		expectCorrectedReplayRejected(t, path, "--scenario", filepath.Join(dir, "unused.yaml"))
		junit := executeTest(t, 0, "report", path, "--format", "junit")
		if !strings.Contains(junit, `failures="1"`) {
			t.Fatalf("expected a JUnit failure, got %s", junit)
		}
	}
}

func TestLocalRunReplayAndProbe(t *testing.T) {
	var posts, gets atomic.Int32
	handler := demotarget.Handler(false)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			posts.Add(1)
		} else {
			gets.Add(1)
		}
		handler.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	dir := t.TempDir()
	scenario := filepath.Join(dir, "scenario with spaces.yaml")
	writeScenarioForTest(t, scenario, srv.URL, demotarget.Template)
	executeTest(t, 0, "run", scenario, "--dry-run")
	if posts.Load()+gets.Load() != 0 {
		t.Fatal("dry run made requests")
	}
	executeTest(t, 0, "doctor", scenario)
	if posts.Load() != 0 || gets.Load() != 1 {
		t.Fatal("doctor did not limit requests to exactly one read-only probe")
	}
	failures := filepath.Join(dir, "run failures")
	executeTest(t, 1, "run", scenario, "--artifact-dir", failures)
	paths, err := filepath.Glob(filepath.Join(failures, "failure-*.json"))
	if err != nil || len(paths) != 2 {
		t.Fatalf("expected two artifacts, got %v, %v", paths, err)
	}
	executeTest(t, 1, "replay", paths[0], "--scenario", scenario)
	expectCorrectedReplayRejected(t, paths[0])

	var correctedPosts atomic.Int32
	correctedHandler := demotarget.Handler(true)
	corrected := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			correctedPosts.Add(1)
		}
		correctedHandler.ServeHTTP(w, r)
	}))
	t.Cleanup(corrected.Close)
	writeScenarioForTest(t, scenario, corrected.URL, demotarget.Template)
	executeTest(t, 0, "replay", paths[0], "--scenario", scenario)

	before := correctedPosts.Load()
	changed := strings.Replace(demotarget.Template, `"revision":1`, `"revision":9`, 1)
	writeScenarioForTest(t, scenario, corrected.URL, changed)
	executeTest(t, 2, "replay", paths[0], "--scenario", scenario)
	if correctedPosts.Load() != before {
		t.Fatal("mismatched fixture bytes sent requests")
	}

	writeScenarioForTest(t, scenario, corrected.URL, demotarget.Template)
	record, err := artifact.Load(paths[0])
	if err != nil {
		t.Fatal(err)
	}
	record.Result.Case.Deliveries = []string{"request"}
	data, err := json.Marshal(record)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(paths[0], data, 0600); err != nil {
		t.Fatal(err)
	}
	executeTest(t, 2, "replay", paths[0], "--scenario", scenario)
	if correctedPosts.Load() != before {
		t.Fatal("tampered delivery sequence sent requests")
	}
}

func TestRunStopsAfterFailedOrderedControl(t *testing.T) {
	srv := httptest.NewServer(demotarget.Handler(false))
	t.Cleanup(srv.Close)
	dir := t.TempDir()
	scenario := filepath.Join(dir, "scenario.yaml")
	wrongExpectation := strings.Replace(demotarget.Template, "value: 1", "value: 3", 1)
	writeScenarioForTest(t, scenario, srv.URL, wrongExpectation)
	out := executeTest(t, 1, "run", scenario, "--artifact-dir", dir)
	if !strings.Contains(out, "FAIL ordered") || strings.Contains(out, "FAIL reversed") ||
		strings.Contains(out, "PASS reversed") || strings.Contains(out, "duplicate-request") {
		t.Fatalf("unexpected execution after failed control:\n%s", out)
	}
}

func writeScenarioForTest(t *testing.T, path, target, template string) {
	t.Helper()
	data := strings.Replace(template, "http://127.0.0.1:8080", target, 1)
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
}

func expectCorrectedReplayRejected(t *testing.T, artifactPath string, extraArgs ...string) {
	t.Helper()
	var out, stderr bytes.Buffer
	args := append([]string{"replay", artifactPath, "--corrected"}, extraArgs...)
	code := Execute(context.Background(), "test", args, strings.NewReader(""), &out, &stderr)
	if code != 2 || out.Len() != 0 || !strings.Contains(stderr.String(), "--corrected requires a bundled demo artifact") {
		t.Fatalf("%v: expected corrected-mode error, got exit %d\n%s\n%s", args, code, &out, &stderr)
	}
}

func executeTest(t *testing.T, want int, args ...string) string {
	t.Helper()
	var out, stderr bytes.Buffer
	if got := Execute(context.Background(), "test", args, strings.NewReader(""), &out, &stderr); got != want {
		t.Fatalf("%v: exit %d, want %d\n%s\n%s", args, got, want, &out, &stderr)
	}
	if want != 2 && stderr.Len() != 0 {
		t.Fatalf("unexpected diagnostic for %v: %s", args, &stderr)
	}
	return out.String()
}
