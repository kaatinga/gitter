package command

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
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
	if got.Name != "Tag" || got.Run != "cosy tag" || got.Key != "shift+f9" || !got.Confirm {
		t.Errorf("command = %+v", got)
	}
	if k := got.Keys(); len(k) != 2 || k[1] != "f17" {
		t.Errorf("keys = %v", k)
	}
	if got.Label() != "⇧F9" {
		t.Errorf("label = %q", got.Label())
	}

	for name, body := range map[string]string{
		"reserved key":  "commands:\n  - {name: A, run: x, key: f5}\n",
		"duplicate key": "commands:\n  - {name: A, run: x, key: f11}\n  - {name: B, run: y, key: F11}\n",
		"legacy clash":  "commands:\n  - {name: A, run: x, key: shift+f9}\n  - {name: B, run: y, key: f17}\n",
		"no run":        "commands:\n  - {name: A, key: f11}\n",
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
