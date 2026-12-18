package ui

import (
	"context"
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
	m := New("/w", list, g)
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
}
