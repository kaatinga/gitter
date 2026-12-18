// Package git reads repository state by running the git command line tool.
package git

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
)

// Change is one entry of `git status`.
type Change struct {
	X, Y byte   // index and worktree status codes, as in `git status --short`
	Path string // current path
	Orig string // previous path of a rename or copy, else empty
}

// Untracked reports whether the file is not known to git.
func (c Change) Untracked() bool { return c.X == '?' && c.Y == '?' }

// Unmerged reports whether the file has an unresolved merge conflict: the
// status codes DD, AU, UD, UA, DU, AA and UU of `git status`.
func (c Change) Unmerged() bool {
	return c.X == 'U' || c.Y == 'U' || (c.X == 'A' && c.Y == 'A') || (c.X == 'D' && c.Y == 'D')
}

// Status is the working tree state of a repository.
type Status struct {
	Branch  string // the `## ...` header: branch, upstream, ahead/behind
	Changes []Change
}

// Conflicted reports whether any file has an unresolved merge conflict.
func (s Status) Conflicted() bool {
	for _, c := range s.Changes {
		if c.Unmerged() {
			return true
		}
	}
	return false
}

// HasUpstream reports whether the checked-out branch tracks a remote branch:
// the header then reads "main...origin/main".
func (s Status) HasUpstream() bool {
	return strings.Contains(s.Branch, "...")
}

// Commit is one entry of `git log`.
type Commit struct {
	Hash    string
	Date    string
	Author  string
	Refs    string // decorations such as "HEAD -> main, origin/main"
	Subject string
}

// CLI runs the git binary. Its methods are safe for concurrent use; at most
// the configured number of git processes run at once.
type CLI struct {
	slots chan struct{}
}

// NewCLI returns a CLI that runs up to parallel git processes at a time.
func NewCLI(parallel int) *CLI {
	if parallel < 1 {
		parallel = 1
	}
	return &CLI{slots: make(chan struct{}, parallel)}
}

// Status returns the branch header and the changed files of the repository
// at dir.
func (c *CLI) Status(ctx context.Context, dir string) (Status, error) {
	out, err := c.run(ctx, dir, "status", "--porcelain=v1", "-z", "--branch")
	if err != nil {
		return Status{}, err
	}
	return parseStatus(out), nil
}

// Log returns up to limit commits reachable from HEAD, newest first. A
// repository without commits yields none and no error.
func (c *CLI) Log(ctx context.Context, dir string, limit int) ([]Commit, error) {
	out, err := c.run(ctx, dir,
		"-c", "log.showSignature=false",
		"log", fmt.Sprintf("-n%d", limit), "--no-color", "--date=short",
		"--format=%h%x1f%ad%x1f%an%x1f%D%x1f%s%x1e",
	)
	if err != nil {
		if strings.Contains(err.Error(), "does not have any commits") {
			return nil, nil
		}
		return nil, err
	}
	return parseLog(out), nil
}

// Pull runs `git pull` in dir and returns its output. It never waits for a
// person: no merge-commit editor, no credential prompt, and no controlling
// terminal, so ssh fails instead of asking for a passphrase over the screen.
// A conflict leaves the merge or rebase in progress, as on the command line.
func (c *CLI) Pull(ctx context.Context, dir string) (string, error) {
	select {
	case c.slots <- struct{}{}:
	case <-ctx.Done():
		return "", ctx.Err()
	}
	defer func() { <-c.slots }()

	cmd := exec.CommandContext(ctx, "git", "-C", dir, "pull", "--no-edit")
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GIT_MERGE_AUTOEDIT=no", "LC_ALL=C")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	out, err := cmd.CombinedOutput()
	text := strings.TrimSpace(string(out))
	if err != nil && ctx.Err() != nil {
		return text, fmt.Errorf("git pull: %w", ctx.Err())
	}
	if err != nil {
		return text, fmt.Errorf("git pull: %w", err)
	}
	return text, nil
}

func (c *CLI) run(ctx context.Context, dir string, args ...string) ([]byte, error) {
	select {
	case c.slots <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	defer func() { <-c.slots }()

	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...)
	// Read-only: never take the index lock, so a commit running elsewhere is
	// not disturbed. LC_ALL keeps messages parseable.
	cmd.Env = append(os.Environ(), "GIT_OPTIONAL_LOCKS=0", "LC_ALL=C")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		if _, ok := errors.AsType[*exec.ExitError](err); ok {
			return nil, fmt.Errorf("git: %s", strings.TrimSpace(stderr.String()))
		}
		return nil, err
	}
	return out, nil
}

// parseStatus reads `git status --porcelain=v1 -z --branch`. Entries are
// NUL-terminated; a rename or copy is followed by an extra entry holding the
// original path.
func parseStatus(out []byte) Status {
	var st Status
	fields := strings.Split(string(out), "\x00")
	for i := 0; i < len(fields); i++ {
		f := fields[i]
		switch {
		case f == "":
			continue
		case strings.HasPrefix(f, "## "):
			st.Branch = f[3:]
			continue
		case len(f) < 4:
			continue
		}
		ch := Change{X: f[0], Y: f[1], Path: f[3:]}
		if (ch.X == 'R' || ch.X == 'C') && i+1 < len(fields) {
			i++
			ch.Orig = fields[i]
		}
		st.Changes = append(st.Changes, ch)
	}
	return st
}

// parseLog reads the record/unit-separated format that Log asks for.
func parseLog(out []byte) []Commit {
	var commits []Commit
	for rec := range strings.SplitSeq(string(out), "\x1e") {
		rec = strings.TrimLeft(rec, "\n")
		if rec == "" {
			continue
		}
		p := strings.SplitN(rec, "\x1f", 5)
		if len(p) != 5 {
			continue
		}
		commits = append(commits, Commit{Hash: p[0], Date: p[1], Author: p[2], Refs: p[3], Subject: p[4]})
	}
	return commits
}
