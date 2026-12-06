package config_test

import (
	"strings"
	"testing"

	"invar/internal/config"
	"invar/internal/demotarget"
)

func TestRejectInvalidScenario(t *testing.T) {
	for _, test := range []struct {
		name, old, replacement, want string
	}{
		{"unknown field", "version: 1", "version: 1\nunknown: true", "unknown"},
		{"second document", "version: 1", "version: 1\n---\nversion: 1", "exactly one"},
		{"fraction assertion", "value: 1", "value: 1.9", "integer"},
		{"overflow assertion", "value: 1", "value: 9223372036854775808", "signed 64-bit"},
		{"missing assertion value", "value: 1", "value: null", "integer"},
		{"outside fixture", "payload: '{\"id\":\"request\",\"revision\":1,\"fulfill\":true}'", "fixture: ../events.json", "inside"},
		{"remote target", "http://127.0.0.1:8080", "http://192.0.2.1:8080", "loopback"},
		{"redirect route", "webhook: /webhook", "webhook: //remote.example", "path"},
		{"missing reset", "reset: /test/reset\n", "", "reset"},
	} {
		t.Run(test.name, func(t *testing.T) {
			input := strings.Replace(demotarget.Template, test.old, test.replacement, 1)
			_, err := config.Parse([]byte(input), t.TempDir())
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("wanted %q error, got %v", test.want, err)
			}
		})
	}
}

func FuzzParse(f *testing.F) {
	dir := f.TempDir()
	f.Add([]byte(demotarget.Template))
	f.Add([]byte("version: [1]\n"))
	f.Add([]byte(strings.Replace(demotarget.Template, "value: 1", "value: 1.5", 1)))
	f.Fuzz(func(t *testing.T, yaml []byte) {
		cfg, err := config.Parse(yaml, dir)
		if err == nil && (cfg.Version != 1 || len(cfg.Events) == 0 || len(cfg.Assertions) == 0) {
			t.Fatal("accepted scenario lacks a verified history or oracle")
		}
	})
}
