package command

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func write(t *testing.T, s string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), FileName)
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestLoad(t *testing.T) {
	c, err := Load(filepath.Join(t.TempDir(), "missing.yaml"), nil)
	if err != nil || len(c.Commands) != 0 {
		t.Fatalf("missing file: %+v, %v", c, err)
	}
	if c, err := Load(write(t, ""), nil); err != nil || len(c.Commands) != 0 {
		t.Fatalf("empty file: %+v, %v", c, err)
	}

	c, err = Load(write(t, `
commands:
  - name: Tag
    run: cosy tag
    key: Shift+F9
    confirm: true
`), []string{"f5"})
	if err != nil {
		t.Fatal(err)
	}
	got := c.Commands[0]
	if got.Name != "Tag" || got.Run != "cosy tag" || got.Key[0] != "shift+f9" || !got.Confirm {
		t.Errorf("command = %+v", got)
	}
	if k := got.Keys(); len(k) != 2 || k[1] != "f17" {
		t.Errorf("keys = %v", k)
	}
	if got.Timeout != DefaultTimeout {
		t.Errorf("timeout = %v", got.Timeout)
	}
	if got.Label() != "⇧F9" {
		t.Errorf("label = %q", got.Label())
	}

	for name, body := range map[string]string{
		"reserved key":  "commands:\n  - {name: A, run: x, key: f5}\n",
		"duplicate key": "commands:\n  - {name: A, run: x, key: f11}\n  - {name: B, run: y, key: F11}\n",
		"legacy clash":  "commands:\n  - {name: A, run: x, key: shift+f9}\n  - {name: B, run: y, key: f17}\n",
		"no run":        "commands:\n  - {name: A, key: f11}\n",
		"list clash":    "commands:\n  - {name: A, run: x, key: [shift+f7, f5]}\n",
		"unknown field": "commands:\n  - {name: A, run: x, key: f11, cmd: y}\n",
	} {
		if _, err := Load(write(t, body), []string{"f5"}); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestShell(t *testing.T) {
	dir := t.TempDir()
	out, err := Shell{}.Run(context.Background(), dir, "printf '\\033[32mok\\033[0m\\n'; pwd")
	if err != nil || !strings.HasPrefix(out, "ok\n") || !strings.HasSuffix(out, filepath.Base(dir)) {
		t.Errorf("out=%q err=%v", out, err)
	}
	if _, err := (Shell{}).Run(context.Background(), dir, "exit 3"); err == nil {
		t.Error("exit 3: no error")
	}
}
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

func TestKeyList(t *testing.T) {
	c, err := Load(write(t, "commands:\n  - {name: Push, run: commit push, key: [Shift+F7, f7], needs_changes: true}\n"), nil)
	if err != nil {
		t.Fatal(err)
	}
	got := c.Commands[0]
	if k := got.Keys(); strings.Join(k, " ") != "shift+f7 f15 f7" || got.Label() != "⇧F7" || !got.NeedsChanges {
		t.Errorf("keys %v, label %q, needs_changes %v", k, got.Label(), got.NeedsChanges)
	}
}

func TestTimeout(t *testing.T) {
	c, err := Load(write(t, "commands:\n  - {name: Deploy, run: cosy go deploy, key: shift+f10, timeout: 30m}\n"), nil)
	if err != nil || c.Commands[0].Timeout != 30*time.Minute {
		t.Fatalf("%+v %v", c, err)
	}
	if _, err := Load(write(t, "commands:\n  - {name: D, run: x, key: f11, timeout: soon}\n"), nil); err == nil {
		t.Error("timeout: soon accepted")
	}
}
