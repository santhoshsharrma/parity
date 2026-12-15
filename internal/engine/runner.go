package engine

import (
	"context"
	"fmt"
	"sort"
	"sync"
	"time"

	"golang.org/x/sync/errgroup"
)

type Runner struct {
	checkers []Checker
	timeout  time.Duration
}

func NewRunner(timeout time.Duration, checkers ...Checker) *Runner {
	if timeout <= 0 {
		timeout = 2 * time.Second
	}
	return &Runner{
		checkers: checkers,
		timeout:  timeout,
	}
}

// Run executes all registered checkers concurrently with per-checker timeouts.
func (r *Runner) Run(ctx context.Context, projectDir string) Report {
	start := time.Now()
	report := Report{
		ProjectDir: projectDir,
		Issues:     make([]Issue, 0),
	}

	var (
		mu sync.Mutex
		g  errgroup.Group
	)

	for _, c := range r.checkers {
		checker := c
		g.Go(func() error {
			checkCtx, cancel := context.WithTimeout(ctx, r.timeout)
			defer cancel()

			issues, err := checker.Check(checkCtx, projectDir)

			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				report.CheckerErrors = append(report.CheckerErrors, CheckerError{
					Checker: checker.Name(),
					Error:   err.Error(),
				})
				return nil
			}
			report.Issues = append(report.Issues, issues...)
			return nil
		})
	}

	_ = g.Wait()

	// Sort deterministically so CLI and JSON output stay stable across parallel runs.
	sort.Slice(report.Issues, func(i, j int) bool {
		a, b := report.Issues[i], report.Issues[j]
		if a.Checker != b.Checker {
			return a.Checker < b.Checker
		}
		if a.Severity != b.Severity {
			return a.Severity == SeverityError
		}
		return a.ID < b.ID
	})

	report.DurationMs = time.Since(start).Milliseconds()
	return report
}

// FixResult reports what happened for each attempted fix.
type FixResult struct {
	IssueID string `json:"issue_id"`
	Applied bool   `json:"applied"`
	Message string `json:"message"`
	Error   string `json:"error,omitempty"`
}

// ApplyFixes executes fix functions sequentially for safety (file/container mutations).
// Pass targetID="" to fix all fixable issues, or a specific Issue.ID for single-click IDE fixes.
func ApplyFixes(ctx context.Context, report Report, targetID string) []FixResult {
	results := make([]FixResult, 0)
	for _, iss := range report.Issues {
		if targetID != "" && iss.ID != targetID {
			continue
		}
		if !iss.Fixable || iss.Fix == nil {
			if targetID != "" {
				results = append(results, FixResult{
					IssueID: iss.ID,
					Applied: false,
					Error:   "issue is not auto-fixable",
				})
			}
			continue
		}

		if err := iss.Fix(ctx); err != nil {
			results = append(results, FixResult{
				IssueID: iss.ID,
				Applied: false,
				Error:   err.Error(),
			})
			continue
		}

		results = append(results, FixResult{
			IssueID: iss.ID,
			Applied: true,
			Message: fmt.Sprintf("Fixed %s (%s)", iss.ID, iss.FixHint),
		})
	}
	return results
}
