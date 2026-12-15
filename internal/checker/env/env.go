package env

import (
	"bufio"
	"context"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"github.com/santhoshsharrma/parity/internal/engine"
)

type Checker struct {
	mu sync.Mutex
}

func New() *Checker {
	return &Checker{}
}

func (c *Checker) Name() string { return "env" }

type entry struct {
	Key   string
	Value string
	Line  int
}

func (c *Checker) Check(_ context.Context, projectDir string) ([]engine.Issue, error) {
	examplePath := findExampleFile(projectDir)
	if examplePath == "" {
		return nil, nil // No template file in repo; silently skip.
	}

	exampleEntries, err := parseEnvFile(examplePath)
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", filepath.Base(examplePath), err)
	}

	envPath := filepath.Join(projectDir, ".env")
	localEntries, envExists, err := parseEnvFileOptional(envPath)
	if err != nil {
		return nil, fmt.Errorf("parse .env: %w", err)
	}

	localMap := make(map[string]entry, len(localEntries))
	for _, e := range localEntries {
		localMap[e.Key] = e
	}

	var issues []engine.Issue
	exampleBase := filepath.Base(examplePath)

	for _, exp := range exampleEntries {
		loc, ok := localMap[exp.Key]
		if !ok {
			key := exp.Key
			defaultVal := safeDefaultValue(exp.Key, exp.Value)
			msg := fmt.Sprintf("Missing key %s (defined in %s)", key, exampleBase)
			if !envExists {
				msg = fmt.Sprintf("Missing .env file and key %s (defined in %s)", key, exampleBase)
			}
			issues = append(issues, engine.Issue{
				ID:       "env.missing." + key,
				Checker:  c.Name(),
				Severity: engine.SeverityError,
				Message:  msg,
				File:     ".env",
				Expected: fmt.Sprintf("key %s present", key),
				Actual:   "missing",
				Fixable:  true,
				FixHint:  fmt.Sprintf("Append %s to .env", key),
				Fix: func(_ context.Context) error {
					return c.appendKey(envPath, key, defaultVal)
				},
			})
			continue
		}

		// 1. Dummy / unchanged secret check (never leaks the actual secret value).
		if isSensitiveKey(exp.Key) && isDummySecret(loc.Value, exp.Value) {
			issues = append(issues, engine.Issue{
				ID:       "env.dummy_secret." + exp.Key,
				Checker:  c.Name(),
				Severity: engine.SeverityWarning,
				Message:  fmt.Sprintf("Key %s still uses a placeholder or default value from %s", exp.Key, exampleBase),
				File:     ".env",
				Line:     loc.Line,
				Expected: "unique local secret",
				Actual:   "placeholder/default value",
				Fixable:  false,
			})
			continue
		}

		// 2. Basic type parity check inferred from .env.example.
		expType := inferType(exp.Value)
		if expType == typeUnknown || loc.Value == "" {
			continue
		}
		if locType := inferType(loc.Value); locType != expType {
			issues = append(issues, engine.Issue{
				ID:       "env.type_mismatch." + exp.Key,
				Checker:  c.Name(),
				Severity: engine.SeverityWarning,
				Message:  fmt.Sprintf("Key %s looks like %s, but %s expects %s", exp.Key, locType, exampleBase, expType),
				File:     ".env",
				Line:     loc.Line,
				Expected: string(expType),
				Actual:   string(locType),
				Fixable:  false,
			})
		}
	}

	return issues, nil
}

func (c *Checker) appendKey(envPath, key, value string) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	// Re-check before writing so repeated fixes stay idempotent.
	existing, _, err := parseEnvFileOptional(envPath)
	if err != nil {
		return err
	}
	for _, e := range existing {
		if e.Key == key {
			return nil
		}
	}

	f, err := os.OpenFile(envPath, os.O_CREATE|os.O_RDWR|os.O_APPEND, 0o600)
	if err != nil {
		return fmt.Errorf("open .env: %w", err)
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		return err
	}

	prefix := ""
	if info.Size() > 0 {
		lastByte := make([]byte, 1)
		if _, err := f.ReadAt(lastByte, info.Size()-1); err == nil && lastByte[0] != '\n' {
			prefix = "\n"
		}
	}

	line := fmt.Sprintf("%s%s=%s\n", prefix, key, value)
	if isSensitiveKey(key) && value == "" {
		line = fmt.Sprintf("%s%s= # TODO: set local secret\n", prefix, key)
	}

	_, err = f.WriteString(line)
	return err
}

func findExampleFile(dir string) string {
	for _, name := range []string{".env.example", ".env.template", ".env.sample"} {
		p := filepath.Join(dir, name)
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p
		}
	}
	return ""
}

func parseEnvFileOptional(path string) ([]entry, bool, error) {
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return nil, false, nil
	}
	entries, err := parseEnvFile(path)
	return entries, true, err
}

func parseEnvFile(path string) ([]entry, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var entries []entry
	scanner := bufio.NewScanner(f)
	lineNum := 0
	for scanner.Scan() {
		lineNum++
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")
		idx := strings.IndexByte(line, '=')
		if idx <= 0 {
			continue
		}
		key := strings.TrimSpace(line[:idx])
		val := cleanValue(strings.TrimSpace(line[idx+1:]))
		entries = append(entries, entry{Key: key, Value: val, Line: lineNum})
	}
	return entries, scanner.Err()
}

func cleanValue(raw string) string {
	if len(raw) >= 2 {
		if (raw[0] == '"' && raw[len(raw)-1] == '"') || (raw[0] == '\'' && raw[len(raw)-1] == '\'') {
			return raw[1 : len(raw)-1]
		}
	}
	// Strip inline comments only when preceded by whitespace (preserves # inside URLs/passwords).
	if idx := strings.Index(raw, " #"); idx != -1 {
		raw = strings.TrimSpace(raw[:idx])
	}
	if idx := strings.Index(raw, "\t#"); idx != -1 {
		raw = strings.TrimSpace(raw[:idx])
	}
	return raw
}

type valueType string

const (
	typeUnknown valueType = ""
	typeInt     valueType = "integer"
	typeBool    valueType = "boolean"
	typeURL     valueType = "url"
	typeString  valueType = "string"
)

func inferType(v string) valueType {
	if v == "" || looksLikePlaceholder(v) {
		return typeUnknown
	}
	if _, err := strconv.Atoi(v); err == nil {
		return typeInt
	}
	low := strings.ToLower(v)
	if low == "true" || low == "false" {
		return typeBool
	}
	for _, scheme := range []string{"http://", "https://", "postgres://", "postgresql://", "redis://", "rediss://", "mysql://", "amqp://"} {
		if strings.HasPrefix(low, scheme) {
			if _, err := url.Parse(v); err == nil {
				return typeURL
			}
		}
	}
	return typeString
}

func isSensitiveKey(key string) bool {
	up := strings.ToUpper(key)
	for _, token := range []string{"SECRET", "PASSWORD", "PASSWD", "TOKEN", "API_KEY", "PRIVATE_KEY", "ACCESS_KEY"} {
		if strings.Contains(up, token) {
			return true
		}
	}
	return false
}

func isDummySecret(actual, example string) bool {
	if actual == "" {
		return false
	}
	if example != "" && actual == example {
		return true
	}
	return looksLikePlaceholder(actual)
}

func looksLikePlaceholder(v string) bool {
	low := strings.ToLower(strings.TrimSpace(v))
	if strings.HasPrefix(low, "<") && strings.HasSuffix(low, ">") {
		return true
	}
	for _, marker := range []string{"changeme", "change_me", "your_", "replace_me", "todo", "example", "dummy", "xxx"} {
		if strings.Contains(low, marker) {
			return true
		}
	}
	return false
}

func safeDefaultValue(key, exampleVal string) string {
	if isSensitiveKey(key) {
		return ""
	}
	return exampleVal
}
