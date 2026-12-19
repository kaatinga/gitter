package ui

import (
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/kaatinga/gitter/internal/command"
)

// actionTimeout bounds one run of a command: the commit tool asks an AI
// model for the message and may push over the network.
const actionTimeout = 3 * time.Minute

// job is a run in progress in one repository: one of the user's commands.
type job struct {
	cmd int // index into Model.commands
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

// finish records the outcome of a run and reloads the repository.
func (m Model) finish(msg actionDoneMsg) (Model, tea.Cmd) {
	delete(m.running, msg.path)

	name := msg.path
	for _, r := range m.repos {
		if r.Path == msg.path {
			name = r.Name
		}
	}
	summary := command.Summary(msg.out)
	cmdName := m.commands[msg.job.cmd].Name
	if msg.err != nil {
		m.noticeFailed = true
		m.notice = name + ": " + cmdName + ": " + msg.err.Error()
	} else {
		m.noticeFailed = false
		m.notice = name + ": " + cmdName + " done"
	}
	if summary != "" {
		m.notice += " · " + summary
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
