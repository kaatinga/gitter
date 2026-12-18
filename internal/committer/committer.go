// Package committer runs the `commit` tool (github.com/kaatinga/commit),
// which stages every change, has AI write the message and commits.
package committer

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// Tool runs the commit binary found on PATH under the given name.
type Tool struct {
	bin string
}

// New returns a Tool that runs bin, normally "commit".
func New(bin string) Tool { return Tool{bin: bin} }

// Commit stages all changes in dir and commits them with a generated message.
// It returns what the tool printed, without colours.
func (t Tool) Commit(ctx context.Context, dir string) (string, error) {
	return t.run(ctx, dir)
}

// CommitPush does what Commit does and then pushes.
func (t Tool) CommitPush(ctx context.Context, dir string) (string, error) {
	return t.run(ctx, dir, "push")
}

func (t Tool) run(ctx context.Context, dir string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, t.bin, args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	text := strings.TrimSpace(ansi.Strip(string(out)))
	if err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			return text, fmt.Errorf("%s not found on PATH (go install github.com/kaatinga/commit@latest)", t.bin)
		}
		if ctx.Err() != nil {
			return text, fmt.Errorf("%s: %w", t.bin, ctx.Err())
		}
		return text, fmt.Errorf("%s %s: %w", t.bin, strings.Join(args, " "), err)
	}
	return text, nil
}

// Summary picks the line of the tool's output worth showing: the commit
// message after "Added commit:", else the last non-empty line.
func Summary(out string) string {
	lines := strings.Split(out, "\n")
	for i, l := range lines {
		if strings.Contains(l, "Added commit:") {
			for _, next := range lines[i+1:] {
				if s := strings.TrimSpace(next); s != "" {
					return s
				}
			}
		}
	}
	for _, l := range slices.Backward(lines) {
		if s := strings.TrimSpace(l); s != "" {
			return s
		}
	}
	return ""
}
