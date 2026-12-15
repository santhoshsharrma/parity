package docker

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/compose-spec/compose-go/v2/loader"
	"github.com/compose-spec/compose-go/v2/types"
	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/client"

	"github.com/santhoshsharrma/parity/internal/engine"
)

type Checker struct{}

func New() *Checker {
	return &Checker{}
}

func (c *Checker) Name() string { return "docker" }

func (c *Checker) Check(ctx context.Context, projectDir string) ([]engine.Issue, error) {
	composeFile := findComposeFile(projectDir)
	if composeFile == "" {
		return nil, nil
	}

	composePath := filepath.Join(projectDir, composeFile)
	defaultProject := sanitizeProjectName(filepath.Base(projectDir))

	project, err := loader.LoadWithContext(ctx, types.ConfigDetails{
		WorkingDir:  projectDir,
		ConfigFiles: []types.ConfigFile{{Filename: composePath}},
		Environment: loadEnvMapping(projectDir),
	}, func(opts *loader.Options) {
		opts.SetProjectName(defaultProject, false)
		opts.SkipConsistencyCheck = true
	})
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", composeFile, err)
	}

	cli, err := client.NewClientWithOpts(client.FromEnv, client.WithAPIVersionNegotiation())
	if err != nil {
		return nil, fmt.Errorf("init docker client: %w", err)
	}
	defer cli.Close()

	if _, err := cli.Ping(ctx, client.PingOptions{}); err != nil {
		return []engine.Issue{{
			ID:       "docker.daemon.unreachable",
			Checker:  c.Name(),
			Severity: engine.SeverityError,
			Message:  "Docker daemon is not running or unreachable",
			File:     composeFile,
			Expected: "running Docker daemon",
			Actual:   "unreachable",
			Fixable:  false,
		}}, nil
	}

	listRes, err := cli.ContainerList(ctx, client.ContainerListOptions{All: true})
	if err != nil {
		return nil, fmt.Errorf("list containers: %w", err)
	}

	projectContainers := make(map[string]container.Summary)
	otherUsedPorts := make(map[int]string)

	for _, ctr := range listRes.Items {
		proj := ctr.Labels["com.docker.compose.project"]
		svc := ctr.Labels["com.docker.compose.service"]

		if proj == project.Name && svc != "" {
			if existing, ok := projectContainers[svc]; !ok || string(existing.State) != "running" {
				projectContainers[svc] = ctr
			}
			continue
		}

		if string(ctr.State) == "running" {
			name := containerDisplayName(ctr)
			for _, p := range ctr.Ports {
				if p.PublicPort > 0 && (p.Type == "" || p.Type == "tcp") {
					otherUsedPorts[int(p.PublicPort)] = name
				}
			}
		}
	}

	var issues []engine.Issue

	for svcName, svc := range project.Services {
		if len(svc.Profiles) > 0 {
			continue
		}

		ctr, exists := projectContainers[svcName]
		serviceIsRunning := exists && string(ctr.State) == "running"

		for _, portCfg := range svc.Ports {
			if portCfg.Protocol != "" && portCfg.Protocol != "tcp" {
				continue
			}
			hostPort, err := strconv.Atoi(portCfg.Published)
			if err != nil || hostPort <= 0 {
				continue
			}

			if blocker, occupied := otherUsedPorts[hostPort]; occupied {
				issues = append(issues, engine.Issue{
					ID:       fmt.Sprintf("docker.port_collision.%s.%d", svcName, hostPort),
					Checker:  c.Name(),
					Severity: engine.SeverityError,
					Message:  fmt.Sprintf("Host port %d for service %q is occupied by container %s", hostPort, svcName, blocker),
					File:     composeFile,
					Expected: fmt.Sprintf("port %d free for %s", hostPort, svcName),
					Actual:   fmt.Sprintf("in use by %s", blocker),
					Fixable:  false,
				})
			} else if !serviceIsRunning && !isPortFree(hostPort) {
				issues = append(issues, engine.Issue{
					ID:       fmt.Sprintf("docker.port_collision.%s.%d", svcName, hostPort),
					Checker:  c.Name(),
					Severity: engine.SeverityError,
					Message:  fmt.Sprintf("Host port %d for service %q is already in use by a local host process", hostPort, svcName),
					File:     composeFile,
					Expected: fmt.Sprintf("port %d free for %s", hostPort, svcName),
					Actual:   "address already in use",
					Fixable:  false,
				})
			}
		}
		targetSvc := svcName

		// 1. Missing container.
		if !exists {
			issues = append(issues, engine.Issue{
				ID:       "docker.missing." + targetSvc,
				Checker:  c.Name(),
				Severity: engine.SeverityError,
				Message:  fmt.Sprintf("Service %q is defined in %s but has no container", targetSvc, composeFile),
				File:     composeFile,
				Expected: "running container",
				Actual:   "missing",
				Fixable:  true,
				FixHint:  fmt.Sprintf("Run `docker compose up -d %s`", targetSvc),
				Fix: func(fixCtx context.Context) error {
					return runComposeUp(fixCtx, projectDir, composeFile, targetSvc)
				},
			})
			continue
		}

		// 2. Stopped / exited / dead container.
		if !serviceIsRunning {
			issues = append(issues, engine.Issue{
				ID:       "docker.stopped." + targetSvc,
				Checker:  c.Name(),
				Severity: engine.SeverityError,
				Message:  fmt.Sprintf("Service %q container is %s (%s)", targetSvc, ctr.State, ctr.Status),
				File:     composeFile,
				Expected: "running",
				Actual:   string(ctr.State),
				Fixable:  true,
				FixHint:  fmt.Sprintf("Start %s via `docker compose up -d %s`", targetSvc, targetSvc),
				Fix: func(fixCtx context.Context) error {
					return runComposeUp(fixCtx, projectDir, composeFile, targetSvc)
				},
			})
			continue
		}

		// 3. Stale image tag mismatch (when service specifies an explicit image).
		if svc.Image != "" {
			wantImg := normalizeImageRef(svc.Image)
			gotImg := normalizeImageRef(ctr.Image)
			if wantImg != gotImg {
				issues = append(issues, engine.Issue{
					ID:       "docker.image_drift." + targetSvc,
					Checker:  c.Name(),
					Severity: engine.SeverityError,
					Message:  fmt.Sprintf("Service %q is running %s, but %s specifies %s", targetSvc, ctr.Image, composeFile, svc.Image),
					File:     composeFile,
					Expected: svc.Image,
					Actual:   ctr.Image,
					Fixable:  true,
					FixHint:  fmt.Sprintf("Recreate %s with %s", targetSvc, svc.Image),
					Fix: func(fixCtx context.Context) error {
						return runComposeUp(fixCtx, projectDir, composeFile, targetSvc)
					},
				})
			}
		}
	}

	return issues, nil
}

func runComposeUp(ctx context.Context, projectDir, composeFile, service string) error {
	cmd := exec.CommandContext(ctx, "docker", "compose", "-f", composeFile, "up", "-d", service)
	cmd.Dir = projectDir
	out, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg != "" {
			return fmt.Errorf("%w: %s", err, msg)
		}
		return err
	}
	return nil
}

func findComposeFile(dir string) string {
	for _, name := range []string{"compose.yaml", "compose.yml", "docker-compose.yaml", "docker-compose.yml"} {
		p := filepath.Join(dir, name)
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return name
		}
	}
	return ""
}

func loadEnvMapping(projectDir string) types.Mapping {
	envMap := make(types.Mapping)
	for _, name := range []string{".env.example", ".env"} {
		f, err := os.Open(filepath.Join(projectDir, name))
		if err != nil {
			continue
		}
		scanner := bufio.NewScanner(f)
		for scanner.Scan() {
			line := strings.TrimSpace(scanner.Text())
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			line = strings.TrimPrefix(line, "export ")
			if idx := strings.IndexByte(line, '='); idx > 0 {
				k := strings.TrimSpace(line[:idx])
				v := strings.Trim(strings.TrimSpace(line[idx+1:]), `"'`)
				envMap[k] = v
			}
		}
		_ = f.Close()
	}
	for _, kv := range os.Environ() {
		if idx := strings.IndexByte(kv, '='); idx > 0 {
			envMap[kv[:idx]] = kv[idx+1:]
		}
	}
	return envMap
}

var invalidProjectChars = regexp.MustCompile(`[^a-z0-9_-]+`)

func sanitizeProjectName(name string) string {
	s := strings.ToLower(strings.TrimSpace(name))
	s = invalidProjectChars.ReplaceAllString(s, "")
	if s == "" {
		return "default"
	}
	return s
}

func normalizeImageRef(ref string) string {
	s := strings.TrimSpace(ref)
	s = strings.TrimPrefix(s, "docker.io/library/")
	s = strings.TrimPrefix(s, "library/")
	if strings.Contains(s, "@") {
		return s
	}
	lastSlash := strings.LastIndexByte(s, '/')
	lastColon := strings.LastIndexByte(s, ':')
	if lastColon <= lastSlash {
		s += ":latest"
	}
	return s
}

func containerDisplayName(ctr container.Summary) string {
	if len(ctr.Names) > 0 {
		return strings.TrimPrefix(ctr.Names[0], "/")
	}
	if len(ctr.ID) >= 12 {
		return ctr.ID[:12]
	}
	return ctr.ID
}

func isPortFree(port int) bool {
	ln, err := net.Listen("tcp", fmt.Sprintf(":%d", port))
	if err != nil {
		return false
	}
	_ = ln.Close()
	return true
}
