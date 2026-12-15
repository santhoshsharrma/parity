package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"
)

const (
	hookStartMarker = "# >>> parity-hook >>>"
	hookEndMarker   = "# <<< parity-hook <<<"
)

func newInitCmd(dir *string) *cobra.Command {
	var installHook bool

	cmd := &cobra.Command{
		Use:   "init",
		Short: "Initialize parity integration for the current repository",
		RunE: func(_ *cobra.Command, _ []string) error {
			absDir, err := filepath.Abs(*dir)
			if err != nil {
				return &ExitError{Code: 2, Err: err}
			}
			if !installHook {
				fmt.Println("Nothing specified. Run `parity init --hook` to install the git post-merge hook.")
				return nil
			}
			hookPath, alreadyInstalled, err := installPostMergeHook(absDir)
			if err != nil {
				return &ExitError{Code: 2, Err: err}
			}
			if alreadyInstalled {
				fmt.Printf("✓ Git post-merge hook already configured at %s\n", hookPath)
				return nil
			}
			fmt.Printf("✓ Installed parity post-merge hook at %s\n", hookPath)
			return nil
		},
	}

	cmd.Flags().BoolVar(&installHook, "hook", false, "Install an idempotent .git/hooks/post-merge check")
	return cmd
}

func installPostMergeHook(projectDir string) (string, bool, error) {
	gitDir, err := resolveGitDir(projectDir)
	if err != nil {
		return "", false, err
	}

	hooksDir := filepath.Join(gitDir, "hooks")
	if err := os.MkdirAll(hooksDir, 0o755); err != nil {
		return "", false, fmt.Errorf("create hooks dir: %w", err)
	}

	hookPath := filepath.Join(hooksDir, "post-merge")
	existingBytes, err := os.ReadFile(hookPath)
	if err != nil && !os.IsNotExist(err) {
		return "", false, fmt.Errorf("read post-merge hook: %w", err)
	}

	existing := string(existingBytes)
	if strings.Contains(existing, hookStartMarker) {
		return hookPath, true, nil
	}

	snippet := strings.Join([]string{
		hookStartMarker,
		"if command -v parity >/dev/null 2>&1; then",
		"  parity check || true",
		"fi",
		hookEndMarker,
	}, "\n") + "\n"

	var updated string
	if strings.TrimSpace(existing) == "" {
		updated = "#!/usr/bin/env sh\n\n" + snippet
	} else {
		sep := "\n"
		if !strings.HasSuffix(existing, "\n") {
			sep = "\n\n"
		}
		updated = existing + sep + snippet
	}

	if err := os.WriteFile(hookPath, []byte(updated), 0o755); err != nil {
		return "", false, fmt.Errorf("write post-merge hook: %w", err)
	}
	return hookPath, false, nil
}

func resolveGitDir(startDir string) (string, error) {
	cur := startDir
	for {
		dotGit := filepath.Join(cur, ".git")
		info, err := os.Stat(dotGit)
		if err == nil {
			if info.IsDir() {
				return dotGit, nil
			}
			raw, readErr := os.ReadFile(dotGit)
			if readErr != nil {
				return "", readErr
			}
			line := strings.TrimSpace(string(raw))
			if strings.HasPrefix(line, "gitdir:") {
				target := strings.TrimSpace(strings.TrimPrefix(line, "gitdir:"))
				if !filepath.IsAbs(target) {
					target = filepath.Join(cur, target)
				}
				return filepath.Clean(target), nil
			}
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			break
		}
		cur = parent
	}
	return "", fmt.Errorf("no .git directory found in %s or parent directories", startDir)
}
