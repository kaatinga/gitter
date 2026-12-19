package ui

import (
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/kaatinga/gitter/internal/git"
	"github.com/kaatinga/gitter/internal/repos"
)

func TestClickSelectsRepository(t *testing.T) {
	list := []repos.Repo{{Name: "a", Path: "/w/a"}, {Name: "b", Path: "/w/b"}, {Name: "c", Path: "/w/c"}}
	g := fakeGit{status: map[string]git.Status{
		"/w/c": {Changes: []git.Change{{X: ' ', Y: 'M', Path: "x.go"}, {X: ' ', Y: 'M', Path: "y.go"}}},
	}}
	var calls []string
	m := New("/w", list, g, g).WithCommands(commitCommands, fakeRunner{calls: &calls}, nil)
	m.filter = filterAll
	next, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 20})
	m = drive(t, next.(Model), m.Init())
	click := func(m Model, x, y int) Model {
		next, cmd := m.Update(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
		return drive(t, next.(Model), cmd)
	}

	// Rows start at line 3: border, filter toolbar, rule.
	m = click(m, 3, 5)
	if r, _ := m.selected(); r.Name != "c" || m.focus != focusRepos {
		t.Fatalf("selected %q, focus %v", r.Name, m.focus)
	}
	// Below the last repository: nothing changes.
	m = click(m, 3, 10)
	if r, _ := m.selected(); r.Name != "c" {
		t.Errorf("click under the list selected %q", r.Name)
	}
	// The second file of c's Changes panel.
	m = click(m, 40, 2)
	if m.focus != focusChanges || m.changeSc.cursor != 1 {
		t.Errorf("changes click: focus %v cursor %d", m.focus, m.changeSc.cursor)
	}
	m = click(m, 3, 3)
	if r, _ := m.selected(); r.Name != "a" || m.focus != focusRepos {
		t.Errorf("selected %q, focus %v", r.Name, m.focus)
	}
}
