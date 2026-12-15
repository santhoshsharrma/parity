package port

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/santhoshsharrma/parity/internal/engine"
)

type Checker struct{}

func New() *Checker {
	return &Checker{}
}

func (c *Checker) Name() string { return "port" }

type portTarget struct {
	Key  string
	Port int
	File string
	Line int
}

func (c *Checker) Check(_ context.Context, projectDir string) ([]engine.Issue, error) {
	targets := discoverAppPorts(projectDir)
	if len(targets) == 0 {
		return nil, nil
	}

	seenPorts := make(map[int]bool, len(targets))
	var issues []engine.Issue

	for _, t := range targets {
		if seenPorts[t.Port] {
			continue
		}
		seenPorts[t.Port] = true

		if err := probeTCPPort(t.Port); err != nil {
			issues = append(issues, engine.Issue{
				ID:       fmt.Sprintf("port.collision.%d", t.Port),
				Checker:  c.Name(),
				Severity: engine.SeverityError,
				Message:  fmt.Sprintf("Port %d (%s) is already in use by another local process", t.Port, t.Key),
				File:     t.File,
				Line:     t.Line,
				Expected: fmt.Sprintf("port %d available", t.Port),
				Actual:   "address already in use",
				Fixable:  false,
			})
		}
	}

	return issues, nil
}

func probeTCPPort(port int) error {
	ln, err := net.Listen("tcp", fmt.Sprintf(":%d", port))
	if err != nil {
		return err
	}
	_ = ln.Close()
	return nil
}

func discoverAppPorts(projectDir string) []portTarget {
	for _, filename := range []string{".env", ".env.example", ".env.template"} {
		path := filepath.Join(projectDir, filename)
		f, err := os.Open(path)
		if err != nil {
			continue
		}

		var targets []portTarget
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
			if !isAppBindPortKey(key) {
				continue
			}

			rawVal := strings.Trim(strings.TrimSpace(line[idx+1:]), `"'`)
			if sp := strings.Index(rawVal, " #"); sp != -1 {
				rawVal = strings.TrimSpace(rawVal[:sp])
			}
			p, err := strconv.Atoi(rawVal)
			if err != nil || p < 1 || p > 65535 {
				continue
			}

			targets = append(targets, portTarget{
				Key:  key,
				Port: p,
				File: filename,
				Line: lineNum,
			})
		}
		_ = f.Close()
		return targets
	}
	return nil
}

func isAppBindPortKey(key string) bool {
	switch strings.ToUpper(key) {
	case "PORT", "APP_PORT", "SERVER_PORT", "API_PORT", "HTTP_PORT", "WEB_PORT", "FRONTEND_PORT", "BACKEND_PORT":
		return true
	default:
		return strings.HasSuffix(strings.ToUpper(key), "_LISTEN_PORT")
	}
}
