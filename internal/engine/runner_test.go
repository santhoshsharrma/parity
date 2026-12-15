package engine

import (
	"context"
	"errors"
	"testing"
	"time"
)

type stubChecker struct {
	name   string
	issues []Issue
	err    error
}

func (s stubChecker) Name() string { return s.name }
func (s stubChecker) Check(_ context.Context, _ string) ([]Issue, error) {
	return s.issues, s.err
}

func TestRunner_ParallelAndErrorIsolation(t *testing.T) {
	fixed := false
	c1 := stubChecker{
		name: "env",
		issues: []Issue{
			{ID: "env.warn.B", Checker: "env", Severity: SeverityWarning},
			{
				ID:       "env.missing.A",
				Checker:  "env",
				Severity: SeverityError,
				Fixable:  true,
				FixHint:  "add A",
				Fix: func(_ context.Context) error {
					fixed = true
					return nil
				},
			},
		},
	}
	c2 := stubChecker{
		name: "docker",
		err:  errors.New("socket timeout"),
	}

	r := NewRunner(time.Second, c1, c2)
	rep := r.Run(context.Background(), "/tmp/project")

	if len(rep.CheckerErrors) != 1 || rep.CheckerErrors[0].Checker != "docker" {
		t.Fatalf("expected 1 docker checker error, got %+v", rep.CheckerErrors)
	}
	if rep.ErrorCount() != 1 || rep.WarningCount() != 1 || rep.FixableCount() != 1 {
		t.Fatalf("unexpected counts: err=%d warn=%d fix=%d", rep.ErrorCount(), rep.WarningCount(), rep.FixableCount())
	}
	// Errors must sort before warnings within the same checker.
	if rep.Issues[0].ID != "env.missing.A" {
		t.Fatalf("expected error sorted first, got %s", rep.Issues[0].ID)
	}

	// Targeting a non-fixable issue returns a clear failure without touching fixable issues.
	res := ApplyFixes(context.Background(), rep, "env.warn.B")
	if len(res) != 1 || res[0].Applied || fixed {
		t.Fatalf("expected non-fixable target to fail cleanly, got %+v", res)
	}

	// Empty targetID applies all fixable issues.
	res = ApplyFixes(context.Background(), rep, "")
	if len(res) != 1 || !res[0].Applied || !fixed {
		t.Fatalf("expected fix to apply, got %+v", res)
	}
}
