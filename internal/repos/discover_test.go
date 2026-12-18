package repos

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDiscover(t *testing.T) {
	root := t.TempDir()
	mk := func(parts ...string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Join(append([]string{root}, parts...)...), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	mk("services", "bcm", ".git")
	mk("services", "bcm", "sub", ".git") // nested: skipped
	mk("packages", "webx", ".git")
	mk("kube", ".git")
	mk("node_modules", "x", ".git")     // skipped dir
	mk(".cursor", "y", ".git")          // hidden dir
	mk("a", "b", "c", "d", "e", ".git") // too deep
	mk("plain", "folder")

	got, err := Discover(root, 4)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"kube", "packages/webx", "services/bcm"}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i, r := range got {
		if r.Name != want[i] {
			t.Errorf("repo %d: got %q, want %q", i, r.Name, want[i])
		}
	}
}

func TestDiscoverRootIsRepo(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	got, err := Discover(root, 4)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Path != root {
		t.Fatalf("got %v, want just the root", got)
	}
}
