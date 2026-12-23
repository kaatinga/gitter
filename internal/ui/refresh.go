package ui

import (
	"time"

	tea "charm.land/bubbletea/v2"
)

// refreshMsg asks for the periodic re-read of every repository.
type refreshMsg struct{}

// WithRefresh re-reads the status of every repository, and the log of the
// selected one, every interval, so changes made outside gitter show up by
// themselves. Unlike Reload it keeps what is on screen until the new state
// arrives: nothing goes dim, and the notes of the last Pull all stay. Zero
// turns it off.
func (m Model) WithRefresh(interval time.Duration) Model {
	m.refreshEvery = interval
	return m
}

func (m Model) nextRefresh() tea.Cmd {
	if m.refreshEvery <= 0 {
		return nil
	}
	return tea.Tick(m.refreshEvery, func(time.Time) tea.Msg { return refreshMsg{} })
}

// refresh re-reads every repository in place and schedules the next round.
func (m Model) refresh() (Model, tea.Cmd) {
	cmds := make([]tea.Cmd, 0, len(m.repos)+2)
	for _, r := range m.repos {
		cmds = append(cmds, m.loadStatus(r.Path))
	}
	if r, ok := m.selected(); ok {
		cmds = append(cmds, m.loadLog(r.Path))
	}
	return m, tea.Batch(append(cmds, m.nextRefresh())...)
}
