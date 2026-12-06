package cli

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"

	"github.com/spf13/cobra"
	"invar/internal/artifact"
	"invar/internal/config"
	"invar/internal/demotarget"
	"invar/internal/engine"
)

func runCommand() *cobra.Command {
	var (
		dryRun      bool
		budget      int
		dir, format string
	)
	cmd := &cobra.Command{
		Use: "run SCENARIO", Short: "Test the ordered control and generate delivery variations",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := config.Load(args[0])
			if err != nil {
				return err
			}
			fallback := cfg.Report
			if dryRun && fallback == "junit" {
				fallback = "text"
			}
			format, err := selectFormat(format, fallback)
			if err != nil {
				return err
			}
			plans, err := engine.Plan(cfg, budget)
			if err != nil {
				return err
			}
			if dryRun {
				return preview(cmd.OutOrStdout(), format, cfg, plans)
			}
			if dir == "" {
				return errors.New("artifact-dir must name a directory")
			}
			ctx, cancel := context.WithTimeout(cmd.Context(), engine.RunLimit)
			defer cancel()
			results, runErr := runSuite(ctx, cfg, plans, dir, artifact.Local)
			if err := printResults(cmd.OutOrStdout(), format, cfg.Name, args[0], results); err != nil {
				return err
			}
			return runErr
		},
	}
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "Preview delivery plans and assertions without making any requests")
	cmd.Flags().IntVar(&budget, "cases", 0, "Maximum cases including the ordered control (0 uses all)")
	cmd.Flags().StringVar(&dir, "artifact-dir", ".invar", "Directory for business failure artifacts")
	cmd.Flags().StringVar(&format, "format", "", "Report format: text, json, or junit")
	return cmd
}

func runSuite(ctx context.Context, cfg *config.Config, plans []engine.Case, dir, profile string) ([]engine.Result, error) {
	runner := engine.NewRunner(cfg)
	defer runner.Close()
	results := make([]engine.Result, 0, len(plans))
	var outcome error
	for _, plan := range plans {
		result := runner.Run(ctx, plan)
		if result.Error != "" {
			return append(results, result), errors.New(result.Error)
		}
		if len(result.Failures) > 0 {
			path, err := artifact.Save(dir, profile, cfg, result)
			if err != nil {
				return append(results, result), err
			}
			result.Artifact = filepath.ToSlash(path)
			outcome = businessFailure
		}
		results = append(results, result)
		if plan.ID == "ordered" && len(result.Failures) > 0 {
			break
		}
	}
	return results, outcome
}

func demoCommand() *cobra.Command {
	var dir string
	cmd := &cobra.Command{
		Use: "demo", Short: "Find and reproduce failures in a bundled fulfillment app",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if dir == "" {
				return errors.New("artifact-dir must name a directory")
			}
			ctx, cancel := context.WithTimeout(cmd.Context(), engine.RunLimit)
			defer cancel()
			expected := map[string]string{
				"reversed":          "latest_revision_retained",
				"duplicate-request": "exactly_one_fulfillment",
			}
			for _, corrected := range []bool{false, true} {
				results, err := demoSuite(ctx, corrected, dir)
				if err != nil && !errors.Is(err, businessFailure) {
					return err
				}
				label := "Synthetic fulfillment service with delivery bugs"
				if corrected {
					label = "Corrected fulfillment service"
				}
				if err := printResults(cmd.OutOrStdout(), "text", label, "", results); err != nil {
					return err
				}
				if len(results) != 4 {
					return errors.New("demo did not complete the ordered control and three delivery variations")
				}
				for _, result := range results {
					name := expected[result.Case.ID]
					if corrected || name == "" {
						if len(result.Failures) == 0 {
							continue
						}
					} else if len(result.Failures) == 1 && result.Failures[0].Assertion == name {
						continue
					}
					return fmt.Errorf("demo control produced an unexpected result for %s", result.Case.ID)
				}
			}
			fmt.Fprintln(cmd.OutOrStdout(), "Ordered delivery passed in both versions. The corrected app kept one fulfillment and the latest revision under every tested schedule.")
			fmt.Fprintln(cmd.OutOrStdout(), "Add --corrected to a replay command to check that saved schedule against the corrected app.")
			return nil
		},
	}
	cmd.Flags().StringVar(&dir, "artifact-dir", ".invar", "Directory for replayable demo artifacts")
	return cmd
}

func demoSuite(ctx context.Context, corrected bool, dir string) (results []engine.Result, err error) {
	cfg, closeTarget, err := demotarget.Start(corrected)
	if err != nil {
		return nil, err
	}
	defer func() {
		if closeErr := closeTarget(); closeErr != nil {
			err = fmt.Errorf("close demo target: %w", closeErr)
		}
	}()
	plans, err := engine.Plan(cfg, 0)
	if err != nil {
		return nil, err
	}
	return runSuite(ctx, cfg, plans, dir, artifact.Demo)
}

func replayCommand() *cobra.Command {
	var scenario, format string
	var corrected bool
	cmd := &cobra.Command{
		Use: "replay ARTIFACT", Short: "Rerun the saved sequence against a fresh local test state",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) (err error) {
			record, err := artifact.Load(args[0])
			if err != nil {
				return err
			}
			if corrected && (record.Profile != artifact.Demo || scenario != "") {
				return errors.New("--corrected requires a bundled demo artifact and cannot be used with --scenario")
			}
			var cfg *config.Config
			if scenario != "" {
				cfg, err = config.Load(scenario)
			} else if record.Profile == artifact.Demo {
				var closeTarget func() error
				cfg, closeTarget, err = demotarget.Start(corrected)
				if err == nil {
					defer func() {
						if closeErr := closeTarget(); closeErr != nil {
							err = fmt.Errorf("close demo target: %w", closeErr)
						}
					}()
				}
			} else {
				return errors.New("provide --scenario with the original YAML and fixtures")
			}
			if err != nil {
				return err
			}
			format, err := selectFormat(format, cfg.Report)
			if err != nil {
				return err
			}
			plan, err := record.CaseFor(cfg)
			if err != nil {
				return err
			}
			ctx, cancel := context.WithTimeout(cmd.Context(), engine.RunLimit)
			defer cancel()
			runner := engine.NewRunner(cfg)
			defer runner.Close()
			result := runner.Run(ctx, plan)
			if len(result.Failures) > 0 {
				expected := assertionNames(record.Result.Failures)
				actual := assertionNames(result.Failures)
				if format == "text" {
					message := "Replay failed with a different set of assertions."
					if slices.Equal(expected, actual) {
						message = "Replay failed the same assertions."
					}
					fmt.Fprintln(cmd.OutOrStdout(), message)
				}
			}
			name := cfg.Name
			if corrected && format == "text" {
				name = "Corrected fulfillment service"
			}
			if err := printResults(cmd.OutOrStdout(), format, name, scenario, []engine.Result{result}); err != nil {
				return err
			}
			if result.Error != "" {
				return errors.New(result.Error)
			}
			if len(result.Failures) > 0 {
				return businessFailure
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&scenario, "scenario", "", "Scenario and fixtures (required for non-demo artifacts)")
	cmd.Flags().BoolVar(&corrected, "corrected", false, "Replay a bundled demo artifact against the corrected service")
	cmd.Flags().StringVar(&format, "format", "", "Report format: text, json, or junit")
	return cmd
}

func assertionNames(failures []engine.Failure) []string {
	names := make([]string, 0, len(failures))
	for _, failure := range failures {
		names = append(names, failure.Assertion)
	}
	slices.Sort(names)
	return names
}
