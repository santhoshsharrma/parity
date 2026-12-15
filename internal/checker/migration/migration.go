package migration

import (
	"context"
	"fmt"
	"os"

	"github.com/jackc/pgx/v5"

	"github.com/santhoshsharrma/parity/internal/engine"
)

type Checker struct{}

func New() *Checker {
	return &Checker{}
}

func (c *Checker) Name() string { return "migration" }

func (c *Checker) Check(ctx context.Context, projectDir string) ([]engine.Issue, error) {
	relDir := findMigrationDir(projectDir)
	if relDir == "" {
		return nil, nil
	}

	local, err := loadLocalMigrations(projectDir, relDir)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", relDir, err)
	}
	if len(local) == 0 {
		return nil, nil
	}

	dsn := findPostgresURL(projectDir)
	if dsn == "" {
		return nil, nil
	}

	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		return []engine.Issue{{
			ID:       "migration.db.unreachable",
			Checker:  c.Name(),
			Severity: engine.SeverityWarning,
			Message:  fmt.Sprintf("Cannot verify %d SQL migration(s): %v", len(local), err),
			File:     relDir,
			Expected: "reachable Postgres database",
			Actual:   "connection failed",
			Fixable:  false,
		}}, nil
	}
	defer conn.Close(ctx)

	applied, historyTable, canAutoFix, err := loadAppliedVersions(ctx, conn)
	if err != nil {
		return nil, err
	}

	var issues []engine.Issue
	for _, m := range local {
		if applied[normalizeVersion(m.Version)] || applied[m.Name] {
			continue
		}

		mig := m
		issue := engine.Issue{
			ID:       "migration.pending." + mig.Version,
			Checker:  c.Name(),
			Severity: engine.SeverityError,
			Message:  fmt.Sprintf("Unapplied migration %s (not recorded in %s)", mig.Name, historyTable),
			File:     mig.RelPath,
			Expected: fmt.Sprintf("version %s applied", mig.Version),
			Actual:   "pending",
			Fixable:  canAutoFix,
		}
		if canAutoFix {
			issue.FixHint = fmt.Sprintf("Apply %s in transaction", mig.Name)
			issue.Fix = func(fixCtx context.Context) error {
				return applyMigration(fixCtx, dsn, mig)
			}
		}
		issues = append(issues, issue)
	}

	return issues, nil
}

func loadAppliedVersions(ctx context.Context, conn *pgx.Conn) (map[string]bool, string, bool, error) {
	type probe struct {
		table   string
		query   string
		autoFix bool
	}

	probes := []probe{
		{"schema_migrations", "SELECT version::text FROM schema_migrations", true},
		{"flyway_schema_history", "SELECT version FROM flyway_schema_history WHERE success = true AND version IS NOT NULL", false},
		{"goose_db_version", "SELECT version_id::text FROM goose_db_version WHERE is_applied = true", false},
	}

	applied := make(map[string]bool)
	for _, p := range probes {
		exists, err := tableExists(ctx, conn, p.table)
		if err != nil {
			return nil, "", false, fmt.Errorf("check table %s: %w", p.table, err)
		}
		if !exists {
			continue
		}

		rows, err := conn.Query(ctx, p.query)
		if err != nil {
			return nil, "", false, fmt.Errorf("query %s: %w", p.table, err)
		}
		for rows.Next() {
			var v string
			if err := rows.Scan(&v); err != nil {
				rows.Close()
				return nil, "", false, err
			}
			applied[v] = true
			applied[normalizeVersion(v)] = true
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, "", false, err
		}
		return applied, p.table, p.autoFix, nil
	}

	// Fresh database with no history table yet.
	return applied, "schema_migrations", true, nil
}

func tableExists(ctx context.Context, conn *pgx.Conn, name string) (bool, error) {
	var exists bool
	err := conn.QueryRow(ctx, "SELECT to_regclass($1) IS NOT NULL", name).Scan(&exists)
	return exists, err
}

func applyMigration(ctx context.Context, dsn string, m localMigration) error {
	sqlBytes, err := os.ReadFile(m.AbsPath)
	if err != nil {
		return fmt.Errorf("read %s: %w", m.Name, err)
	}

	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		return fmt.Errorf("connect postgres: %w", err)
	}
	defer conn.Close(ctx)

	tx, err := conn.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	_, err = tx.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			version TEXT PRIMARY KEY,
			applied_at TIMESTAMPTZ NOT NULL DEFAULT now()
		)
	`)
	if err != nil {
		return fmt.Errorf("ensure schema_migrations: %w", err)
	}

	var alreadyApplied bool
	if err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM schema_migrations WHERE version = $1)", m.Version).Scan(&alreadyApplied); err != nil {
		return err
	}
	if alreadyApplied {
		return nil
	}

	if _, err := tx.Exec(ctx, string(sqlBytes)); err != nil {
		return fmt.Errorf("execute %s: %w", m.Name, err)
	}

	if _, err := tx.Exec(ctx, "INSERT INTO schema_migrations (version) VALUES ($1)", m.Version); err != nil {
		return fmt.Errorf("record %s: %w", m.Version, err)
	}

	return tx.Commit(ctx)
}
