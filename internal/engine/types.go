package engine

import "context"

type Severity string

const (
	SeverityError   Severity = "error"
	SeverityWarning Severity = "warning"
)

// FixFunc applies a safe, automated fix for a single drift issue.
type FixFunc func(ctx context.Context) error

// Issue is the normalized drift contract shared by the CLI, JSON output, and IDE extension.
type Issue struct {
	ID       string   `json:"id"`
	Checker  string   `json:"checker"`
	Severity Severity `json:"severity"`
	Message  string   `json:"message"`
	File     string   `json:"file,omitempty"`
	Line     int      `json:"line,omitempty"`
	Expected string   `json:"expected,omitempty"`
	Actual   string   `json:"actual,omitempty"`
	Fixable  bool     `json:"fixable"`
	FixHint  string   `json:"fix_hint,omitempty"`
	Fix      FixFunc  `json:"-"`
}

// CheckerError records a non-fatal failure from a single checker (e.g., daemon unreachable)
// without blocking the rest of the checks.
type CheckerError struct {
	Checker string `json:"checker"`
	Error   string `json:"error"`
}

// Report is the top-level payload returned by `parity check --json`.
type Report struct {
	ProjectDir    string         `json:"project_dir"`
	DurationMs    int64          `json:"duration_ms"`
	Issues        []Issue        `json:"issues"`
	CheckerErrors []CheckerError `json:"checker_errors,omitempty"`
}

func (r Report) ErrorCount() int {
	n := 0
	for _, iss := range r.Issues {
		if iss.Severity == SeverityError {
			n++
		}
	}
	return n
}

func (r Report) WarningCount() int {
	n := 0
	for _, iss := range r.Issues {
		if iss.Severity == SeverityWarning {
			n++
		}
	}
	return n
}

func (r Report) FixableCount() int {
	n := 0
	for _, iss := range r.Issues {
		if iss.Fixable && iss.Fix != nil {
			n++
		}
	}
	return n
}

// Checker is implemented by each drift probe (env, docker, port, migration).
type Checker interface {
	Name() string
	Check(ctx context.Context, projectDir string) ([]Issue, error)
}
