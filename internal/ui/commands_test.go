package ui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/kaatinga/gitter/internal/command"
	"github.com/kaatinga/gitter/internal/git"
	"github.com/kaatinga/gitter/internal/repos"
)

func TestUserCommands(t *testing.T) {
	list := []repos.Repo{{Name: "clean", Path: "/w/clean"}}
	g := fakeGit{status: map[string]git.Status{}}
	var runs []string
	cmds := append(commitCommands,
		command.Command{Name: "Tag", Run: "cosy tag", Key: command.KeyList{"shift+f9"}, Confirm: true},
		command.Command{Name: "Lint", Run: "make lint", Key: command.KeyList{"f11"}},
	)
	m := New("/w", list, g, g).WithCommands(cmds, fakeRunner{calls: &runs}, nil)
	m.filter = filterAll
	next, _ := m.Update(tea.WindowSizeMsg{Width: 120, Height: 20})
	m = drive(t, next.(Model), m.Init())
	press := func(m Model, k tea.KeyPressMsg) Model {
		next, cmd := m.Update(k)
		return drive(t, next.(Model), cmd)
	}
	line := func(m Model, n int) string { return ansi.Strip(strings.Split(m.View().Content, "\n")[n]) }

	if bar := line(m, 19); !strings.HasPrefix(bar, "⇧F6 Commit  ⇧F7 Push    ⇧F9 Tag     F11 Lint    ⇧F8 Pull all F5 Reload") {
		t.Errorf("key bar = %q", bar)
	}

	// Confirm: the first press asks, any other key cancels.
	shiftF9 := tea.KeyPressMsg{Code: tea.KeyF9, Mod: tea.ModShift}
	m = press(m, shiftF9)
	if len(runs) != 0 || !strings.Contains(line(m, 18), "clean: press ⇧F9 again to run `cosy tag`") {
		t.Fatalf("first press: runs=%v note=%q", runs, line(m, 18))
	}
	m = press(m, tea.KeyPressMsg{Code: tea.KeyDown})
	m = press(m, shiftF9)
	if len(runs) != 0 {
		t.Fatalf("ran after a cancelled confirmation: %v", runs)
	}
	// Terminal.app's F17 for Shift+F9 is the second press.
	m = press(m, tea.KeyPressMsg{Code: tea.KeyF17})
	if len(runs) != 1 || runs[0] != "/w/clean: cosy tag" {
		t.Fatalf("runs = %v", runs)
	}
	if note := line(m, 18); !strings.Contains(note, "clean: Tag done · added new tag 'v1.4.0'") {
		t.Errorf("notice = %q", note)
	}

	// Without confirm one press runs it, on a clean repository too.
	m = press(m, tea.KeyPressMsg{Code: tea.KeyF11})
	if len(runs) != 2 || runs[1] != "/w/clean: make lint" {
		t.Errorf("runs = %v", runs)
	}
	// Commit needs changes: on a clean repository it stays off.
	m = press(m, tea.KeyPressMsg{Code: tea.KeyF6, Mod: tea.ModShift})
	if len(runs) != 2 {
		t.Errorf("Commit ran on a clean repository: %v", runs)
	}
}
