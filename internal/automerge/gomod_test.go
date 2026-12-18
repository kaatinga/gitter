package automerge

import (
	"errors"
	"strings"
	"testing"
)

const base = `module example.com/app

go 1.25.0

require (
	example.com/a v1.0.0
	example.com/b v1.0.0
	example.com/c v1.0.0
	example.com/d v1.0.0
)

require example.com/ind v1.0.0 // indirect
`

// Each side changed different things, several on adjacent lines, which git's
// line merge reports as a conflict.
func TestMergeGoModSeparateChanges(t *testing.T) {
	ours := `module example.com/app

go 1.26.0

require (
	example.com/a v1.2.0
	example.com/b v1.0.0
	example.com/c v1.0.0
	example.com/d v1.0.0
	example.com/new-ours v0.1.0
)

require example.com/ind v1.1.0 // indirect
`
	theirs := `module example.com/app

go 1.25.0

require (
	example.com/a v1.0.0
	example.com/b v1.5.0
	example.com/d v1.0.0
	example.com/new-theirs v0.2.0
)

require example.com/ind v1.0.0 // indirect
`
	got, err := MergeGoMod([]byte(base), []byte(ours), []byte(theirs))
	if err != nil {
		t.Fatal(err)
	}
	s := string(got)
	for _, want := range []string{
		"go 1.26.0",
		"example.com/a v1.2.0",
		"example.com/b v1.5.0",
		"example.com/d v1.0.0",
		"example.com/new-ours v0.1.0",
		"example.com/new-theirs v0.2.0",
		"example.com/ind v1.1.0 // indirect",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("missing %q in\n%s", want, s)
		}
	}
	if strings.Contains(s, "example.com/c ") {
		t.Errorf("c was removed by theirs and untouched by ours, but kept:\n%s", s)
	}
}

// Anything both sides changed differently is a conflict: no rule picks one.
func TestMergeGoModDisputes(t *testing.T) {
	bump := func(s, v string) string { return strings.Replace(base, "example.com/a v1.0.0", "example.com/a "+v, 1) }
	cases := map[string][2]string{
		"same module, two versions": {bump(base, "v1.2.0"), bump(base, "v1.3.0")},
		"removed vs bumped":         {strings.Replace(base, "\texample.com/a v1.0.0\n", "", 1), bump(base, "v1.1.0")},
		"two go versions":           {strings.Replace(base, "go 1.25.0", "go 1.26.0", 1), strings.Replace(base, "go 1.25.0", "go 1.25.5", 1)},
		"two replaces":              {base + "\nreplace example.com/a => ../a\n", base + "\nreplace example.com/a => ../other\n"},
		// theirs only commented a line, ours bumped another: the comment
		// would be lost by a per-module merge.
		"comment on the other side": {bump(base, "v1.2.0"), strings.Replace(base, "example.com/d v1.0.0", "example.com/d v1.0.0 // pinned: see issue 7", 1)},
	}
	for name, c := range cases {
		if _, err := MergeGoMod([]byte(base), []byte(c[0]), []byte(c[1])); !errors.Is(err, ErrConflict) {
			t.Errorf("%s: err = %v, want ErrConflict", name, err)
		}
	}

	// The same change on both sides is no dispute.
	same := bump(base, "v1.2.0")
	if got, err := MergeGoMod([]byte(base), []byte(same), []byte(same)); err != nil || !strings.Contains(string(got), "example.com/a v1.2.0") {
		t.Errorf("same change: err=%v\n%s", err, got)
	}
	// A replace on one side only is kept.
	repl := base + "\nreplace example.com/a => ../other\n"
	if got, err := MergeGoMod([]byte(base), []byte(base), []byte(repl)); err != nil || !strings.Contains(string(got), "replace example.com/a => ../other") {
		t.Errorf("one-sided replace: err=%v\n%s", err, got)
	}
}
