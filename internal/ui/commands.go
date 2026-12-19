package ui

import (
	"context"
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/kaatinga/gitter/internal/command"
)

// Runner runs a shell command line in a repository.
type Runner interface {
	Run(ctx context.Context, dir, line string) (string, error)
}

// ReservedKeys are the keys gitter itself uses; the user's commands may not
// take them.
var ReservedKeys = []string{
	"q", "ctrl+c", "f10", "tab", "shift+tab", "left", "h", "right", "l",
	keyCommit, keyCommitLegacy, keyPush, keyPushLegacy, keyPushFn,
	keyPullAll, keyPullAllLegacy, keyPullAllFn,
	"1", "2", "3", "r", "f5",
	"up", "k", "down", "j", "pgup", "ctrl+b", "pgdown", "ctrl+f", "space",
	"home", "g", "end", "shift+g",
}

// WithCommands adds the user's commands from ~/.gitter.yaml to the key bar.
// A configuration that could not be read is reported in the notification
// line, and gitter runs without it.
func (m Model) WithCommands(cmds []command.Command, r Runner, loadErr error) Model {
	m.commands, m.runner = cmds, r
	if loadErr != nil {
		m.notice, m.noticeFailed = loadErr.Error(), true
	}
	return m
}

// disarm forgets a command waiting for its second press, together with its
// prompt, and returns what was armed. Every key press and click calls it, so
// any other input cancels the confirmation.
func (m *Model) disarm() int {
	armed := m.armed
	if armed != 0 {
		m.armed = 0
		m.notice, m.noticeFailed = "", false
	}
	return armed
}

// pressCommand runs the user's command i in the selected repository; one
// with confirm only asks on the first press. armed is what disarm returned
// for this press.
func (m Model) pressCommand(i, armed int) (Model, tea.Cmd) {
	r, ok := m.selected()
	if !ok || !m.canCommand() {
		return m, nil
	}
	c := m.commands[i]
	if c.Confirm && armed != i+1 {
		m.armed = i + 1
		m.notice = fmt.Sprintf("%s: press %s again to run `%s`", r.Name, c.Label(), c.Run)
		m.noticeFailed = false
		return m, nil
	}
	j := job{act: actionCommand, cmd: i}
	m.running[r.Path] = j
	m.notice, m.noticeFailed = "", false
	run := m.runner
	return m, func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), actionTimeout)
		defer cancel()
		out, err := run.Run(ctx, r.Path, c.Run)
		return actionDoneMsg{path: r.Path, job: j, out: out, err: err}
	}
}
