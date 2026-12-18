package automerge_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kaatinga/gitter/internal/automerge"
	"github.com/kaatinga/gitter/internal/git"
)

const goMod = `module example.com/app

go 1.25.0

require (
	example.com/a v1.0.0
	example.com/b v1.0.0
)
`

const goSum = `example.com/a v1.0.0 h1:aaa=
example.com/b v1.0.0 h1:bbb=
`

// TestDriverOnRealMerge builds gitter, registers it as git's go.mod driver
// and merges diverged clones: once with changes git's line merge calls a
// conflict but that touch different modules, once with a real dispute.
func TestDriverOnRealMerge(t *testing.T) {
	if testing.Short() {
		t.Skip("builds gitter")
	}
	tmp := t.TempDir()
	// Build before HOME moves, so go keeps its own module cache.
	exe := filepath.Join(tmp, "gitter")
	if out, err := exec.Command("go", "build", "-o", exe, "github.com/kaatinga/gitter").CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	// HOME moves so GitArgs writes its attributes file under the test folder.
	for k, v := range map[string]string{
		"HOME": tmp, "GIT_CONFIG_GLOBAL": "/dev/null", "GIT_CONFIG_NOSYSTEM": "1",
		"GIT_AUTHOR_NAME": "T", "GIT_AUTHOR_EMAIL": "t@example.com",
		"GIT_COMMITTER_NAME": "T", "GIT_COMMITTER_EMAIL": "t@example.com",
	} {
		t.Setenv(k, v)
	}
	args, err := automerge.GitArgs(exe)
	if err != nil {
		t.Fatal(err)
	}
	cli := git.NewCLI(2)
	cli.SetMergeArgs(args)

	gitIn := func(dir string, a ...string) {
		t.Helper()
		if out, err := exec.Command("git", append([]string{"-C", dir}, a...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", a, err, out)
		}
	}
	write := func(dir, name, s string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	read := func(dir, name string) string {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	// diverge returns clone b after a pushed (aMod, aSum) and b committed
	// (bMod, bSum) on top of the same go.mod and go.sum.
	diverge := func(aMod, aSum, bMod, bSum string) string {
		base := t.TempDir()
		remote, a, b := filepath.Join(base, "r.git"), filepath.Join(base, "a"), filepath.Join(base, "b")
		gitIn(base, "init", "-q", "--bare", "-b", "main", remote)
		gitIn(base, "clone", "-q", remote, a)
		write(a, "go.mod", goMod)
		write(a, "go.sum", goSum)
		gitIn(a, "add", ".")
		gitIn(a, "commit", "-q", "-m", "base")
		gitIn(a, "push", "-q", "origin", "main")
		gitIn(base, "clone", "-q", remote, b)
		write(a, "go.mod", aMod)
		write(a, "go.sum", aSum)
		gitIn(a, "commit", "-q", "-am", "a")
		gitIn(a, "push", "-q", "origin", "main")
		write(b, "go.mod", bMod)
		write(b, "go.sum", bSum)
		gitIn(b, "commit", "-q", "-am", "b")
		return b
	}
	ctx := context.Background()

	// Adjacent lines, different modules: a bumps a, b bumps b.
	b := diverge(
		strings.Replace(goMod, "example.com/a v1.0.0", "example.com/a v1.1.0", 1),
		goSum+"example.com/a v1.1.0 h1:aa1=\n",
		strings.Replace(goMod, "example.com/b v1.0.0", "example.com/b v1.2.0", 1),
		goSum+"example.com/b v1.2.0 h1:bb2=\n",
	)
	if out, err := cli.Pull(ctx, b); err == nil || !git.Diverged(out) {
		t.Fatalf("pull: err=%v\n%s", err, out)
	}
	_, out, err := cli.MergeUpstream(ctx, b)
	if err != nil || !strings.Contains(out, automerge.Marker) {
		t.Fatalf("merge: err=%v\n%s", err, out)
	}
	mod, sum := read(b, "go.mod"), read(b, "go.sum")
	for _, want := range []string{"example.com/a v1.1.0", "example.com/b v1.2.0"} {
		if !strings.Contains(mod, want) {
			t.Errorf("go.mod lacks %q:\n%s", want, mod)
		}
	}
	for _, want := range []string{"h1:aa1=", "h1:bb2=", "h1:aaa=", "h1:bbb="} {
		if !strings.Contains(sum, want) {
			t.Errorf("go.sum lacks %q:\n%s", want, sum)
		}
	}

	// Both bump a to different versions: a dispute, left to a person.
	b = diverge(
		strings.Replace(goMod, "example.com/a v1.0.0", "example.com/a v1.1.0", 1), goSum,
		strings.Replace(goMod, "example.com/a v1.0.0", "example.com/a v1.3.0", 1), goSum,
	)
	if out, err := cli.Pull(ctx, b); err == nil || !git.Diverged(out) {
		t.Fatalf("pull: err=%v\n%s", err, out)
	}
	_, out, err = cli.MergeUpstream(ctx, b)
	if err == nil || !strings.Contains(out, "CONFLICT") {
		t.Fatalf("disputed merge: err=%v\n%s", err, out)
	}
	if st, _ := cli.Status(ctx, b); !st.Conflicted() {
		t.Errorf("dispute not a conflict: %+v", st)
	}
	if mod := read(b, "go.mod"); !strings.Contains(mod, "<<<<<<<") || !strings.Contains(mod, "v1.1.0") || !strings.Contains(mod, "v1.3.0") {
		t.Errorf("go.mod should hold both versions between conflict markers:\n%s", mod)
	}
}
