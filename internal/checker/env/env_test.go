package env

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/santhoshsharrma/parity/internal/engine"
)

func TestChecker_DetectAndSafeFix(t *testing.T) {
	dir := t.TempDir()

	example := strings.Join([]string{
		"PORT=3000",
		"REDIS_URL=redis://localhost:6379",
		"STRIPE_API_KEY=your_stripe_key_here",
		"JWT_SECRET=changeme",
	}, "\n") + "\n"

	// Intentionally omit trailing newline to verify safe append behavior.
	local := "PORT=not-a-number\nSTRIPE_API_KEY=your_stripe_key_here"

	if err := os.WriteFile(filepath.Join(dir, ".env.example"), []byte(example), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte(local), 0o600); err != nil {
		t.Fatal(err)
	}

	c := New()
	issues, err := c.Check(context.Background(), dir)
	if err != nil {
		t.Fatalf("Check failed: %v", err)
	}

	byID := make(map[string]engine.Issue, len(issues))
	for _, iss := range issues {
		byID[iss.ID] = iss
	}

	for _, wantID := range []string{
		"env.missing.REDIS_URL",
		"env.missing.JWT_SECRET",
		"env.dummy_secret.STRIPE_API_KEY",
		"env.type_mismatch.PORT",
	} {
		if _, ok := byID[wantID]; !ok {
			t.Errorf("missing expected issue %s; got %+v", wantID, issues)
		}
	}

	// Apply fixes and confirm existing lines stay untouched.
	results := engine.ApplyFixes(context.Background(), engine.Report{Issues: issues}, "")
	if len(results) != 2 {
		t.Fatalf("expected 2 fixes applied, got %+v", results)
	}

	updatedBytes, err := os.ReadFile(filepath.Join(dir, ".env"))
	if err != nil {
		t.Fatal(err)
	}
	updated := string(updatedBytes)
	for _, wantLine := range []string{
		"PORT=not-a-number",
		"REDIS_URL=redis://localhost:6379",
		"JWT_SECRET= # TODO: set local secret",
	} {
		if !strings.Contains(updated, wantLine) {
			t.Errorf("expected .env to contain %q, got:\n%s", wantLine, updated)
		}
	}

	// Re-checking must show zero missing-key errors (idempotent).
	after, err := c.Check(context.Background(), dir)
	if err != nil {
		t.Fatalf("re-check failed: %v", err)
	}
	for _, iss := range after {
		if iss.Severity == engine.SeverityError {
			t.Errorf("unexpected error after fix: %+v", iss)
		}
	}
}
