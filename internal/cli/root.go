package cli

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/spf13/cobra"

	"github.com/santhoshsharrma/parity/internal/checker/docker"
	"github.com/santhoshsharrma/parity/internal/checker/env"
	"github.com/santhoshsharrma/parity/internal/checker/migration"
	"github.com/santhoshsharrma/parity/internal/checker/port"
	"github.com/santhoshsharrma/parity/internal/engine"
	"github.com/santhoshsharrma/parity/internal/output"
)

// Version is overridden at release build time via -ldflags.
var Version = "dev"

type ExitError struct {
	Code int
	Err  error
}

func (e *ExitError) Error() string {
	if e.Err == nil {
		return ""
	}
	return e.Err.Error()
}

func Execute() error {
	var (
		dir      string
		asJSON   bool
		targetID string
	)

	rootCmd := &cobra.Command{
		Use:           "parity",
		Short:         "Local-first pre-flight check for .env, Docker, ports, and DB migrations",
		Version:       Version,
		SilenceUsage:  true,
		SilenceErrors: true,
	}

	rootCmd.PersistentFlags().StringVarP(&dir, "dir", "d", ".", "Project directory to inspect")
	rootCmd.PersistentFlags().BoolVar(&asJSON, "json", false, "Output machine-readable JSON")

	checkCmd := &cobra.Command{
		Use:   "check",
		Short: "Check local runtime state against repository configuration",
		RunE: func(cmd *cobra.Command, _ []string) error {
			absDir, err := filepath.Abs(dir)
			if err != nil {
				return &ExitError{Code: 2, Err: err}
			}

			runner := buildRunner()
			report := runner.Run(cmd.Context(), absDir)

			if asJSON {
				if err := output.RenderJSON(os.Stdout, report); err != nil {
					return &ExitError{Code: 2, Err: err}
				}
			} else {
				output.RenderTerminal(os.Stdout, report)
			}

			if len(report.CheckerErrors) > 0 {
				return &ExitError{Code: 2}
			}
			if report.ErrorCount() > 0 {
				return &ExitError{Code: 1}
			}
			return nil
		},
	}

	fixCmd := &cobra.Command{
		Use:   "fix",
		Short: "Apply safe automated fixes for detected drift",
		RunE: func(cmd *cobra.Command, _ []string) error {
			absDir, err := filepath.Abs(dir)
			if err != nil {
				return &ExitError{Code: 2, Err: err}
			}

			runner := buildRunner()
			report := runner.Run(cmd.Context(), absDir)
			results := engine.ApplyFixes(cmd.Context(), report, targetID)

			if asJSON {
				return output.RenderJSON(os.Stdout, results)
			}
			if len(results) == 0 {
				fmt.Println("Nothing to fix.")
				return nil
			}
			for _, res := range results {
				if res.Applied {
					fmt.Printf("✓ %s\n", res.Message)
				} else {
					fmt.Printf("✗ %s: %s\n", res.IssueID, res.Error)
				}
			}
			return nil
		},
	}
	fixCmd.Flags().StringVar(&targetID, "id", "", "Fix only a specific issue ID")

	rootCmd.AddCommand(checkCmd, fixCmd, newInitCmd(&dir))
	return rootCmd.ExecuteContext(context.Background())
}

func buildRunner() *engine.Runner {
	return engine.NewRunner(
		2*time.Second,
		env.New(),
		port.New(),
		docker.New(),
		migration.New(),
	)
}
