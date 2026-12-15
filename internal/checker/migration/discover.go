package migration

import (
	"bufio"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type localMigration struct {
	Version string
	Name    string
	RelPath string
	AbsPath string
}

func findMigrationDir(projectDir string) string {
	for _, rel := range []string{"migrations", "db/migrations", "sql/migrations"} {
		full := filepath.Join(projectDir, rel)
		if st, err := os.Stat(full); err == nil && st.IsDir() {
			return rel
		}
	}
	return ""
}

func loadLocalMigrations(projectDir, relDir string) ([]localMigration, error) {
	absDir := filepath.Join(projectDir, relDir)
	entries, err := os.ReadDir(absDir)
	if err != nil {
		return nil, err
	}

	var list []localMigration
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		low := strings.ToLower(name)
		if !strings.HasSuffix(low, ".sql") || strings.HasSuffix(low, ".down.sql") {
			continue
		}
		version := extractVersion(name)
		if version == "" {
			continue
		}
		list = append(list, localMigration{
			Version: version,
			Name:    name,
			RelPath: filepath.Join(relDir, name),
			AbsPath: filepath.Join(absDir, name),
		})
	}

	sort.Slice(list, func(i, j int) bool {
		return list[i].Name < list[j].Name
	})
	return list, nil
}

func extractVersion(filename string) string {
	base := strings.TrimSuffix(filename, filepath.Ext(filename))
	base = strings.TrimSuffix(base, ".up")
	// Split on first underscore (e.g. "001_init.sql" or "V1__init.sql").
	if idx := strings.IndexByte(base, '_'); idx > 0 {
		return base[:idx]
	}
	return base
}

func normalizeVersion(v string) string {
	s := strings.TrimSpace(v)
	s = strings.TrimPrefix(s, "V")
	s = strings.TrimPrefix(s, "v")
	if isAllDigits(s) {
		trimmed := strings.TrimLeft(s, "0")
		if trimmed == "" {
			return "0"
		}
		return trimmed
	}
	return s
}

func isAllDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func findPostgresURL(projectDir string) string {
	keys := []string{"DATABASE_URL", "POSTGRES_URL", "DB_URL"}

	if fromEnv := readFirstEnvValue(filepath.Join(projectDir, ".env"), keys); isPostgresURL(fromEnv) {
		return fromEnv
	}
	for _, k := range keys {
		if v := os.Getenv(k); isPostgresURL(v) {
			return v
		}
	}
	if fromExample := readFirstEnvValue(filepath.Join(projectDir, ".env.example"), keys); isPostgresURL(fromExample) {
		return fromExample
	}
	return ""
}

func readFirstEnvValue(path string, keys []string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()

	want := make(map[string]bool, len(keys))
	for _, k := range keys {
		want[k] = true
	}

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")
		idx := strings.IndexByte(line, '=')
		if idx <= 0 {
			continue
		}
		k := strings.TrimSpace(line[:idx])
		if !want[k] {
			continue
		}
		v := strings.Trim(strings.TrimSpace(line[idx+1:]), `"'`)
		if sp := strings.Index(v, " #"); sp != -1 {
			v = strings.TrimSpace(v[:sp])
		}
		if v != "" {
			return v
		}
	}
	return ""
}

func isPostgresURL(s string) bool {
	low := strings.ToLower(strings.TrimSpace(s))
	return strings.HasPrefix(low, "postgres://") || strings.HasPrefix(low, "postgresql://")
}
