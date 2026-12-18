package ui

import (
	"context"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/kaatinga/gitter/internal/committer"
)

// Committer commits the changes of a repository, optionally pushing them.
type Committer interface {
	Commit(ctx context.Context, dir string) (string, error)
	CommitPush(ctx context.Context, dir string) (string, error)
}

// actionTimeout bounds one run of the commit tool: it asks an AI model for
// the message and may push over the network.
const actionTimeout = 3 * time.Minute

type action int

const (
	actionNone action = iota
	actionCommit
	actionPush
)

// span is the horizontal extent [from, to) of a function key bar entry and
// its index into fkeys.
type span struct {
	from, to int
	idx      int
}

type actionDoneMsg struct {
	path string
	act  action
	out  string
	err  error
}

// start runs act on the selected repository unless something already runs
// there.
func (m Model) start(act action) (Model, tea.Cmd) {
	r, ok := m.selected()
	if !ok || !m.showChanges() || m.running[r.Path] != actionNone {
		return m, nil
	}
	m.running[r.Path] = act
	m.notice, m.noticeFailed = "", false

	c := m.committer
	return m, func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), actionTimeout)
		defer cancel()
		var out string
		var err error
		switch act {
		case actionPush:
			out, err = c.CommitPush(ctx, r.Path)
		default:
			out, err = c.Commit(ctx, r.Path)
		}
		return actionDoneMsg{path: r.Path, act: act, out: out, err: err}
	}
}

// finish records the outcome of a run and reloads the repository.
func (m Model) finish(msg actionDoneMsg) (Model, tea.Cmd) {
	delete(m.running, msg.path)

	name := msg.path
	for _, r := range m.repos {
		if r.Path == msg.path {
			name = r.Name
		}
	}
	summary := committer.Summary(msg.out)
	if msg.err != nil {
		m.noticeFailed = true
		m.notice = name + ": " + msg.err.Error()
		if summary != "" {
			m.notice += " · " + summary
		}
	} else {
		m.noticeFailed = false
		verb := "committed"
		if msg.act == actionPush {
			verb = "committed and pushed"
		}
		m.notice = name + ": " + verb
		if summary != "" {
			m.notice += " · " + summary
		}
	}
	if st := m.state[msg.path]; st != nil {
		st.commitsLoaded = false
	}
	return m, tea.Batch(m.loadStatus(msg.path), m.loadLog(msg.path))
}

// click handles a left click: an entry of the function key bar acts as its
// key, a filter button switches the list.
func (m Model) click(msg tea.MouseClickMsg) (Model, tea.Cmd) {
	if msg.Button != tea.MouseLeft {
		return m, nil
	}
	if msg.Y == m.height-1 {
		return m.clickKeybar(msg.X)
	}
	// The filter toolbar is the first inner line of the left panel.
	if l := m.layout(); msg.Y == 1 && msg.X > 0 && msg.X < l.leftW-1 {
		return m.clickFilter(msg.X - 1)
	}
	return m, nil
}

// wheel scrolls the pane under the pointer.
func (m Model) wheel(msg tea.MouseWheelMsg) (Model, tea.Cmd) {
	const step = 3
	delta := 0
	switch msg.Button {
	case tea.MouseWheelUp:
		delta = -step
	case tea.MouseWheelDown:
		delta = step
	default:
		return m, nil
	}
	l := m.layout()
	st := m.selectedState()
	switch {
	case msg.X < l.leftW:
		m.repoSc.move(delta, len(m.visible()))
	case st == nil:
	case msg.Y < l.changesH:
		m.changeSc.move(delta, len(st.status.Changes))
	default:
		m.logSc.move(delta, len(st.commits))
	}
	return m, nil
}
