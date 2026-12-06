// Package config loads and validates versioned, local-only test scenarios.
package config

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"
)

const (
	MaxEvents       = 32
	MaxFixtureBytes = 256 << 10
	MaxConfigBytes  = 128 << 10
	MaxStateBytes   = 256 << 10
	maxAssertions   = 32
)

var identifier = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_-]{0,63}$`)

type Event struct {
	ID      string `yaml:"id"`
	Fixture string `yaml:"fixture,omitempty"`
	Payload string `yaml:"payload,omitempty"`
	Body    []byte `yaml:"-"`
}

type Assertion struct {
	Name  string   `yaml:"name" json:"name"`
	Field string   `yaml:"field" json:"field"`
	Op    string   `yaml:"op" json:"op"`
	Value *Integer `yaml:"value" json:"value"`
}

type Integer int64

func (i *Integer) UnmarshalYAML(node *yaml.Node) error {
	if node.ShortTag() != "!!int" {
		return errors.New("assertion value must be an integer")
	}
	var value int64
	if err := node.Decode(&value); err != nil {
		return errors.New("assertion value must fit in a signed 64-bit integer")
	}
	*i = Integer(value)
	return nil
}

type Config struct {
	Version    int           `yaml:"version"`
	Name       string        `yaml:"name"`
	Provider   string        `yaml:"provider,omitempty"`
	Target     string        `yaml:"target"`
	Webhook    string        `yaml:"webhook"`
	Reset      string        `yaml:"reset"`
	Observe    string        `yaml:"observe"`
	Timeout    string        `yaml:"timeout,omitempty"`
	Events     []Event       `yaml:"events"`
	Faults     []string      `yaml:"faults,flow"`
	Assertions []Assertion   `yaml:"assertions"`
	Report     string        `yaml:"report,omitempty"`
	Origin     string        `yaml:"-"`
	Deadline   time.Duration `yaml:"-"`
}

func Load(path string) (*Config, error) {
	data, err := ReadRegularFile(path, MaxConfigBytes)
	if err != nil {
		return nil, fmt.Errorf("read scenario: %w", err)
	}
	return Parse(data, filepath.Dir(path))
}

func Parse(data []byte, dir string) (*Config, error) {
	if len(data) > MaxConfigBytes {
		return nil, errors.New("scenario exceeds 128 KiB")
	}
	cfg := Config{Provider: "generic", Timeout: "2s", Report: "text"}
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	decoder.KnownFields(true)
	if err := decoder.Decode(&cfg); err != nil {
		return nil, fmt.Errorf("invalid scenario YAML: %w", err)
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return nil, errors.New("scenario must contain exactly one YAML document")
	}
	if err := cfg.validate(); err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, fmt.Errorf("open scenario directory: %w", err)
	}
	defer root.Close()
	for i := range cfg.Events {
		if err := cfg.Events[i].load(root); err != nil {
			return nil, err
		}
	}
	return &cfg, nil
}

func (c *Config) validate() error {
	if c.Version != 1 {
		return errors.New("set scenario version to 1")
	}
	if !identifier.MatchString(c.Name) {
		return errors.New("name must be a short identifier using letters, digits, underscores or hyphens, beginning with a letter or underscore")
	}
	if c.Provider != "generic" {
		return errors.New("unsupported provider: use generic with a disposable HTTP webhook")
	}
	origin, err := LoopbackOrigin(c.Target)
	if err != nil {
		return err
	}
	c.Origin = origin
	paths := []string{c.Webhook, c.Reset, c.Observe}
	for i, route := range []string{"webhook", "reset", "observe"} {
		if !validRoute(paths[i]) {
			return fmt.Errorf("%s must be a path like /test/state on the local target", route)
		}
	}
	if c.Webhook == c.Reset || c.Webhook == c.Observe || c.Reset == c.Observe {
		return errors.New("webhook, reset and observe must use distinct routes")
	}
	timeout, err := time.ParseDuration(c.Timeout)
	if err != nil || timeout < time.Millisecond || timeout > 10*time.Second {
		return errors.New("timeout must be a duration between 1ms and 10s")
	}
	c.Deadline = timeout
	if !slices.Contains([]string{"text", "json", "junit"}, c.Report) {
		return errors.New("report must be text, json or junit")
	}
	if len(c.Events) == 0 || len(c.Events) > MaxEvents {
		return fmt.Errorf("events must contain between 1 and %d entries", MaxEvents)
	}
	if len(c.Faults) == 0 || len(c.Faults) > 2 {
		return errors.New("select duplicate, reorder, or both in faults")
	}
	for i, fault := range c.Faults {
		if fault != "duplicate" && fault != "reorder" || slices.Contains(c.Faults[:i], fault) {
			return errors.New("faults accepts duplicate and reorder at most once each")
		}
		if fault == "reorder" && len(c.Events) < 2 {
			return errors.New("reorder needs at least two events")
		}
	}
	seen := make(map[string]bool)
	for _, event := range c.Events {
		if !identifier.MatchString(event.ID) || seen[event.ID] {
			return errors.New("event IDs must be unique short identifiers")
		}
		seen[event.ID] = true
	}
	if len(c.Assertions) == 0 || len(c.Assertions) > maxAssertions {
		return fmt.Errorf("assertions must contain between 1 and %d entries", maxAssertions)
	}
	clear(seen)
	for _, assertion := range c.Assertions {
		if !identifier.MatchString(assertion.Name) || seen[assertion.Name] {
			return errors.New("assertion names must be unique short identifiers")
		}
		seen[assertion.Name] = true
		if len(assertion.Field) > 256 {
			return fmt.Errorf("assertion %s: field exceeds 256 bytes", assertion.Name)
		}
		for _, segment := range strings.Split(assertion.Field, ".") {
			if !identifier.MatchString(segment) {
				return fmt.Errorf("assertion %s: field must be a dotted object path like order.fulfillments", assertion.Name)
			}
		}
		if !slices.Contains([]string{"eq", "lte", "gte"}, assertion.Op) || assertion.Value == nil {
			return fmt.Errorf("assertion %s: specify eq, lte or gte and an integer value", assertion.Name)
		}
	}
	return nil
}

// LoopbackOrigin eliminates DNS, URL credentials and accidental remote targets.
func LoopbackOrigin(value string) (string, error) {
	bad := errors.New("target must be an http loopback origin with an explicit port, such as http://127.0.0.1:8080")
	parsed, err := url.Parse(value)
	if err != nil || parsed.Scheme != "http" || parsed.User != nil || parsed.Opaque != "" ||
		parsed.RawQuery != "" || parsed.ForceQuery || strings.Contains(value, "#") ||
		(parsed.EscapedPath() != "" && parsed.EscapedPath() != "/") {
		return "", bad
	}
	host, port, err := net.SplitHostPort(parsed.Host)
	if err != nil {
		return "", bad
	}
	n, err := strconv.Atoi(port)
	if err != nil || n < 1 || n > 65535 || strconv.Itoa(n) != port {
		return "", bad
	}
	if strings.EqualFold(host, "localhost") {
		host = "127.0.0.1"
	}
	ip, err := netip.ParseAddr(host)
	if err != nil || !ip.IsLoopback() || ip.Zone() != "" {
		return "", bad
	}
	return "http://" + net.JoinHostPort(ip.String(), port), nil
}

func validRoute(path string) bool {
	if len(path) > 512 || !strings.HasPrefix(path, "/") ||
		strings.ContainsAny(path, "?#\\%\r\n\t ") || strings.HasPrefix(path, "//") {
		return false
	}
	for _, r := range path {
		if r < 0x20 || r == 0x7f {
			return false
		}
	}
	for _, segment := range strings.Split(path, "/") {
		if segment == "." || segment == ".." {
			return false
		}
	}
	return true
}

func (e *Event) load(root *os.Root) error {
	if (e.Fixture == "") == (e.Payload == "") {
		return fmt.Errorf("event %s: specify exactly one fixture or inline payload", e.ID)
	}
	body := []byte(e.Payload)
	if e.Fixture != "" {
		if !filepath.IsLocal(e.Fixture) {
			return fmt.Errorf("event %s: fixture must be inside the scenario directory", e.ID)
		}
		info, err := root.Stat(e.Fixture)
		if err != nil || !info.Mode().IsRegular() {
			return fmt.Errorf("event %s: fixture is missing, outside the scenario directory or not a regular file", e.ID)
		}
		file, err := root.Open(e.Fixture)
		if err != nil {
			return fmt.Errorf("event %s: cannot open fixture in scenario directory", e.ID)
		}
		defer file.Close()
		body, err = ReadBounded(file, MaxFixtureBytes)
		if err != nil {
			return fmt.Errorf("event %s: cannot read fixture within 256 KiB", e.ID)
		}
	}
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) == 0 || len(body) > MaxFixtureBytes || trimmed[0] != '{' || !json.Valid(body) {
		return fmt.Errorf("event %s: fixture must be a JSON object within 256 KiB", e.ID)
	}
	e.Body = body
	return nil
}

// Digest binds replay to the test contract and exact fixture bytes. The port
// can change when the runner starts another instance of the same application.
func (c *Config) Digest() string {
	type fixture struct {
		ID   string
		Hash [32]byte
	}
	fixtures := make([]fixture, 0, len(c.Events))
	for _, event := range c.Events {
		fixtures = append(fixtures, fixture{event.ID, sha256.Sum256(event.Body)})
	}
	faults := slices.Clone(c.Faults)
	slices.Sort(faults)
	contract := struct {
		Version                 int
		Provider, Name          string
		Webhook, Reset, Observe string
		Timeout                 time.Duration
		Fixtures                []fixture
		Faults                  []string
		Assertions              []Assertion
	}{c.Version, c.Provider, c.Name, c.Webhook, c.Reset, c.Observe, c.Deadline, fixtures, faults, c.Assertions}
	// All fields have a total JSON encoding by construction.
	data, _ := json.Marshal(contract)
	return fmt.Sprintf("%x", sha256.Sum256(data))
}

func ReadRegularFile(path string, limit int64) ([]byte, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("expected a regular file")
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return ReadBounded(file, limit)
}

func ReadBounded(r io.Reader, limit int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("input exceeds %d bytes", limit)
	}
	return data, nil
}
