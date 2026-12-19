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
	actionCommand // one of the user's commands
)

// job is a run in progress in one repository.
type job struct {
	act action
	cmd int // index into Model.commands, for actionCommand
}

// span is the horizontal extent [from, to) of a function key bar entry and
// its index into fkeys.
type span struct {
	from, to int
	idx      int
}

type actionDoneMsg struct {
	path string
	job  job
	out  string
	err  error
}

// start runs act on the selected repository unless something already runs
// there.
func (m Model) start(act action) (Model, tea.Cmd) {
	r, ok := m.selected()
	if !ok || !m.showChanges() || m.busy(r.Path) {
		return m, nil
	}
	m.running[r.Path] = job{act: act}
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
		return actionDoneMsg{path: r.Path, job: job{act: act}, out: out, err: err}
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
		if msg.job.act == actionCommand {
			m.notice = name + ": " + m.commands[msg.job.cmd].Name + ": " + msg.err.Error()
		}
		if summary != "" {
			m.notice += " · " + summary
		}
	} else {
		m.noticeFailed = false
		verb := "committed"
		switch msg.job.act {
		case actionPush:
			verb = "committed and pushed"
		case actionCommand:
			verb = m.commands[msg.job.cmd].Name + " done"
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
	armed := m.disarm()
	if msg.Y == m.height-1 {
		return m.clickKeybar(msg.X, armed)
	}
	l := m.layout()
	if msg.Y >= l.bodyH {
		return m, nil
	}
	if msg.X < l.leftW {
		// The filter toolbar is the first inner line of the left panel.
		if msg.Y == 1 && msg.X > 0 && msg.X < l.leftW-1 {
			return m.clickFilter(msg.X - 1)
		}
		// Repositories start under the border, the toolbar and its rule.
		m.focus = focusRepos
		clickRow(&m.repoSc, msg.Y-1-toolbarLines, l.bodyH-2-toolbarLines, len(m.visible()))
		return m, nil
	}
	st := m.selectedState()
	switch {
	case st == nil:
	case msg.Y < l.changesH:
		m.focus = focusChanges
		clickRow(&m.changeSc, msg.Y-1, l.changesH-2, len(st.status.Changes))
	case msg.Y >= l.changesH+l.issueH:
		m.focus = focusCommits
		clickRow(&m.logSc, msg.Y-l.changesH-l.issueH-1, l.commitsH-2, len(st.commits))
	}
	return m, nil
}

// clickRow moves the cursor of a pane to the row clicked: row y of its h
// visible rows, counted from the first, out of n.
func clickRow(sc *scroll, y, h, n int) {
	if y < 0 || y >= h {
		return
	}
	if i := sc.offset + y; i < n {
		sc.cursor = i
	}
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
