package automerge

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Marker starts the line gitter prints when it merged a file git's line
// merge could not; the UI looks for it in git's output.
const Marker = "gitter: merged "

// driverName is the merge driver gitter registers for go.mod.
const driverName = "gitter-gomod"

// GitArgs returns the `-c` settings that make git use gitter's merges: the
// go.mod driver (running exe, the gitter binary) and git's union merge for
// go.sum. They live in an attributes file under the user cache folder, so
// nothing is written into the repositories or the git config. A global
// core.attributesFile the user has is copied in, since the setting replaces
// it.
func GitArgs(exe string) ([]string, error) {
	dir, err := os.UserCacheDir()
	if err != nil {
		return nil, err
	}
	dir = filepath.Join(dir, "gitter")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	var attrs bytes.Buffer
	if own := globalAttributes(); own != "" {
		if b, err := os.ReadFile(own); err == nil {
			attrs.Write(b)
			attrs.WriteString("\n")
		}
	}
	attrs.WriteString("# written by gitter for its merges\n")
	attrs.WriteString("go.mod merge=" + driverName + "\n")
	attrs.WriteString("go.sum merge=union\n")
	attrs.WriteString("go.work.sum merge=union\n")
	path := filepath.Join(dir, "attributes")
	if err := os.WriteFile(path, attrs.Bytes(), 0o644); err != nil {
		return nil, err
	}
	return []string{
		"-c", "core.attributesFile=" + path,
		"-c", "merge." + driverName + ".name=gitter: go.mod merged module by module",
		"-c", "merge." + driverName + ".driver=" + shellQuote(exe) + " merge-driver gomod %O %A %B",
	}, nil
}

func globalAttributes() string {
	out, err := exec.Command("git", "config", "--global", "--get", "core.attributesFile").Output()
	if err != nil {
		return ""
	}
	p := strings.TrimSpace(string(out))
	if rest, ok := strings.CutPrefix(p, "~/"); ok {
		if home, err := os.UserHomeDir(); err == nil {
			p = filepath.Join(home, rest)
		}
	}
	return p
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// RunDriver is the merge driver git calls for go.mod with the files of the
// common ancestor, ours (where the result goes) and theirs. It returns the
// exit code: 0 merged, 1 conflict (ours then holds the usual conflict
// markers, as git's own merge would leave them).
func RunDriver(args []string, stderr io.Writer) int {
	if len(args) != 4 || args[0] != "gomod" {
		_, _ = fmt.Fprintln(stderr, "usage: gitter merge-driver gomod BASE OURS THEIRS")
		return 2
	}
	basePath, oursPath, theirsPath := args[1], args[2], args[3]

	// A plain line merge first: most merges of go.mod are clean.
	if out, err := exec.Command("git", "merge-file", "-p", oursPath, basePath, theirsPath).Output(); err == nil {
		if err := os.WriteFile(oursPath, out, 0o644); err != nil {
			_, _ = fmt.Fprintln(stderr, err)
			return 2
		}
		return 0
	}

	base, err1 := os.ReadFile(basePath)
	ours, err2 := os.ReadFile(oursPath)
	theirs, err3 := os.ReadFile(theirsPath)
	if err := errors.Join(err1, err2, err3); err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 2
	}
	merged, err := MergeGoMod(base, ours, theirs)
	if err == nil {
		if err := os.WriteFile(oursPath, merged, 0o644); err != nil {
			_, _ = fmt.Fprintln(stderr, err)
			return 2
		}
		_, _ = fmt.Fprintln(stderr, Marker+"go.mod: the two sides changed different modules")
		return 0
	}

	// A real dispute: leave git's conflict markers for a person.
	_, _ = fmt.Fprintln(stderr, "gitter: go.mod left as a conflict:", err)
	cmd := exec.Command("git", "merge-file", "-L", "ours", "-L", "base", "-L", "theirs", oursPath, basePath, theirsPath)
	_ = cmd.Run() // exits with the number of conflicts
	return 1
}
