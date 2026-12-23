package ui

import (
	"errors"
	"testing"
	"time"

	"github.com/kaatinga/gitter/internal/git"
	"github.com/kaatinga/gitter/internal/repos"
)

func TestRefreshKeepsState(t *testing.T) {
	list := []repos.Repo{{Name: "a", Path: "/w/a"}, {Name: "b", Path: "/w/b"}}
	g := fakeGit{status: map[string]git.Status{}}
	m := New("/w", list, g, g)
	m.filter = filterAll
	m = drive(t, m, m.Init())
	m.state["/w/b"].pullErr = errors.New("git pull: exit status 1")

	// A change made outside gitter.
	g.status["/w/a"] = git.Status{Changes: []git.Change{{X: ' ', Y: 'M', Path: "x.go"}}}
	next, cmd := m.Update(refreshMsg{})
	m = next.(Model)
	if !m.state["/w/a"].statusLoaded {
		t.Error("refresh cleared the state before the new one arrived")
	}
	m = drive(t, m, cmd)
	if len(m.state["/w/a"].status.Changes) != 1 {
		t.Error("refresh missed the new change")
	}
	if m.state["/w/b"].pullErr == nil {
		t.Error("refresh dropped the Pull all note")
	}

	// Off without WithRefresh; with it, every round schedules the next.
	if m.nextRefresh() != nil {
		t.Error("refresh scheduled without WithRefresh")
	}
	if m.WithRefresh(30*time.Second).nextRefresh() == nil {
		t.Error("no refresh scheduled")
	}
}
