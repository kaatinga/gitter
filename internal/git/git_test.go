package git

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestParseStatus(t *testing.T) {
	out := "## main...origin/main [ahead 1]\x00 M a.go\x00R  new.go\x00old.go\x00?? dir/\x00A  b.go\x00"
	st := parseStatus([]byte(out))
	if st.Branch != "main...origin/main [ahead 1]" {
		t.Errorf("branch = %q", st.Branch)
	}
	want := []Change{
		{X: ' ', Y: 'M', Path: "a.go"},
		{X: 'R', Y: ' ', Path: "new.go", Orig: "old.go"},
		{X: '?', Y: '?', Path: "dir/"},
		{X: 'A', Y: ' ', Path: "b.go"},
	}
	if len(st.Changes) != len(want) {
		t.Fatalf("changes = %+v", st.Changes)
	}
	for i := range want {
		if st.Changes[i] != want[i] {
			t.Errorf("change %d = %+v, want %+v", i, st.Changes[i], want[i])
		}
	}
}

func TestParseLog(t *testing.T) {
	out := "abc1234\x1f2026-12-18\x1fAnna\x1fHEAD -> main\x1ffix: a\x1fb\x1e\ndef5678\x1f2026-12-17\x1fBob\x1f\x1finit\x1e\n"
	got := parseLog([]byte(out))
	if len(got) != 2 {
		t.Fatalf("got %+v", got)
	}
	if got[0].Subject != "fix: a\x1fb" || got[0].Refs != "HEAD -> main" {
		t.Errorf("first = %+v", got[0])
	}
	if got[1].Hash != "def5678" || got[1].Refs != "" {
		t.Errorf("second = %+v", got[1])
	}
}

func TestCLIAgainstRealRepo(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	dir := t.TempDir()
	gitRun := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=T", "GIT_AUTHOR_EMAIL=t@example.com",
			"GIT_COMMITTER_NAME=T", "GIT_COMMITTER_EMAIL=t@example.com",
			"GIT_CONFIG_GLOBAL=/dev/null")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	gitRun("init", "-q", "-b", "main")

	cli := NewCLI(2)
	ctx := context.Background()

	commits, err := cli.Log(ctx, dir, 10)
	if err != nil || len(commits) != 0 {
		t.Fatalf("empty repo: commits=%v err=%v", commits, err)
	}

	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("a"), 0o644); err != nil {
		t.Fatal(err)
	}
	st, err := cli.Status(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Changes) != 1 || !st.Changes[0].Untracked() {
		t.Fatalf("status = %+v", st)
	}

	gitRun("add", ".")
	gitRun("commit", "-q", "-m", "first")
	commits, err = cli.Log(ctx, dir, 10)
	if err != nil || len(commits) != 1 || commits[0].Subject != "first" {
		t.Fatalf("commits=%+v err=%v", commits, err)
	}
	st, err = cli.Status(ctx, dir)
	if err != nil || len(st.Changes) != 0 {
		t.Fatalf("clean status = %+v err=%v", st, err)
	}
}
