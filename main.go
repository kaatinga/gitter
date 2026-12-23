// Command gitter is a two-panel terminal UI for the git repositories below a
// workspace folder.
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/kaatinga/gitter/internal/automerge"
	"github.com/kaatinga/gitter/internal/command"
	"github.com/kaatinga/gitter/internal/git"
	"github.com/kaatinga/gitter/internal/repos"
	"github.com/kaatinga/gitter/internal/ui"
)

// refreshInterval is how often gitter re-reads every repository by itself.
// A round is one `git status` per repository, eight at a time, without
// taking the index lock: well under a second for the workspace.
const refreshInterval = 30 * time.Second

func main() {
	// git calls gitter back as the merge driver for go.mod during Pull all.
	if len(os.Args) > 1 && os.Args[1] == "merge-driver" {
		os.Exit(automerge.RunDriver(os.Args[2:], os.Stderr))
	}

	depth := flag.Int("depth", 4, "how many folder levels below the root to search for repositories")
	flag.Usage = func() {
		_, _ = fmt.Fprintf(flag.CommandLine.Output(), "usage: gitter [-depth n] [folder]\n\n")
		flag.PrintDefaults()
	}
	flag.Parse()

	root := "."
	if flag.NArg() > 0 {
		root = flag.Arg(0)
	}
	if err := run(root, *depth); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, "gitter:", err)
		os.Exit(1)
	}
}

func run(root string, depth int) error {
	root, err := filepath.Abs(root)
	if err != nil {
		return err
	}
	list, err := repos.Discover(root, depth)
	if err != nil {
		return err
	}
	cli := git.NewCLI(8)
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	mergeArgs, err := automerge.GitArgs(exe)
	if err != nil {
		return err
	}
	cli.SetMergeArgs(mergeArgs)
	m := ui.New(root, list, cli, cli)
	cfgPath, err := command.Path()
	if err != nil {
		return err
	}
	cfg, cfgErr := command.Load(cfgPath, ui.ReservedKeys)
	m = m.WithCommands(cfg.Commands, command.Shell{}, cfgErr).WithRefresh(refreshInterval)
	_, err = tea.NewProgram(m).Run()
	return err
}
