// Package repos finds the git repositories below a workspace folder.
package repos

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Repo is one git repository found below the workspace root.
type Repo struct {
	Name string // path relative to the root, slash-separated ("services/bcm")
	Path string // absolute path
}

// skipDirs are never descended into: they hold no repositories of their own
// and can be large.
var skipDirs = map[string]bool{
	"node_modules": true,
	"vendor":       true,
}

// Discover returns every git repository below root, up to maxDepth folder
// levels deep, sorted by name. A repository's own subfolders are not searched
// for further repositories, so submodules and nested clones are left out.
// When root itself is a repository it is the only result.
func Discover(root string, maxDepth int) ([]Repo, error) {
	root, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	if isRepo(root) {
		return []Repo{{Name: filepath.Base(root), Path: root}}, nil
	}

	var found []Repo
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			if path != root && errors.Is(err, fs.ErrPermission) {
				return fs.SkipDir
			}
			return err
		}
		if !d.IsDir() || path == root {
			return nil
		}
		name := d.Name()
		if strings.HasPrefix(name, ".") || skipDirs[name] {
			return fs.SkipDir
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		if isRepo(path) {
			found = append(found, Repo{Name: filepath.ToSlash(rel), Path: path})
			return fs.SkipDir
		}
		if strings.Count(rel, string(filepath.Separator))+1 >= maxDepth {
			return fs.SkipDir
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(found, func(i, j int) bool { return found[i].Name < found[j].Name })
	return found, nil
}

// isRepo reports whether dir is the top of a working tree: it holds a .git
// folder, or a .git file as worktrees and submodules do.
func isRepo(dir string) bool {
	_, err := os.Lstat(filepath.Join(dir, ".git"))
	return err == nil
}
