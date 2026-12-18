// Package automerge resolves the merge conflicts that are not disputes:
// git's line merge reports a conflict when the two sides changed adjacent
// lines, even if each side changed a different thing. For go.mod gitter
// merges per module and per directive instead; go.sum uses git's built-in
// union merge. Anything both sides changed differently stays a conflict:
// gitter invents no rule for it and drops nothing.
package automerge

import (
	"bytes"
	"errors"
	"fmt"
	"sort"
	"strings"

	"golang.org/x/mod/modfile"
	"golang.org/x/mod/module"
)

// ErrConflict means the three versions differ in a way that needs a person.
var ErrConflict = errors.New("go.mod changes need a person")

// MergeGoMod merges the go.mod of a common ancestor with ours and theirs,
// item by item: every require line, the go and the toolchain directive, and
// the rest of the file as one item (module, replace, exclude, retract, tool,
// godebug…). An item changed on one side only takes that change; changed the
// same way on both, that value. Changed differently on both sides, it is a
// conflict and MergeGoMod returns ErrConflict.
func MergeGoMod(base, ours, theirs []byte) ([]byte, error) {
	b, err := modfile.Parse("base/go.mod", base, nil)
	if err != nil {
		return nil, err
	}
	o, err := modfile.Parse("ours/go.mod", ours, nil)
	if err != nil {
		return nil, err
	}
	t, err := modfile.Parse("theirs/go.mod", theirs, nil)
	if err != nil {
		return nil, err
	}

	// Start from the side that changed the other directives, if any.
	fb, fo, ft := rest(base), rest(ours), rest(theirs)
	out, other := o, t
	switch {
	case bytes.Equal(fo, ft), bytes.Equal(ft, fb):
	case bytes.Equal(fo, fb):
		out, other = t, o
	default:
		return nil, fmt.Errorf("%w: both sides changed directives other than require, go and toolchain", ErrConflict)
	}
	// The result keeps the comments of the side it starts from. Comments
	// changed on the other side would be lost, so that is a conflict.
	if cb, cx := comments(b), comments(other); cb != cx && cx != comments(out) {
		return nil, fmt.Errorf("%w: comments changed on both sides", ErrConflict)
	}

	goV, err := pick(goVersion(b), goVersion(o), goVersion(t), "go")
	if err != nil {
		return nil, err
	}
	if goV != "" {
		if err := out.AddGoStmt(goV); err != nil {
			return nil, err
		}
	} else {
		out.DropGoStmt()
	}
	tc, err := pick(toolchain(b), toolchain(o), toolchain(t), "toolchain")
	if err != nil {
		return nil, err
	}
	if tc != "" {
		if err := out.AddToolchainStmt(tc); err != nil {
			return nil, err
		}
	} else {
		out.DropToolchainStmt()
	}

	reqs, err := mergeRequires(requires(b), requires(o), requires(t))
	if err != nil {
		return nil, err
	}
	out.SetRequireSeparateIndirect(reqs)
	out.Cleanup()
	return out.Format()
}

type req struct {
	version  string
	indirect bool
}

func requires(f *modfile.File) map[string]req {
	m := make(map[string]req, len(f.Require))
	for _, r := range f.Require {
		m[r.Mod.Path] = req{version: r.Mod.Version, indirect: r.Indirect}
	}
	return m
}

func mergeRequires(b, o, t map[string]req) ([]*modfile.Require, error) {
	paths := make(map[string]bool)
	for _, m := range []map[string]req{b, o, t} {
		for p := range m {
			paths[p] = true
		}
	}
	sorted := make([]string, 0, len(paths))
	for p := range paths {
		sorted = append(sorted, p)
	}
	sort.Strings(sorted)

	var out []*modfile.Require
	for _, p := range sorted {
		rb, inB := b[p]
		ro, inO := o[p]
		rt, inT := t[p]
		var r req
		var keep bool
		switch {
		case inO == inT && ro == rt:
			r, keep = ro, inO
		case inO == inB && ro == rb:
			r, keep = rt, inT
		case inT == inB && rt == rb:
			r, keep = ro, inO
		default:
			return nil, fmt.Errorf("%w: both sides changed %s", ErrConflict, p)
		}
		if keep {
			out = append(out, &modfile.Require{Mod: module.Version{Path: p, Version: r.version}, Indirect: r.indirect})
		}
	}
	return out, nil
}

// pick merges one optional setting, empty meaning absent.
func pick(b, o, t, what string) (string, error) {
	switch {
	case o == t, t == b:
		return o, nil
	case o == b:
		return t, nil
	default:
		return "", fmt.Errorf("%w: both sides changed the %s directive", ErrConflict, what)
	}
}

func goVersion(f *modfile.File) string {
	if f.Go == nil {
		return ""
	}
	return f.Go.Version
}

func toolchain(f *modfile.File) string {
	if f.Toolchain == nil {
		return ""
	}
	return f.Toolchain.Name
}

// rest is the file without require, go and toolchain: the part that only
// one side may change.
func rest(data []byte) []byte {
	f, err := modfile.Parse("go.mod", data, nil)
	if err != nil {
		return nil
	}
	f.SetRequire(nil)
	f.DropGoStmt()
	f.DropToolchainStmt()
	f.Cleanup()
	out, err := f.Format()
	if err != nil {
		return nil
	}
	return out
}

// comments lists every comment of the file except the "// indirect" markers,
// which follow the require entries.
func comments(f *modfile.File) string {
	var b strings.Builder
	var walk func(e modfile.Expr)
	add := func(c *modfile.Comments) {
		for _, list := range [][]modfile.Comment{c.Before, c.Suffix, c.After} {
			for _, com := range list {
				if t := strings.TrimSpace(com.Token); t != "// indirect" {
					b.WriteString(t + "\n")
				}
			}
		}
	}
	walk = func(e modfile.Expr) {
		add(e.Comment())
		if block, ok := e.(*modfile.LineBlock); ok {
			for _, l := range block.Line {
				walk(l)
			}
		}
	}
	add(f.Syntax.Comment())
	for _, st := range f.Syntax.Stmt {
		walk(st)
	}
	return b.String()
}
