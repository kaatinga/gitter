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
)

// Change is one entry of `git status`.
type Change struct {
	X, Y byte   // index and worktree status codes, as in `git status --short`
	Path string // current path
	Orig string // previous path of a rename or copy, else empty
}

// Untracked reports whether the file is not known to git.
func (c Change) Untracked() bool { return c.X == '?' && c.Y == '?' }

// Status is the working tree state of a repository.
type Status struct {
	Branch  string // the `## ...` header: branch, upstream, ahead/behind
	Changes []Change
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
