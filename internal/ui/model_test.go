package ui

import (
	"context"
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/kaatinga/gitter/internal/command"
	"github.com/kaatinga/gitter/internal/git"
	"github.com/kaatinga/gitter/internal/repos"
)

type fakeGit struct {
	status  map[string]git.Status
	commits []git.Commit
	pulls   map[string]fakePull
}

// fakePull is what Pull returns for a repository and the status it leaves.
type fakePull struct {
	out   string
	err   error
	after *git.Status

	// MergeUpstream's answer, for a pull that diverged.
	upstream   string
	mergeOut   string
	mergeErr   error
	afterMerge *git.Status
}

var errDiverged = errors.New("git pull: exit status 128")

const divergedOut = "hint: You have divergent branches and need to specify how to reconcile them.\nfatal: Need to specify how to reconcile divergent branches."

func (f fakeGit) MergeUpstream(_ context.Context, dir string) (string, string, error) {
	p := f.pulls[dir]
	if p.afterMerge != nil {
		f.status[dir] = *p.afterMerge
	}
	return p.upstream, p.mergeOut, p.mergeErr
}

func (f fakeGit) Pull(_ context.Context, dir string) (string, error) {
	p := f.pulls[dir]
	if p.after != nil {
		f.status[dir] = *p.after
	}
	return p.out, p.err
}

func (f fakeGit) Status(_ context.Context, dir string) (git.Status, error) {
	return f.status[dir], nil
}

func (f fakeGit) Log(context.Context, string, int) ([]git.Commit, error) {
	return f.commits, nil
}

// fakeRunner records the command lines it runs. The commit tool's two
// commands answer as the tool does; anything else prints a tag.
type fakeRunner struct{ calls *[]string }

func (f fakeRunner) Run(_ context.Context, dir, line string) (string, error) {
	*f.calls = append(*f.calls, dir+": "+line)
	switch line {
	case "commit":
		return "💪 Added commit:\nDocument the gateway\n", nil
	case "commit push":
		return "", errors.New("exit status 1")
	}
	return "Tagging in " + dir + "\nadded new tag 'v1.4.0'", nil
}

// commitCommands are Commit and Push as the README configures them.
var commitCommands = []command.Command{
	{Name: "Commit", Run: "commit", Key: command.KeyList{"shift+f6"}, NeedsChanges: true},
	{Name: "Push", Run: "commit push", Key: command.KeyList{"shift+f7", "f7"}, NeedsChanges: true},
}

// drive runs cmd and feeds every message it produces back into m.
func drive(t *testing.T, m Model, cmd tea.Cmd) Model {
	t.Helper()
	if cmd == nil {
		return m
	}
	msg := cmd()
	if batch, ok := msg.(tea.BatchMsg); ok {
		for _, c := range batch {
			m = drive(t, m, c)
		}
		return m
	}
	next, cmd := m.Update(msg)
	return drive(t, next.(Model), cmd)
}

func TestView(t *testing.T) {
	list := []repos.Repo{{Name: "clean", Path: "/w/clean"}, {Name: "dirty", Path: "/w/dirty"}}
	commits := make([]git.Commit, 100)
	for i := range commits {
		commits[i] = git.Commit{Hash: "abc1234", Date: "2026-12-18", Author: "Someone", Subject: "change"}
	}
	g := fakeGit{
		status: map[string]git.Status{
			"/w/clean": {Branch: "main"},
			"/w/dirty": {Branch: "main", Changes: []git.Change{{X: ' ', Y: 'M', Path: "a.go"}}},
		},
		commits: commits,
	}
	var calls []string
	m := New("/w", list, g, g).WithCommands(commitCommands, fakeRunner{calls: &calls}, nil)
	m.filter = filterAll // these tests walk the whole list
	next, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	m = drive(t, next.(Model), m.Init())

	check := func(name string, wantChanges bool) {
		t.Helper()
		v := m.View().Content
		lines := strings.Split(v, "\n")
		if len(lines) != 30 {
			t.Fatalf("%s: %d lines, want 30", name, len(lines))
		}
		for i, l := range lines {
			if w := ansi.StringWidth(l); w != 100 {
				t.Errorf("%s: line %d is %d wide: %q", name, i, w, ansi.Strip(l))
			}
		}
		if got := strings.Contains(ansi.Strip(v), "Changes ("); got != wantChanges {
			t.Errorf("%s: changes pane shown = %v, want %v", name, got, wantChanges)
		}
	}
	check("clean", false)

	next, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	m = drive(t, next.(Model), cmd)
	check("dirty", true)

	// Scroll the commits pane to the end and back up one: the viewport must
	// stay put and the cursor move within it.
	m.focus = focusCommits
	next, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEnd})
	m = next.(Model)
	offset := m.logSc.offset
	next, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyUp})
	m = next.(Model)
	if m.logSc.cursor != 98 || m.logSc.offset != offset {
		t.Errorf("after end+up: cursor %d offset %d, want 98 and %d", m.logSc.cursor, m.logSc.offset, offset)
	}

	if strings.Contains(ansi.Strip(m.View().Content), "Commit   p Push") {
		t.Error("the changes pane still has a toolbar")
	}
}

func TestKeybar(t *testing.T) {
	list := []repos.Repo{{Name: "clean", Path: "/w/clean"}, {Name: "dirty", Path: "/w/dirty"}}
	g := fakeGit{status: map[string]git.Status{
		"/w/dirty": {Changes: []git.Change{{X: ' ', Y: 'M', Path: "a.go"}}},
	}}
	var calls []string
	m := New("/w", list, g, g).WithCommands(commitCommands, fakeRunner{calls: &calls}, nil)
	m.filter = filterAll // these tests walk the whole list
	next, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 20})
	m = drive(t, next.(Model), m.Init())

	_, spans := m.keybar()
	clickFkey := func(m Model, i int) (Model, tea.Cmd) {
		next, cmd := m.Update(tea.MouseClickMsg{X: (spans[i].from + spans[i].to) / 2, Y: 19, Button: tea.MouseLeft})
		return next.(Model), cmd
	}

	// Clean repository: Commit and Push are inactive.
	if m.canCommand(0) || m.canCommand(1) {
		t.Fatal("Commit or Push enabled on a clean repository")
	}
	if _, cmd := clickFkey(m, 0); cmd != nil {
		t.Error("⇧F6 Commit acted on a clean repository")
	}
	if bottom := ansi.Strip(strings.Split(m.View().Content, "\n")[19]); !strings.HasPrefix(bottom, "⇧F6 Commit  ⇧F7 Push    ⇧F8 Pull all F5 Reload  F10 Quit") {
		t.Errorf("bottom line = %q", bottom)
	}

	next, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	m = drive(t, next.(Model), cmd)

	press := func(m Model, k tea.Key) Model {
		next, cmd := m.Update(tea.KeyPressMsg(k))
		return drive(t, next.(Model), cmd)
	}
	// Letters and the old F2/F3 do nothing any more.
	for _, k := range []tea.Key{{Code: 'c', Text: "c"}, {Code: 'p', Text: "p"}, {Code: tea.KeyF2}, {Code: tea.KeyF3}} {
		m = press(m, k)
	}
	if len(calls) != 0 {
		t.Fatalf("calls = %v", calls)
	}

	// Shift+F6 commits; while it runs, a second one is refused and the bar
	// says so.
	next, cmd = m.Update(tea.KeyPressMsg{Code: tea.KeyF6, Mod: tea.ModShift})
	m = next.(Model)
	if _, again := m.Update(tea.KeyPressMsg{Code: tea.KeyF6, Mod: tea.ModShift}); again != nil {
		t.Error("second commit started while the first runs")
	}
	if !strings.Contains(ansi.Strip(m.View().Content), "dirty: Commit…") {
		t.Error("run in progress not shown")
	}
	m = drive(t, m, cmd)
	if m.noticeFailed || m.notice != "dirty: Commit done · Document the gateway" {
		t.Errorf("notice = %q failed=%v", m.notice, m.noticeFailed)
	}

	// A click on ⇧F7 Push, Terminal.app's F14/F15, and plain F7 as button 4
	// delivers it.
	m, cmd = clickFkey(m, 1)
	m = drive(t, m, cmd)
	m = press(m, tea.Key{Code: tea.KeyF14})
	m = press(m, tea.Key{Code: tea.KeyF15})
	m = press(m, tea.Key{Code: tea.KeyF7})
	want := "/w/dirty: commit,/w/dirty: commit push,/w/dirty: commit,/w/dirty: commit push,/w/dirty: commit push"
	if got := strings.Join(calls, ","); got != want {
		t.Errorf("calls = %v\nwant    %v", got, want)
	}
	if !m.noticeFailed || !strings.Contains(ansi.Strip(m.View().Content), "dirty: Push: exit status 1") {
		t.Errorf("push failure not shown: %q", m.notice)
	}

	// F10 Quit quits.
	if _, cmd := clickFkey(m, 4); cmd == nil {
		t.Error("F10 Quit gave no command")
	} else if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Error("F10 Quit did not quit")
	}
}

func TestRepoRowsColourInsteadOfMarker(t *testing.T) {
	list := []repos.Repo{{Name: "clean", Path: "/w/clean"}, {Name: "dirty", Path: "/w/dirty"}}
	g := fakeGit{status: map[string]git.Status{
		"/w/dirty": {Changes: []git.Change{{X: ' ', Y: 'M', Path: "a.go"}}},
	}}
	var calls []string
	m := New("/w", list, g, g).WithCommands(commitCommands, fakeRunner{calls: &calls}, nil)
	m.filter = filterAll // these tests walk the whole list
	next, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 20})
	m = drive(t, next.(Model), m.Init())

	rows := m.repoRows()
	for i, want := range []string{" clean", " dirty"} {
		if rows[i].plain != want || ansi.Strip(rows[i].styled) != want {
			t.Errorf("row %d = %q / %q, want %q", i, rows[i].plain, ansi.Strip(rows[i].styled), want)
		}
	}
	if rows[1].styled != " "+styles.dirty.Render("dirty") {
		t.Errorf("dirty row not coloured: %q", rows[1].styled)
	}
}

func TestPullAll(t *testing.T) {
	list := []repos.Repo{
		{Name: "a", Path: "/w/a"}, {Name: "b", Path: "/w/b"},
		{Name: "c", Path: "/w/c"}, {Name: "local", Path: "/w/local"},
		{Name: "m1", Path: "/w/m1"}, {Name: "m2", Path: "/w/m2"}, {Name: "m3", Path: "/w/m3"},
	}
	tracked := git.Status{Branch: "main...origin/main"}
	g := fakeGit{
		status: map[string]git.Status{
			"/w/a": tracked, "/w/b": tracked, "/w/c": tracked,
			"/w/local": {Branch: "main"},
			"/w/m1":    tracked, "/w/m2": tracked, "/w/m3": tracked,
		},
		pulls: map[string]fakePull{
			"/w/a": {out: "Updating 1..2\nFast-forward\n f.go | 2 +-"},
			"/w/b": {
				out:   "Auto-merging f.go\nCONFLICT (content): Merge conflict in f.go\nAutomatic merge failed; fix conflicts and then commit the result.",
				err:   errors.New("git pull: exit status 1"),
				after: &git.Status{Branch: "main...origin/main [ahead 1, behind 1]", Changes: []git.Change{{X: 'U', Y: 'U', Path: "f.go"}}},
			},
			"/w/c": {out: "fatal: unable to access 'https://example.com/c.git/': Could not resolve host", err: errors.New("git pull: exit status 128")},
			// Diverged: m1 and m3 merge cleanly, m2 conflicts.
			"/w/m1": {out: divergedOut, err: errDiverged, upstream: "origin/main", mergeOut: "gitter: merged go.mod: the two sides changed different modules\nMerge made by the 'ort' strategy."},
			"/w/m3": {out: divergedOut, err: errDiverged, upstream: "origin/dev", mergeOut: "Merge made by the 'ort' strategy."},
			"/w/m2": {
				out: divergedOut, err: errDiverged, upstream: "origin/main",
				mergeOut:   "CONFLICT (content): Merge conflict in f.go\nAutomatic merge failed; fix conflicts and then commit the result.",
				mergeErr:   errors.New("git merge: exit status 1"),
				afterMerge: &git.Status{Branch: "main...origin/main [ahead 1, behind 1]", Changes: []git.Change{{X: 'U', Y: 'U', Path: "f.go"}}},
			},
		},
	}
	var calls []string
	m := New("/w", list, g, g).WithCommands(commitCommands, fakeRunner{calls: &calls}, nil)
	m.filter = filterAll // these tests walk the whole list
	next, _ := m.Update(tea.WindowSizeMsg{Width: 120, Height: 24})
	m = drive(t, next.(Model), m.Init())

	// Plain F8, as button 5 delivers it.
	next, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyF8})
	m = next.(Model)
	if m.pull == nil || m.pull.total != 6 || m.pull.skipped != 1 {
		t.Fatalf("pull run = %+v", m.pull)
	}
	if m.canPull() || m.canCommand(0) {
		t.Error("Pull all or Commit allowed while Pull all runs")
	}
	if !strings.Contains(ansi.Strip(m.View().Content), "pulling… 0/6") {
		t.Error("progress not shown")
	}
	m = drive(t, m, cmd)

	if m.pull != nil {
		t.Fatal("Pull all did not finish")
	}
	want := "pull all: 1 updated · 0 up to date · 2 conflicts · 1 failed · 1 skipped" +
		" · git merge --no-edit origin/dev: m3 · git merge --no-edit origin/main: m1 · go.mod merged by module: m1"
	if m.notice != want || !m.noticeFailed {
		t.Errorf("notice = %q (failed=%v), want %q", m.notice, m.noticeFailed, want)
	}

	rows := m.repoRows()
	if rows[1].styled != " "+styles.conflict.Render("b") {
		t.Errorf("conflicted repo not red: %q", rows[1].styled)
	}
	if rows[2].styled != " "+styles.bad.Render("c") {
		t.Errorf("failed repo not red: %q", rows[2].styled)
	}
	if rows[0].styled != " a" || rows[3].styled != " local" || rows[4].styled != " m1" {
		t.Errorf("rows = %q, %q, %q", rows[0].styled, rows[3].styled, rows[4].styled)
	}
	if rows[5].styled != " "+styles.conflict.Render("m2") {
		t.Errorf("merge conflict not red: %q", rows[5].styled)
	}
	if st := m.state["/w/m1"]; st.pullErr != nil {
		t.Errorf("merged repository kept a pull error: %v", st.pullErr)
	}

	// Selecting c shows git's message in the Pull failed panel.
	for range 2 {
		next, cmd = m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
		m = drive(t, next.(Model), cmd)
	}
	v := ansi.Strip(m.View().Content)
	if !strings.Contains(v, "Pull failed") || !strings.Contains(v, "Could not resolve host") {
		t.Errorf("Pull failed panel missing:\n%s", v)
	}
	for i, l := range strings.Split(m.View().Content, "\n") {
		if w := ansi.StringWidth(l); w != 120 {
			t.Errorf("line %d is %d wide", i, w)
		}
	}
}

func TestFilters(t *testing.T) {
	list := []repos.Repo{
		{Name: "a", Path: "/w/a"}, {Name: "b", Path: "/w/b"},
		{Name: "c", Path: "/w/c"}, {Name: "d", Path: "/w/d"},
	}
	g := fakeGit{status: map[string]git.Status{
		"/w/b": {Changes: []git.Change{{X: ' ', Y: 'M', Path: "x.go"}}},
		"/w/c": {Changes: []git.Change{{X: 'U', Y: 'U', Path: "y.go"}}},
		"/w/d": {Changes: []git.Change{{X: '?', Y: '?', Path: "z"}}},
	}}
	var calls []string
	m := New("/w", list, g, g).WithCommands(commitCommands, fakeRunner{calls: &calls}, nil)
	next, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 20})
	m = drive(t, next.(Model), m.Init())

	names := func() string {
		var out []string
		for _, r := range m.repoRows() {
			out = append(out, strings.TrimSpace(r.plain))
		}
		return strings.Join(out, ",")
	}
	lines := func() []string { return strings.Split(ansi.Strip(m.View().Content), "\n") }

	// updated is the default and lists repositories with changes.
	if m.filter != filterChanged || names() != "b,c,d" {
		t.Fatalf("default: filter %v, list %q", m.filter, names())
	}
	if !strings.Contains(lines()[1], " all   updated   issues ") {
		t.Errorf("toolbar line = %q", lines()[1])
	}

	// Select d, then switch to issues by clicking: only c is listed.
	for range 2 {
		next, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
		m = drive(t, next.(Model), cmd)
	}
	if r, _ := m.selected(); r.Name != "d" {
		t.Fatalf("selected %q", r.Name)
	}
	_, spans := m.filterBar()
	next, cmd := m.Update(tea.MouseClickMsg{X: 1 + (spans[2].from+spans[2].to)/2, Y: 1, Button: tea.MouseLeft})
	m = drive(t, next.(Model), cmd)
	if m.filter != filterIssues || names() != "c" {
		t.Fatalf("issues: filter %v, list %q", m.filter, names())
	}
	if r, _ := m.selected(); r.Name != "c" {
		t.Errorf("issues: selected %q", r.Name)
	}

	// 1 lists all, and the cursor goes back to d, the repository chosen last.
	next, cmd = m.Update(tea.KeyPressMsg{Code: '1', Text: "1"})
	m = drive(t, next.(Model), cmd)
	if names() != "a,b,c,d" {
		t.Fatalf("all: %q", names())
	}
	if r, _ := m.selected(); r.Name != "d" {
		t.Errorf("all: selected %q, want d", r.Name)
	}

	// A repository that turns clean leaves updated; the cursor moves on.
	next, cmd = m.Update(tea.KeyPressMsg{Code: '2', Text: "2"})
	m = drive(t, next.(Model), cmd)
	g.status["/w/d"] = git.Status{}
	next, cmd = m.Update(statusMsg{path: "/w/d"})
	m = drive(t, next.(Model), cmd)
	if names() != "b,c" {
		t.Fatalf("after d turned clean: %q", names())
	}
	if _, ok := m.selected(); !ok {
		t.Error("nothing selected after the list shrank")
	}

	// An empty list says why and draws without a selection.
	next, cmd = m.Update(tea.KeyPressMsg{Code: '3', Text: "3"})
	m = drive(t, next.(Model), cmd)
	g.status["/w/c"] = git.Status{}
	next, cmd = m.Update(statusMsg{path: "/w/c"})
	m = drive(t, next.(Model), cmd)
	v := ansi.Strip(m.View().Content)
	if !strings.Contains(v, "no merge conflicts") || !strings.Contains(v, "no repository selected") {
		t.Errorf("empty issues view:\n%s", v)
	}
	for i, l := range strings.Split(m.View().Content, "\n") {
		if w := ansi.StringWidth(l); w != 100 {
			t.Errorf("line %d is %d wide", i, w)
		}
	}
	if len(strings.Split(m.View().Content, "\n")) != 20 {
		t.Error("frame is not 20 lines")
	}
}

func TestUnpushedOrange(t *testing.T) {
	list := []repos.Repo{{Name: "ahead", Path: "/w/ahead"}, {Name: "both", Path: "/w/both"}, {Name: "clean", Path: "/w/clean"}}
	g := fakeGit{status: map[string]git.Status{
		"/w/ahead": {Branch: "main...origin/main [ahead 2]"},
		"/w/both":  {Branch: "main...origin/main [ahead 1]", Changes: []git.Change{{X: ' ', Y: 'M', Path: "a.go"}}},
		"/w/clean": {Branch: "main...origin/main"},
	}}
	m := New("/w", list, g, g)
	m = drive(t, m, m.Init())
	// The default filter, updated, lists both repositories with work to do.
	rows := m.repoRows()
	if len(rows) != 2 {
		t.Fatalf("updated lists %d repositories", len(rows))
	}
	if rows[0].styled != " "+styles.unpushed.Render("ahead") {
		t.Errorf("unpushed not orange: %q", rows[0].styled)
	}
	if rows[1].styled != " "+styles.dirty.Render("both") {
		t.Errorf("uncommitted changes should win over unpushed commits: %q", rows[1].styled)
	}
}
