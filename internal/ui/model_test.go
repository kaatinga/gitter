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
	m := New("/w", list, g, fakeCommitter{calls: &calls})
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
	m := New("/w", list, g, fakeCommitter{calls: &calls})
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
	if bottom := ansi.Strip(strings.Split(m.View().Content, "\n")[19]); !strings.HasPrefix(bottom, "⇧F6 Commit  ⇧F7 Push    F5 Reload  F10 Quit") {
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
	if _, cmd := clickFkey(m, 3); cmd == nil {
		t.Error("F10 Quit gave no command")
	} else if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Error("F10 Quit did not quit")
	}
}
