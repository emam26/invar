package cli

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/spf13/cobra"
	"invar/internal/config"
	"invar/internal/engine"
)

var businessFailure = errors.New("business assertion failed")

func Execute(ctx context.Context, version string, args []string, in io.Reader, out, stderr io.Writer) int {
	root := &cobra.Command{
		Use:           "invar",
		Short:         "Generate webhook delivery variations and check application state",
		Version:       version,
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.CompletionOptions.DisableDefaultCmd = true
	root.SetArgs(args)
	root.SetIn(in)
	root.SetOut(out)
	root.SetErr(stderr)
	root.AddCommand(initCommand(), runCommand(), replayCommand(), demoCommand(), reportCommand(), validateCommand(false), validateCommand(true))
	root.AddCommand(&cobra.Command{
		Use: "version", Short: "Print the installed Invar version", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			_, err := fmt.Fprintf(cmd.OutOrStdout(), "invar %s\n", version)
			return err
		},
	})
	err := root.ExecuteContext(ctx)
	switch {
	case err == nil:
		return 0
	case errors.Is(err, businessFailure):
		return 1
	default:
		fmt.Fprintln(stderr, "Error:", err)
		return 2
	}
}

func validateCommand(doctor bool) *cobra.Command {
	command := &cobra.Command{
		Use: "validate SCENARIO", Short: "Check scenario and fixture files without network requests",
		Args: cobra.ExactArgs(1),
	}
	if doctor {
		command.Use = "doctor SCENARIO"
		command.Short = "Validate scenario files and check the read-only state probe"
	}
	command.RunE = func(cmd *cobra.Command, args []string) error {
		cfg, err := config.Load(args[0])
		if err != nil {
			return err
		}
		out := cmd.OutOrStdout()
		fmt.Fprintf(out, "Valid scenario %s with %d events and %d assertions.\n", cfg.Name, len(cfg.Events), len(cfg.Assertions))
		if doctor {
			runner := engine.NewRunner(cfg)
			defer runner.Close()
			if _, err := runner.Observe(cmd.Context()); err != nil {
				return err
			}
			fmt.Fprintln(out, "State probe reachable and assertion fields readable.")
			fmt.Fprintln(out, "Use run to test POST delivery and confirm the reset contract against a disposable instance.")
		}
		return nil
	}
	return command
}
