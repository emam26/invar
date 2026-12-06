// Package artifact stores failure records without copying application payloads.
package artifact

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"

	"invar/internal/config"
	"invar/internal/engine"
)

const (
	version = 1
	Local   = "local"
	Demo    = "demo-v1"
)

type Record struct {
	Version          int           `json:"version"`
	GeneratorVersion int           `json:"generator_version"`
	Profile          string        `json:"profile"`
	ConfigDigest     string        `json:"config_digest"`
	Result           engine.Result `json:"result"`
}

func Save(dir, profile string, cfg *config.Config, result engine.Result) (string, error) {
	record := Record{version, engine.GeneratorVersion, profile, cfg.Digest(), result}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", fmt.Errorf("create artifact directory: %w", err)
	}
	file, err := os.CreateTemp(dir, "failure-*.json")
	if err != nil {
		return "", fmt.Errorf("create failure artifact: %w", err)
	}
	enc := json.NewEncoder(file)
	enc.SetIndent("", "  ")
	writeErr := enc.Encode(record)
	closeErr := file.Close()
	if err := errors.Join(writeErr, closeErr); err != nil {
		removeErr := os.Remove(file.Name())
		return "", fmt.Errorf("write failure artifact: %w", errors.Join(err, removeErr))
	}
	return file.Name(), nil
}

func Load(path string) (Record, error) {
	var record Record
	data, err := config.ReadRegularFile(path, 128<<10)
	if err != nil {
		return record, fmt.Errorf("read failure artifact: %w", err)
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&record); err != nil || decoder.Decode(new(any)) != io.EOF {
		return record, errors.New("invalid failure artifact JSON")
	}
	if record.Version != version || record.GeneratorVersion != engine.GeneratorVersion {
		return record, errors.New("unsupported artifact or generator version; use the Invar build that generated it")
	}
	if record.Profile != Local && record.Profile != Demo {
		return record, errors.New("unsupported artifact profile")
	}
	if len(record.Result.Failures) == 0 || record.Result.Error != "" {
		return record, errors.New("artifact must describe a business assertion failure")
	}
	record.Result.Artifact = ""
	return record, nil
}

// CaseFor verifies the contract and exact generated sequence before replay.
func (r Record) CaseFor(cfg *config.Config) (engine.Case, error) {
	if r.ConfigDigest != cfg.Digest() {
		return engine.Case{}, errors.New("scenario contract or fixture bytes changed; use the configuration and fixtures from the failing run")
	}
	plans, err := engine.Plan(cfg, 0)
	if err != nil {
		return engine.Case{}, err
	}
	for _, plan := range plans {
		if r.Result.Case.ID == plan.ID && slices.Equal(r.Result.Case.Deliveries, plan.Deliveries) {
			return plan, nil
		}
	}
	return engine.Case{}, errors.New("artifact delivery sequence does not match a generated case")
}
