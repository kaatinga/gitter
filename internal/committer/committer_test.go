package committer

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSummary(t *testing.T) {
	tests := map[string]string{
		"💪 Added commit:\nFix the gateway docs\n\nMore detail\n": "Fix the gateway docs",
		"Nothing is changed, no commit is needed.":               "Nothing is changed, no commit is needed.",
		"💪 Added commit:\nAdd X\nEverything up-to-date\n":        "Add X",
		"error: something\nfatal: bad thing\n":                   "fatal: bad thing",
		"":                                                       "",
	}
	for in, want := range tests {
		if got := Summary(in); got != want {
			t.Errorf("Summary(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestRun uses a stand-in script to check arguments, working folder and
// colour stripping.
func TestRun(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "fakecommit")
	script := "#!/bin/sh\nprintf '\\033[36m%s|%s\\033[0m\\n' \"$(pwd -P)\" \"$*\"\n"
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	dir, _ := filepath.EvalSymlinks(t.TempDir())

	out, err := New(bin).CommitPush(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	if out != dir+"|push" {
		t.Errorf("out = %q", out)
	}

	if _, err := New("no-such-commit-tool").Commit(context.Background(), dir); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Errorf("missing tool: err = %v", err)
	}
}
