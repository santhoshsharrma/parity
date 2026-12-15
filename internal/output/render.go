package output

import (
	"encoding/json"
	"fmt"
	"io"

	"charm.land/lipgloss/v2"

	"github.com/santhoshsharrma/parity/internal/engine"
)

var (
	green  = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#04B575"))
	red    = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#FF5F56"))
	yellow = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#FFBD2E"))
	dim    = lipgloss.NewStyle().Foreground(lipgloss.Color("#888888"))
	bold   = lipgloss.NewStyle().Bold(true)
)

func RenderJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

func RenderTerminal(w io.Writer, r engine.Report) {
	if len(r.Issues) == 0 && len(r.CheckerErrors) == 0 {
		lipgloss.Fprint(w, green.Render("✓ Local environment is in parity")+" "+dim.Render(fmt.Sprintf("(%dms)", r.DurationMs))+"\n")
		return
	}

	lipgloss.Fprint(w, bold.Render("Parity Check")+" "+dim.Render(fmt.Sprintf("(%s · %dms)", r.ProjectDir, r.DurationMs))+"\n\n")

	for _, iss := range r.Issues {
		badge := red.Render("✗ ERR ")
		if iss.Severity == engine.SeverityWarning {
			badge = yellow.Render("! WARN")
		}
		loc := ""
		if iss.File != "" {
			loc = iss.File
			if iss.Line > 0 {
				loc = fmt.Sprintf("%s:%d", iss.File, iss.Line)
			}
			loc = " " + dim.Render("["+loc+"]")
		}
		fixTag := ""
		if iss.Fixable {
			fixTag = " " + green.Render("[fixable]")
		}
		lipgloss.Fprint(w, fmt.Sprintf("  %s %s%s%s\n", badge, iss.Message, loc, fixTag))
	}

	for _, ce := range r.CheckerErrors {
		lipgloss.Fprint(w, fmt.Sprintf("  %s checker %q failed: %s\n", red.Render("✗ SYS "), ce.Checker, ce.Error))
	}

	lipgloss.Fprint(w, "\n")
	summary := fmt.Sprintf("%d error(s), %d warning(s)", r.ErrorCount(), r.WarningCount())
	if fixable := r.FixableCount(); fixable > 0 {
		summary += fmt.Sprintf(" · %d auto-fixable (run `parity fix`)", fixable)
	}
	lipgloss.Fprint(w, dim.Render(summary)+"\n")
}
