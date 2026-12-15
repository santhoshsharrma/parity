package migration

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadLocalMigrations(t *testing.T) {
	dir := t.TempDir()
	migDir := filepath.Join(dir, "migrations")
	if err := os.MkdirAll(migDir, 0o755); err != nil {
		t.Fatal(err)
	}

	files := []string{
		"002_create_sessions.sql",
		"001_create_users.up.sql",
		"001_create_users.down.sql",
		"README.md",
	}
	for _, f := range files {
		if err := os.WriteFile(filepath.Join(migDir, f), []byte("-- sql\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	if got := findMigrationDir(dir); got != "migrations" {
		t.Fatalf("findMigrationDir = %q, want migrations", got)
	}

	migs, err := loadLocalMigrations(dir, "migrations")
	if err != nil {
		t.Fatalf("loadLocalMigrations failed: %v", err)
	}
	if len(migs) != 2 {
		t.Fatalf("expected 2 up migrations, got %+v", migs)
	}
	if migs[0].Version != "001" || migs[1].Version != "002" {
		t.Fatalf("unexpected order or versions: %+v", migs)
	}
}

func TestNormalizeVersion(t *testing.T) {
	cases := map[string]string{
		"001":      "1",
		"V02":      "2",
		"v10":      "10",
		"000":      "0",
		"20260101": "20260101",
	}
	for in, want := range cases {
		if got := normalizeVersion(in); got != want {
			t.Errorf("normalizeVersion(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestFindPostgresURL_Precedence(t *testing.T) {
	t.Setenv("DATABASE_URL", "")
	t.Setenv("POSTGRES_URL", "")
	t.Setenv("DB_URL", "")

	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, ".env.example"), []byte("DATABASE_URL=postgres://example:5432/app\n"), 0o600)
	_ = os.WriteFile(filepath.Join(dir, ".env"), []byte("DATABASE_URL=postgres://local:5433/app\n"), 0o600)

	got := findPostgresURL(dir)
	if got != "postgres://local:5433/app" {
		t.Fatalf("got %q, want .env value", got)
	}
}
