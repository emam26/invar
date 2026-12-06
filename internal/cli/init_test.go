package cli

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"invar/internal/config"
)

func TestInitTemplateAndNoOverwrite(t *testing.T) {
	path := filepath.Join(t.TempDir(), "local scenario.yaml")
	command := initCommand()
	command.SetArgs([]string{"--output", path})
	var output bytes.Buffer
	command.SetOut(&output)
	if err := command.Execute(); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Events) != 2 || cfg.Provider != "generic" {
		t.Fatalf("unexpected template scenario: %#v", cfg)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	command = initCommand()
	command.SetArgs([]string{"--output", path})
	command.SetOut(&output)
	command.SetErr(&output)
	if err := command.Execute(); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("expected overwrite refusal, got %v", err)
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Fatal("existing scenario was modified")
	}
}

func TestInitInteractive(t *testing.T) {
	dir := t.TempDir()
	fixtures := []string{"new order.json", "fulfilled order.json"}
	for _, fixture := range fixtures {
		if err := os.WriteFile(filepath.Join(dir, fixture), []byte(`{"id":"synthetic"}`), 0600); err != nil {
			t.Fatal(err)
		}
	}
	path := filepath.Join(dir, "local.yaml")
	input := strings.Join([]string{
		"orders", "generic", "http://127.0.0.1:8123", "/events", "/reset", "/orders",
		fixtures[0], fixtures[1], "", "",
		"one_fulfillment", "order.fulfillment_count", "lte", "1", "json",
	}, "\n") + "\n"
	var output bytes.Buffer
	command := initCommand()
	command.SetArgs([]string{"--interactive", "-o", path})
	command.SetIn(strings.NewReader(input))
	command.SetOut(&output)
	command.SetErr(&output)
	if err := command.Execute(); err != nil {
		t.Fatalf("initialize scenario: %v\n%s", err, &output)
	}

	cfg, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Origin != "http://127.0.0.1:8123" || cfg.Webhook != "/events" ||
		cfg.Reset != "/reset" || cfg.Observe != "/orders" || cfg.Report != "json" {
		t.Fatalf("wizard did not preserve scenario settings: %#v", cfg)
	}
	if len(cfg.Events) != 2 || cfg.Events[1].Fixture != fixtures[1] ||
		!slices.Equal(cfg.Faults, []string{"duplicate", "reorder"}) {
		t.Fatalf("wizard did not preserve fixture order and fault defaults: %#v", cfg)
	}
	rule := cfg.Assertions[0]
	if rule.Name != "one_fulfillment" || rule.Field != "order.fulfillment_count" || rule.Op != "lte" || *rule.Value != 1 {
		t.Fatalf("unexpected assertion: %#v", rule)
	}
}

func TestInitInteractiveDoesNotWriteInvalidScenario(t *testing.T) {
	path := filepath.Join(t.TempDir(), "local.yaml")
	input := strings.Join([]string{
		"", "", "", "", "", "",
		"missing.json", "", "",
		"", "order.fulfillment_count", "", "1", "",
	}, "\n") + "\n"
	command := initCommand()
	command.SetArgs([]string{"--interactive", "--output", path})
	command.SetIn(strings.NewReader(input))
	command.SetOut(&bytes.Buffer{})
	command.SetErr(&bytes.Buffer{})
	if err := command.Execute(); err == nil || !strings.Contains(err.Error(), "fixture is missing") {
		t.Fatalf("expected missing fixture error, got %v", err)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("invalid scenario should not create %s, stat result %v", path, err)
	}
}
