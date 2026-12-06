package simulation_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

type comparisonTool string

const (
	compareInvar comparisonTool = "Invar"
	compareHurl  comparisonTool = "Hurl"
	compareGo    comparisonTool = "Go"
	replayTrials                = 15
)

type comparisonStage struct {
	name     string
	revision int
	cases    []deliveryCase
}

type comparisonCounts struct {
	Passes int `json:"passes"`
	Fails  int `json:"assertion_failures"`
}

type comparisonOutput struct {
	text    string
	elapsed time.Duration
}

// TestCheckoutComparison is opt-in so normal CI needs no external executable.
func TestCheckoutComparison(t *testing.T) {
	hurl := os.Getenv("INVAR_COMPARE_HURL")
	if hurl == "" {
		t.Skip("set INVAR_COMPARE_HURL to run the matched comparison")
	}
	hurl, err := filepath.Abs(hurl)
	if err != nil {
		t.Fatal(err)
	}
	hurlEnv := []string{"XDG_CONFIG_HOME=" + t.TempDir()}
	invar := buildCLI(t)
	native, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	data, err := filepath.Abs("comparison_data")
	if err != nil {
		t.Fatal(err)
	}
	stages := []comparisonStage{
		{"base", 30, plans},
		{"extended", 40, []deliveryCase{
			{"ordered", []string{"placed", "paid", "shipped", "delivered"}},
			{"reversed", []string{"delivered", "shipped", "paid", "placed"}},
			{"duplicate-placed", []string{"placed", "placed", "paid", "shipped", "delivered"}},
			{"duplicate-paid", []string{"placed", "paid", "paid", "shipped", "delivered"}},
			{"duplicate-shipped", []string{"placed", "paid", "shipped", "shipped", "delivered"}},
			{"duplicate-delivered", []string{"placed", "paid", "shipped", "delivered", "delivered"}},
		}},
	}
	evidence := struct {
		Platform    string                              `json:"platform"`
		Versions    map[comparisonTool]string           `json:"versions"`
		Correctness map[comparisonTool]comparisonCounts `json:"matched_cases"`
		ReplayMS    map[comparisonTool][]float64        `json:"replay_ms"`
	}{
		Platform: runtime.GOOS + "/" + runtime.GOARCH,
		Versions: map[comparisonTool]string{
			compareInvar: strings.TrimSpace(comparisonCommand(t, nil, 0, invar, "version").text),
			compareHurl:  strings.TrimSpace(strings.SplitN(comparisonCommand(t, hurlEnv, 0, hurl, "--version").text, "\n", 2)[0]),
			compareGo:    runtime.Version(),
		},
		Correctness: make(map[comparisonTool]comparisonCounts),
		ReplayMS:    make(map[comparisonTool][]float64),
	}
	var savedReversal string
	savedDir := t.TempDir()
	for _, stage := range stages {
		t.Run(stage.name, func(t *testing.T) {
			for _, profile := range []struct {
				name, caseID string
				mode         simulation
				failure      failure
			}{
				{name: "corrected"},
				{"stale", "reversed", simulation{acceptStale: true}, failure{"latest_revision", stage.revision, 10}},
				{"duplicate", "duplicate-paid", simulation{repeatPayment: true}, failure{"one_payment", 1, 2}},
			} {
				t.Run(profile.name, func(t *testing.T) {
					for _, tool := range []comparisonTool{compareInvar, compareHurl, compareGo} {
						app, server := comparisonCheckout(t, profile.mode)
						count := evidence.Correctness[tool]
						if tool == compareInvar {
							scenario, dir := comparisonScenario(t, data, stage.name, server.URL)
							if stage.name == "extended" && profile.name == "stale" {
								dir = savedDir
							}
							code := 0
							if profile.caseID != "" {
								code = 1
							}
							results := runScenario(t, invar, scenario, dir, code, 0)
							checkPlans(t, results, stage.cases)
							for _, got := range results {
								if got.Error != "" || !allOK(got) {
									t.Fatalf("Invar result: %+v", got)
								}
								if got.Case.ID == profile.caseID {
									checkFailure(t, got, profile.failure)
									if stage.name == "extended" && profile.name == "stale" {
										savedReversal = got.Artifact
									}
									count.Fails++
								} else {
									if len(got.Failures) != 0 || got.Artifact != "" {
										t.Fatalf("unexpected Invar failure: %+v", got)
									}
									count.Passes++
								}
							}
							checkArtifactCount(t, dir, code)
						} else {
							for i, plan := range stage.cases {
								failed := plan.ID == profile.caseID
								if tool == compareHurl {
									runHurlCase(t, hurlEnv, hurl, data, stage.name, server.URL, i, plan.ID, failed, profile.failure)
								} else {
									runNativeCase(t, native, stage.name, server.URL, plan.ID, failed, profile.failure)
								}
								if failed {
									count.Fails++
								} else {
									count.Passes++
								}
							}
						}
						evidence.Correctness[tool] = count
						app.assertTrace(t, completeTrace(stage.cases))
						server.Close()
					}
				})
			}
		})
	}
	if savedReversal == "" || t.Failed() {
		t.Fatal("matched correctness is required before replay measurements")
	}
	reversal := stages[1].cases[1:2]
	staleFailure := failure{"latest_revision", 40, 10}
	doReplay := func(tool comparisonTool, stale bool) float64 {
		app, server := comparisonCheckout(t, simulation{acceptStale: stale})
		defer server.Close()
		var scenario string
		if tool == compareInvar {
			scenario, _ = comparisonScenario(t, data, "extended", server.URL)
		}
		var elapsed time.Duration
		switch tool {
		case compareInvar:
			code := 0
			if stale {
				code = 1
			}
			out := comparisonCommand(t, nil, code, invar, "replay", savedReversal, "--scenario", scenario, "--format", "json")
			elapsed = out.elapsed
			results := readResults(t, []byte(out.text))
			checkPlans(t, results, reversal)
			got := results[0]
			if !allOK(got) || got.Error != "" || (stale && !slices.Equal(got.Failures, []failure{staleFailure})) ||
				(!stale && len(got.Failures) != 0) {
				t.Fatalf("unexpected Invar replay: %+v", got)
			}
		case compareHurl:
			elapsed = runHurlCase(t, hurlEnv, hurl, data, "extended", server.URL, 1, "reversed", stale, staleFailure)
		case compareGo:
			elapsed = runNativeCase(t, native, "extended", server.URL, "reversed", stale, staleFailure)
		}
		app.assertTrace(t, completeTrace(reversal))
		return float64(elapsed) / float64(time.Millisecond)
	}
	tools := []comparisonTool{compareInvar, compareHurl, compareGo}
	for _, tool := range tools {
		doReplay(tool, false)
		doReplay(tool, true)
	}
	for i := range replayTrials {
		for j := range tools {
			tool := tools[(i+j)%len(tools)]
			evidence.ReplayMS[tool] = append(evidence.ReplayMS[tool], doReplay(tool, true))
		}
	}
	out, err := json.MarshalIndent(evidence, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if path := os.Getenv("INVAR_COMPARE_OUTPUT"); path != "" {
		if err := os.WriteFile(path, append(out, '\n'), 0600); err != nil {
			t.Fatal(err)
		}
	}
	t.Log(string(out))
}

func comparisonCheckout(t *testing.T, mode simulation) (*checkout, *httptest.Server) {
	t.Helper()
	app := &checkout{mode: mode}
	server := httptest.NewServer(app)
	t.Cleanup(server.Close)
	return app, server
}

func comparisonScenario(t *testing.T, data, stage, origin string) (scenario, dir string) {
	t.Helper()
	dir = t.TempDir()
	fixtures := filepath.Join(dir, "fixtures")
	if err := os.Mkdir(fixtures, 0700); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"placed", "paid", "shipped", "delivered"} {
		name := id + ".json"
		payload, err := os.ReadFile(filepath.Join(data, "fixtures", name))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(fixtures, name), payload, 0600); err != nil {
			t.Fatal(err)
		}
	}
	template, err := os.ReadFile(filepath.Join(data, "invar-"+stage+".yaml"))
	if err != nil {
		t.Fatal(err)
	}
	scenario = filepath.Join(dir, "checkout.yaml")
	yaml := strings.Replace(string(template), "http://127.0.0.1:8080", origin, 1)
	if err := os.WriteFile(scenario, []byte(yaml), 0600); err != nil {
		t.Fatal(err)
	}
	return scenario, dir
}

func runHurlCase(t *testing.T, env []string, exe, data, stage, origin string, index int, caseID string, failed bool, want failure) time.Duration {
	t.Helper()
	dir := filepath.Join(data, "hurl", stage)
	path := filepath.Join(dir, fmt.Sprintf("%02d-%s.hurl", index+1, caseID))
	code := 0
	if failed {
		code = 4
	}
	out := comparisonCommand(t, env, code, exe, "--test", "--no-proxy", "*", "--max-time", "2s",
		"--file-root", data, "--variables-file", filepath.Join(dir, "expected.env"), "--variable", "base_url="+origin, path)
	if failed {
		field := map[string]string{"latest_revision": "$.order.revision", "one_payment": "$.order.payments"}[want.Assertion]
		if !strings.Contains(out.text, field) || !strings.Contains(out.text, "Assert failure") ||
			!strings.Contains(out.text, fmt.Sprintf("actual:   integer <%d>", want.Observed)) ||
			!strings.Contains(out.text, fmt.Sprintf("expected: integer <%d>", want.Expected)) {
			t.Fatalf("wrong Hurl assertion: %s", out.text)
		}
	}
	return out.elapsed
}

func runNativeCase(t *testing.T, exe, stage, origin, caseID string, failed bool, want failure) time.Duration {
	t.Helper()
	code := 0
	if failed {
		code = 1
	}
	env := []string{"INVAR_COMPARISON_ORIGIN=" + origin, "INVAR_COMPARISON_STAGE=" + stage}
	out := comparisonCommand(t, env, code, exe, "-test.v", "-test.run=^TestNativeCheckout$/^"+caseID+"$")
	line := "--- PASS: TestNativeCheckout/" + caseID + " ("
	if failed {
		line = "--- FAIL: TestNativeCheckout/" + caseID + " ("
		if !strings.Contains(out.text, fmt.Sprintf("%s: expected %d, observed %d", want.Assertion, want.Expected, want.Observed)) {
			t.Fatalf("wrong Go assertion: %s", out.text)
		}
	}
	if !strings.Contains(out.text, line) {
		t.Fatalf("missing expected Go subtest result %q: %s", line, out.text)
	}
	return out.elapsed
}

func comparisonCommand(t *testing.T, env []string, want int, exe string, args ...string) comparisonOutput {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, args...)
	inherited := os.Environ()
	if slices.ContainsFunc(env, func(entry string) bool { return strings.HasPrefix(entry, "XDG_CONFIG_HOME=") }) {
		inherited = slices.DeleteFunc(inherited, func(entry string) bool {
			return strings.HasPrefix(strings.ToUpper(entry), "HURL_")
		})
	}
	cmd.Env = append(inherited, env...)
	start := time.Now()
	out, err := cmd.CombinedOutput()
	result := comparisonOutput{text: string(out), elapsed: time.Since(start)}
	if err == nil && want == 0 {
		return result
	}
	var status *exec.ExitError
	if ctx.Err() != nil || !errors.As(err, &status) || status.ExitCode() != want {
		t.Fatalf("%s %v: expected exit %d, got %v\n%s", exe, args, want, err, out)
	}
	return result
}
