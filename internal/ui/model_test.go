package ui

import (
	"context"
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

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

type fakeCommitter struct {
	calls *[]string
}

func (f fakeCommitter) Commit(_ context.Context, dir string) (string, error) {
	*f.calls = append(*f.calls, "commit "+dir)
	return "💪 Added commit:\nDocument the gateway\n", nil
}

func (f fakeCommitter) CommitPush(_ context.Context, dir string) (string, error) {
	*f.calls = append(*f.calls, "push "+dir)
	return "", errors.New("commit push: exit status 1")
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
	m := New("/w", list, g, g, fakeCommitter{calls: &calls})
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
	m := New("/w", list, g, g, fakeCommitter{calls: &calls})
	next, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 20})
	m = drive(t, next.(Model), m.Init())

	_, spans := m.keybar()
	clickFkey := func(m Model, i int) (Model, tea.Cmd) {
		next, cmd := m.Update(tea.MouseClickMsg{X: (spans[i].from + spans[i].to) / 2, Y: 19, Button: tea.MouseLeft})
		return next.(Model), cmd
	}

	// Clean repository: Commit and Push are inactive.
	if m.canRun() {
		t.Fatal("canRun on a clean repository")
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
	if !strings.Contains(ansi.Strip(m.View().Content), "dirty: committing…") {
		t.Error("run in progress not shown")
	}
	m = drive(t, m, cmd)
	if m.noticeFailed || m.notice != "dirty: committed · Document the gateway" {
		t.Errorf("notice = %q failed=%v", m.notice, m.noticeFailed)
	}

	// A click on ⇧F7 Push, and Terminal.app's F14/F15.
	m, cmd = clickFkey(m, 1)
	m = drive(t, m, cmd)
	m = press(m, tea.Key{Code: tea.KeyF14})
	m = press(m, tea.Key{Code: tea.KeyF15})
	want := "commit /w/dirty,push /w/dirty,commit /w/dirty,push /w/dirty"
	if got := strings.Join(calls, ","); got != want {
		t.Errorf("calls = %v\nwant    %v", got, want)
	}
	if !m.noticeFailed || !strings.Contains(ansi.Strip(m.View().Content), "dirty: commit push: exit status 1") {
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
	m := New("/w", list, g, g, fakeCommitter{calls: &calls})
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
	}
	tracked := git.Status{Branch: "main...origin/main"}
	g := fakeGit{
		status: map[string]git.Status{
			"/w/a": tracked, "/w/b": tracked, "/w/c": tracked,
			"/w/local": {Branch: "main"},
		},
		pulls: map[string]fakePull{
			"/w/a": {out: "Updating 1..2\nFast-forward\n f.go | 2 +-"},
			"/w/b": {
				out:   "Auto-merging f.go\nCONFLICT (content): Merge conflict in f.go\nAutomatic merge failed; fix conflicts and then commit the result.",
				err:   errors.New("git pull: exit status 1"),
				after: &git.Status{Branch: "main...origin/main [ahead 1, behind 1]", Changes: []git.Change{{X: 'U', Y: 'U', Path: "f.go"}}},
			},
			"/w/c": {out: "fatal: unable to access 'https://example.com/c.git/': Could not resolve host", err: errors.New("git pull: exit status 128")},
		},
	}
	var calls []string
	m := New("/w", list, g, g, fakeCommitter{calls: &calls})
	next, _ := m.Update(tea.WindowSizeMsg{Width: 120, Height: 24})
	m = drive(t, next.(Model), m.Init())

	next, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyF8, Mod: tea.ModShift})
	m = next.(Model)
	if m.pull == nil || m.pull.total != 3 || m.pull.skipped != 1 {
		t.Fatalf("pull run = %+v", m.pull)
	}
	if m.canPull() || m.canRun() {
		t.Error("Pull all or Commit allowed while Pull all runs")
	}
	if !strings.Contains(ansi.Strip(m.View().Content), "pulling… 0/3") {
		t.Error("progress not shown")
	}
	m = drive(t, m, cmd)

	if m.pull != nil {
		t.Fatal("Pull all did not finish")
	}
	want := "pull all: 1 updated · 0 up to date · 1 conflict · 1 failed · 1 skipped"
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
	if rows[0].styled != " a" || rows[3].styled != " local" {
		t.Errorf("rows = %q, %q", rows[0].styled, rows[3].styled)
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
