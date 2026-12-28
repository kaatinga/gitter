package git

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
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

func TestStatusConflictAndUpstream(t *testing.T) {
	st := parseStatus([]byte("## main...origin/main [behind 1]\x00UU a.go\x00 M b.go\x00"))
	if !st.Conflicted() || !st.HasUpstream() {
		t.Errorf("conflicted=%v upstream=%v", st.Conflicted(), st.HasUpstream())
	}
	st = parseStatus([]byte("## main\x00 M b.go\x00AA c.go\x00"))
	if !st.Conflicted() || st.HasUpstream() {
		t.Errorf("conflicted=%v upstream=%v", st.Conflicted(), st.HasUpstream())
	}
	st = parseStatus([]byte("## main...origin/main\x00 M b.go\x00?? d\x00"))
	if st.Conflicted() {
		t.Error("clean merge state reported as conflicted")
	}
}

// TestPullConflict builds a remote and a clone that changed the same line,
// pulls, and checks the conflict shows in Status.
func TestPullConflict(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	base := t.TempDir()
	env := append(os.Environ(),
		"GIT_AUTHOR_NAME=T", "GIT_AUTHOR_EMAIL=t@example.com",
		"GIT_COMMITTER_NAME=T", "GIT_COMMITTER_EMAIL=t@example.com",
		"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1")
	gitIn := func(dir string, args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		cmd.Env = env
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	write := func(path, s string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	remote, a, b := filepath.Join(base, "remote.git"), filepath.Join(base, "a"), filepath.Join(base, "b")
	gitIn(base, "init", "-q", "--bare", "-b", "main", remote)
	gitIn(base, "clone", "-q", remote, a)
	write(filepath.Join(a, "f.txt"), "one\n")
	gitIn(a, "add", ".")
	gitIn(a, "commit", "-q", "-m", "one")
	gitIn(a, "push", "-q", "origin", "main")
	gitIn(base, "clone", "-q", remote, b)

	write(filepath.Join(a, "f.txt"), "from a\n")
	gitIn(a, "commit", "-q", "-am", "a")
	gitIn(a, "push", "-q", "origin", "main")
	write(filepath.Join(b, "f.txt"), "from b\n")
	gitIn(b, "commit", "-q", "-am", "b")
	gitIn(b, "config", "pull.rebase", "false")

	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	t.Setenv("GIT_AUTHOR_NAME", "T")
	t.Setenv("GIT_AUTHOR_EMAIL", "t@example.com")
	t.Setenv("GIT_COMMITTER_NAME", "T")
	t.Setenv("GIT_COMMITTER_EMAIL", "t@example.com")
	cli := NewCLI(2)
	out, err := cli.Pull(context.Background(), b)
	if err == nil || !strings.Contains(out, "CONFLICT") {
		t.Fatalf("pull: err=%v out=%q", err, out)
	}
	st, err := cli.Status(context.Background(), b)
	if err != nil || !st.Conflicted() {
		t.Fatalf("status after conflict: %+v err=%v", st, err)
	}

	// Pulling into the clean clone a works and says so.
	out, err = cli.Pull(context.Background(), a)
	if err != nil || !strings.Contains(out, "Already up to date") {
		t.Fatalf("pull a: err=%v out=%q", err, out)
	}
}

// TestDivergedMerge: with no pull.rebase/pull.ff set, a pull of diverged
// branches fails; merging the upstream then succeeds when the changes do not
// overlap and leaves a conflict when they do.
func TestDivergedMerge(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	for _, v := range []string{"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=T", "GIT_AUTHOR_EMAIL=t@example.com",
		"GIT_COMMITTER_NAME=T", "GIT_COMMITTER_EMAIL=t@example.com"} {
		k, val, _ := strings.Cut(v, "=")
		t.Setenv(k, val)
	}
	gitIn := func(dir string, args ...string) {
		t.Helper()
		if out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	write := func(path, s string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// setup returns a clone b that diverged from the remote: a pushed a change
	// to aFile, b committed one to bFile.
	setup := func(aFile, bFile string) string {
		base := t.TempDir()
		remote, a, b := filepath.Join(base, "r.git"), filepath.Join(base, "a"), filepath.Join(base, "b")
		gitIn(base, "init", "-q", "--bare", "-b", "main", remote)
		gitIn(base, "clone", "-q", remote, a)
		write(filepath.Join(a, "f.txt"), "one\n")
		gitIn(a, "add", ".")
		gitIn(a, "commit", "-q", "-m", "one")
		gitIn(a, "push", "-q", "origin", "main")
		gitIn(base, "clone", "-q", remote, b)
		write(filepath.Join(a, aFile), "from a\n")
		gitIn(a, "add", ".")
		gitIn(a, "commit", "-q", "-m", "a")
		gitIn(a, "push", "-q", "origin", "main")
		write(filepath.Join(b, bFile), "from b\n")
		gitIn(b, "add", ".")
		gitIn(b, "commit", "-q", "-m", "b")
		return b
	}
	cli := NewCLI(2)
	ctx := context.Background()

	b := setup("a.txt", "b.txt")
	out, err := cli.Pull(ctx, b)
	if err == nil || !Diverged(out) {
		t.Fatalf("pull of diverged branches: err=%v out=%q", err, out)
	}
	up, out, err := cli.MergeUpstream(ctx, b)
	if err != nil || up != "origin/main" {
		t.Fatalf("merge: upstream=%q err=%v out=%q", up, err, out)
	}
	if st, _ := cli.Status(ctx, b); len(st.Changes) != 0 || strings.Contains(st.Branch, "behind") {
		t.Errorf("after merge: %+v", st)
	}

	b = setup("f.txt", "f.txt")
	if out, err := cli.Pull(ctx, b); err == nil || !Diverged(out) {
		t.Fatalf("pull: err=%v out=%q", err, out)
	}
	_, out, err = cli.MergeUpstream(ctx, b)
	if err == nil || !strings.Contains(out, "CONFLICT") {
		t.Fatalf("conflicting merge: err=%v out=%q", err, out)
	}
	if st, _ := cli.Status(ctx, b); !st.Conflicted() {
		t.Errorf("conflict not in status: %+v", st)
	}
}

func TestAhead(t *testing.T) {
	for branch, want := range map[string]int{
		"main...origin/main":                     0,
		"main...origin/main [ahead 6]":           6,
		"main...origin/main [ahead 2, behind 1]": 2,
		"main...origin/main [behind 3]":          0,
		"main":                                   0,
		"No commits yet on main":                 0,
	} {
		if got := (Status{Branch: branch}).Ahead(); got != want {
			t.Errorf("%q: Ahead() = %d, want %d", branch, got, want)
		}
	}
}
