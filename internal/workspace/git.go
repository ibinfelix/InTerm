//go:build windows

package workspace

import (
	"context"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// GitStatus captures live repository state for FR-14.
type GitStatus struct {
	IsRepo    bool   `json:"isRepo"`
	Branch    string `json:"branch"`
	Staged    int    `json:"staged"`
	Modified  int    `json:"modified"`
	Untracked int    `json:"untracked"`
	Ahead     int    `json:"ahead"`
	Behind    int    `json:"behind"`
}

// FetchGitStatus executes non-blocking `git status --porcelain=v2 --branch` in dir (FR-14).
func FetchGitStatus(ctx context.Context, dir string) GitStatus {
	if strings.TrimSpace(dir) == "" {
		return GitStatus{}
	}
	runCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()

	cmd := exec.CommandContext(runCtx, "git", "status", "--porcelain=v2", "--branch")
	cmd.Dir = dir
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	out, err := cmd.Output()
	if err != nil {
		return GitStatus{IsRepo: false}
	}
	return ParseGitPorcelainV2(string(out))
}

// ParseGitPorcelainV2 parses the output of `git status --porcelain=v2 --branch`.
func ParseGitPorcelainV2(output string) GitStatus {
	st := GitStatus{IsRepo: true}
	var oid string

	for _, line := range strings.Split(strings.ReplaceAll(output, "\r\n", "\n"), "\n") {
		if line == "" {
			continue
		}
		switch {
		case strings.HasPrefix(line, "# branch.oid "):
			oid = strings.TrimSpace(strings.TrimPrefix(line, "# branch.oid "))
		case strings.HasPrefix(line, "# branch.head "):
			head := strings.TrimSpace(strings.TrimPrefix(line, "# branch.head "))
			if head == "(detached)" && len(oid) >= 7 {
				st.Branch = "HEAD@" + oid[:7]
			} else {
				st.Branch = head
			}
		case strings.HasPrefix(line, "# branch.ab "):
			parts := strings.Fields(strings.TrimPrefix(line, "# branch.ab "))
			for _, p := range parts {
				if strings.HasPrefix(p, "+") {
					if n, err := strconv.Atoi(strings.TrimPrefix(p, "+")); err == nil {
						st.Ahead = n
					}
				} else if strings.HasPrefix(p, "-") {
					if n, err := strconv.Atoi(strings.TrimPrefix(p, "-")); err == nil {
						st.Behind = n
					}
				}
			}
		case strings.HasPrefix(line, "1 ") || strings.HasPrefix(line, "2 ") || strings.HasPrefix(line, "u "):
			fields := strings.Fields(line)
			if len(fields) >= 2 && len(fields[1]) == 2 {
				xy := fields[1]
				if xy[0] != '.' {
					st.Staged++
				}
				if xy[1] != '.' {
					st.Modified++
				}
			}
		case strings.HasPrefix(line, "? "):
			st.Untracked++
		}
	}

	if st.Branch == "" {
		st.Branch = "HEAD"
	}
	return st
}
