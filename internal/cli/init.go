package cli

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
	"go.yaml.in/yaml/v3"

	"invar/internal/config"
	"invar/internal/demotarget"
)

const wizardComments = `# Run against a disposable local application with synthetic event data.
# The fixtures below are listed in logical event order.
# Before every case, POST reset must restore the same empty test state.
# After delivery, GET observe must return the final state as JSON.
`

func initCommand() *cobra.Command {
	var interactive bool
	var output string
	command := &cobra.Command{
		Use:   "init",
		Short: "Write a scenario template or configure a local webhook interactively",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if _, err := os.Lstat(output); err == nil {
				return existingScenarioError(output)
			} else if !errors.Is(err, os.ErrNotExist) {
				return fmt.Errorf("inspect scenario destination: %w", err)
			}

			data := []byte(demotarget.Template)
			if interactive {
				var err error
				data, err = promptScenario(cmd.InOrStdin(), cmd.OutOrStdout())
				if err != nil {
					return err
				}
			}
			if _, err := config.Parse(data, filepath.Dir(output)); err != nil {
				return fmt.Errorf("cannot write scenario: %w", err)
			}
			if err := writeScenario(output, data); err != nil {
				return err
			}
			_, err := fmt.Fprintf(cmd.OutOrStdout(), "Wrote %q. Use invar run with --dry-run to preview its delivery cases.\n", output)
			return err
		},
	}
	command.Flags().StringVarP(&output, "output", "o", "invar.yaml", "Path for the new scenario")
	command.Flags().BoolVarP(&interactive, "interactive", "i", false, "Guide setup for an existing local application")
	return command
}

func promptScenario(in io.Reader, out io.Writer) ([]byte, error) {
	scanner := bufio.NewScanner(in)
	prompt := func(label, fallback string) (string, error) {
		if fallback != "" {
			label += " [" + fallback + "]"
		}
		if _, err := fmt.Fprint(out, label, " > "); err != nil {
			return "", err
		}
		if !scanner.Scan() {
			if err := scanner.Err(); err != nil {
				return "", fmt.Errorf("read setup input: %w", err)
			}
			return "", errors.New("setup input ended before the scenario was complete")
		}
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			line = fallback
		}
		return line, nil
	}

	cfg := config.Config{Version: 1}
	rule := config.Assertion{}
	for _, item := range []struct {
		value    *string
		label    string
		fallback string
	}{
		{&cfg.Name, "Scenario name", "webhook-reliability"},
		{&cfg.Provider, "Provider", "generic"},
		{&cfg.Target, "Disposable local target origin", "http://127.0.0.1:8080"},
		{&cfg.Webhook, "Webhook POST path", "/webhook"},
		{&cfg.Reset, "Test-only POST path that clears state before each case", "/test/reset"},
		{&cfg.Observe, "GET path that returns final business state as JSON", "/test/state"},
	} {
		value, err := prompt(item.label, item.fallback)
		if err != nil {
			return nil, err
		}
		*item.value = value
	}

	for i := 1; i <= config.MaxEvents; i++ {
		label := fmt.Sprintf("Fixture %d, relative to the scenario directory (blank when done)", i)
		path, err := prompt(label, "")
		if err != nil {
			return nil, err
		}
		if path == "" {
			break
		}
		cfg.Events = append(cfg.Events, config.Event{ID: fmt.Sprintf("event_%02d", i), Fixture: path})
	}
	if len(cfg.Events) == 0 {
		return nil, errors.New("enter at least one JSON fixture path in logical event order")
	}

	faultDefault := "duplicate"
	if len(cfg.Events) > 1 {
		faultDefault += ",reorder"
	}
	faults, err := prompt("Delivery faults (duplicate and reorder, comma-separated)", faultDefault)
	if err != nil {
		return nil, err
	}
	for _, fault := range strings.Split(faults, ",") {
		cfg.Faults = append(cfg.Faults, strings.TrimSpace(fault))
	}

	for _, item := range []struct {
		value    *string
		label    string
		fallback string
	}{
		{&rule.Name, "Business assertion name", "business_state"},
		{&rule.Field, "Integer field in observed state (for example, order.fulfillment_count)", ""},
		{&rule.Op, "Comparison (eq, lte, gte)", "eq"},
	} {
		value, err := prompt(item.label, item.fallback)
		if err != nil {
			return nil, err
		}
		*item.value = value
	}
	input, err := prompt("Expected integer", "")
	if err != nil {
		return nil, err
	}
	expected, err := strconv.ParseInt(input, 10, 64)
	if err != nil {
		return nil, errors.New("expected value must be a signed 64-bit decimal integer")
	}
	value := config.Integer(expected)
	rule.Value = &value
	cfg.Assertions = []config.Assertion{rule}
	cfg.Report, err = prompt("Report format (text, json, junit)", "text")
	if err != nil {
		return nil, err
	}

	data, err := yaml.Marshal(cfg)
	if err != nil {
		return nil, fmt.Errorf("encode scenario: %w", err)
	}
	return append([]byte(wizardComments), data...), nil
}

func writeScenario(output string, data []byte) error {
	file, err := os.OpenFile(output, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if errors.Is(err, os.ErrExist) {
		return existingScenarioError(output)
	}
	if err != nil {
		return fmt.Errorf("create scenario: %w", err)
	}
	_, writeErr := file.Write(data)
	if err := errors.Join(writeErr, file.Close()); err != nil {
		return fmt.Errorf("write scenario: %w", errors.Join(err, os.Remove(output)))
	}
	return nil
}

func existingScenarioError(output string) error {
	return fmt.Errorf("scenario %q already exists; choose a different --output path", output)
}
