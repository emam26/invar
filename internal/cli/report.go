package cli

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"runtime"
	"strings"

	"github.com/spf13/cobra"
	"invar/internal/artifact"
	"invar/internal/config"
	"invar/internal/engine"
)

func selectFormat(format, fallback string) (string, error) {
	if format == "" {
		return fallback, nil
	}
	switch format {
	case "text", "json", "junit":
		return format, nil
	default:
		return "", errors.New("format must be text, json, or junit")
	}
}

func reportCommand() *cobra.Command {
	var format string
	cmd := &cobra.Command{
		Use: "report ARTIFACT", Short: "Read a saved failure as text, JSON, or JUnit",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			format, err := selectFormat(format, "text")
			if err != nil {
				return err
			}
			record, err := artifact.Load(args[0])
			if err != nil {
				return err
			}
			// The artifact result is untrusted display data. JSON and XML escape
			// markup by default. Plain text strips terminal control characters.
			return printResults(cmd.OutOrStdout(), format, "Saved failure", "", []engine.Result{record.Result})
		},
	}
	cmd.Flags().StringVar(&format, "format", "", "Report format: text, json, or junit")
	return cmd
}

func printResults(w io.Writer, format, name, scenario string, results []engine.Result) error {
	switch format {
	case "json":
		return writeJSON(w, struct {
			Version  int             `json:"version"`
			Scenario string          `json:"scenario"`
			Cases    []engine.Result `json:"cases"`
		}{1, name, results})
	case "junit":
		return writeJUnit(w, name, results)
	}
	var out bytes.Buffer
	fmt.Fprintln(&out, name)
	for _, result := range results {
		status := "PASS"
		if result.Error != "" {
			status = "ERROR"
		} else if len(result.Failures) > 0 {
			status = "FAIL"
		}
		fmt.Fprintf(&out, "  %s %s | %s", status, result.Case.ID, strings.Join(result.Case.Deliveries, " -> "))
		if len(result.Statuses) > 0 {
			fmt.Fprintf(&out, " | HTTP %v", result.Statuses)
		}
		fmt.Fprintln(&out)
		if result.Error != "" {
			fmt.Fprintln(&out, "    "+result.Error)
		}
		for _, failure := range result.Failures {
			fmt.Fprintln(&out, "    "+failureText(failure))
		}
		if result.Artifact != "" {
			fmt.Fprintf(&out, "    Artifact: %s\n    Replay: %s replay %s", result.Artifact, replayExecutable(), shellArg(result.Artifact))
			if scenario != "" {
				fmt.Fprintf(&out, " --scenario %s", shellArg(scenario))
			}
			fmt.Fprintln(&out)
		}
		if len(result.Failures) > 0 && result.Case.ID == "ordered" {
			fmt.Fprintln(&out, "    Check the fixture history and assertions. A failed ordered control prevents attribution to delivery faults.")
		}
	}
	_, err := io.WriteString(w, strings.Map(func(r rune) rune {
		if r < ' ' && r != '\n' && r != '\t' || r >= 0x7f && r <= 0x9f {
			return -1
		}
		return r
	}, out.String()))
	return err
}

func replayExecutable() string {
	executable, err := os.Executable()
	if err != nil {
		return "invar"
	}
	if runtime.GOOS == "windows" {
		return "& " + shellArg(executable)
	}
	return shellArg(executable)
}

func shellArg(value string) string {
	if runtime.GOOS == "windows" {
		return "'" + strings.ReplaceAll(value, "'", "''") + "'"
	}
	return "'" + strings.ReplaceAll(value, "'", "'\\''") + "'"
}

func failureText(f engine.Failure) string {
	return fmt.Sprintf("%s (%s): expected %s %d, observed %d", f.Assertion, f.Field,
		operator(f.Operator), f.Expected, f.Observed)
}

func operator(op string) string {
	switch op {
	case "lte":
		return "<="
	case "gte":
		return ">="
	default:
		return "="
	}
}

func writeJSON(w io.Writer, value any) error {
	encoder := json.NewEncoder(w)
	encoder.SetIndent("", "  ")
	return encoder.Encode(value)
}

type junitCase struct {
	Name    string        `xml:"name,attr"`
	Class   string        `xml:"classname,attr"`
	Failure *junitMessage `xml:"failure,omitempty"`
	Error   *junitMessage `xml:"error,omitempty"`
}

type junitMessage struct {
	Message string `xml:"message,attr"`
	Details string `xml:",chardata"`
}

func writeJUnit(w io.Writer, name string, results []engine.Result) error {
	suite := struct {
		XMLName  xml.Name    `xml:"testsuite"`
		Name     string      `xml:"name,attr"`
		Tests    int         `xml:"tests,attr"`
		Failures int         `xml:"failures,attr"`
		Errors   int         `xml:"errors,attr"`
		Cases    []junitCase `xml:"testcase"`
	}{Name: name, Tests: len(results)}
	for _, result := range results {
		c := junitCase{Name: result.Case.ID, Class: name}
		switch {
		case result.Error != "":
			suite.Errors++
			c.Error = &junitMessage{Message: result.Error}
		case len(result.Failures) > 0:
			suite.Failures++
			lines := make([]string, 0, len(result.Failures)+2)
			lines = append(lines, "Delivery: "+strings.Join(result.Case.Deliveries, " -> "))
			for _, failure := range result.Failures {
				lines = append(lines, failureText(failure))
			}
			if result.Artifact != "" {
				lines = append(lines, "Artifact: "+result.Artifact)
			}
			c.Failure = &junitMessage{Message: "Business assertion failed", Details: strings.Join(lines, "\n")}
		}
		suite.Cases = append(suite.Cases, c)
	}
	encoder := xml.NewEncoder(w)
	encoder.Indent("", "  ")
	return encoder.Encode(suite)
}

func preview(w io.Writer, format string, cfg *config.Config, plans []engine.Case) error {
	if format == "junit" {
		return errors.New("choose --format text or json for a dry run")
	}
	if format == "json" {
		return writeJSON(w, struct {
			Target     string             `json:"target"`
			Webhook    string             `json:"webhook"`
			Reset      string             `json:"reset"`
			Observe    string             `json:"observe"`
			Assertions []config.Assertion `json:"assertions"`
			Cases      []engine.Case      `json:"cases"`
		}{cfg.Origin, cfg.Webhook, cfg.Reset, cfg.Observe, cfg.Assertions, plans})
	}
	var out bytes.Buffer
	fmt.Fprintf(&out, "%s | %d planned cases | no requests sent\n", cfg.Name, len(plans))
	fmt.Fprintf(&out, "  Target: %s | POST %s | reset POST %s | observe GET %s\n", cfg.Origin, cfg.Webhook, cfg.Reset, cfg.Observe)
	for _, plan := range plans {
		fmt.Fprintf(&out, "  %s: %s\n", plan.ID, strings.Join(plan.Deliveries, " -> "))
	}
	for _, rule := range cfg.Assertions {
		fmt.Fprintf(&out, "  %s: %s %s %d\n", rule.Name, rule.Field, operator(rule.Op), *rule.Value)
	}
	_, err := w.Write(out.Bytes())
	return err
}
