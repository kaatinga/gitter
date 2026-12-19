package ui

import (
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// Keys of Commit, Push and Pull all. They match buttons 3, 4 and 5 of the
// Razer Tartarus keypad (see the README), so they must stay function keys
// with Shift: plain letters would commit on a stray keypress and depend on the
// keyboard layout.
const (
	keyCommit = "shift+f6"
	keyPush   = "shift+f7"

	// Terminal.app sends Shift+F6 and Shift+F7 as the legacy F14 and F15.
	keyCommitLegacy = "f14"
	keyPushLegacy   = "f15"

	// Pull all, and Terminal.app's name for Shift+F8.
	keyPullAll       = "shift+f8"
	keyPullAllLegacy = "f16"

	// Buttons 4 and 5 send their key with fn held, so that macOS's function
	// key table does not turn F7 and F8 into media keys. Terminal.app then
	// drops the Shift and sends plain F7 and F8.
	keyPushFn    = "f7"
	keyPullAllFn = "f8"
)

// fkey is one entry of the function key bar at the bottom of the screen, as
// in Midnight Commander. Clicking it acts as pressing the key.
type fkey struct {
	name  string // as shown: "⇧F6"
	label string
	key   tea.Key // the key a click presses
	cmd   int     // 1 + index into Model.commands for the user's commands
	// enabled reports whether the entry is active; nil means always.
	enabled func(Model) bool
}

var fkeys = []fkey{
	{name: "⇧F6", label: "Commit", key: tea.Key{Code: tea.KeyF6, Mod: tea.ModShift}, enabled: Model.canRun},
	{name: "⇧F7", label: "Push", key: tea.Key{Code: tea.KeyF7, Mod: tea.ModShift}, enabled: Model.canRun},
	{name: "⇧F8", label: "Pull all", key: tea.Key{Code: tea.KeyF8, Mod: tea.ModShift}, enabled: Model.canPull},
	{name: "F5", label: "Reload", key: tea.Key{Code: tea.KeyF5}},
	{name: "F10", label: "Quit", key: tea.Key{Code: tea.KeyF10}},
}

// fkeyLabelW is the width of every label cell, so the bar does not jump when
// an entry turns on or off.
const fkeyLabelW = 8

// canRun reports whether Commit and Push would do something now: the
// selected repository has changes and no run is in progress there.
func (m Model) canRun() bool {
	r, ok := m.selected()
	return ok && m.pull == nil && m.showChanges() && !m.busy(r.Path)
}

// canCommand reports whether the user's commands can run now: a repository
// is selected, with or without changes, and nothing runs there.
func (m Model) canCommand() bool {
	r, ok := m.selected()
	return ok && m.pull == nil && !m.busy(r.Path)
}

func (m Model) busy(path string) bool {
	_, ok := m.running[path]
	return ok
}

// bar is the function key bar: gitter's own entries with the user's
// commands before Reload and Quit.
func (m Model) bar() []fkey {
	const own = 3 // Commit, Push, Pull all
	out := make([]fkey, 0, len(fkeys)+len(m.commands))
	out = append(out, fkeys[:own]...)
	for i, c := range m.commands {
		out = append(out, fkey{name: c.Label(), label: c.Name, cmd: i + 1, enabled: Model.canCommand})
	}
	return append(out, fkeys[own:]...)
}

// keybar renders the function key bar and returns where each entry lies,
// counted from column 0 of the screen.
func (m Model) keybar() (string, []span) {
	var b strings.Builder
	bar := m.bar()
	spans := make([]span, 0, len(bar))
	x := 0
	for i, k := range bar {
		if i > 0 {
			b.WriteByte(' ')
			x++
		}
		label := styles.fkeyLabel
		if k.enabled != nil && !k.enabled(m) {
			label = styles.fkeyOff
		}
		s := styles.fkeyNum.Render(k.name) + label.Render(pad(" "+k.label, fkeyLabelW))
		w := ansi.StringWidth(s)
		spans = append(spans, span{from: x, to: x + w, idx: i})
		b.WriteString(s)
		x += w
	}
	return b.String(), spans
}

// bottomLines are the last two lines of the screen: the notification line
// (runs in progress, else the result of the last one) and the function key
// bar under it.
const bottomLines = 2

func (m Model) bottomLines() string {
	var note string
	switch {
	case len(m.running) > 0 || m.pull != nil:
		note = styles.busy.Render(ansi.Truncate(" "+m.runningText(), m.width, "…"))
	case m.notice != "" && m.noticeFailed:
		note = styles.failure.Render(ansi.Truncate(" "+m.notice, m.width, "…"))
	case m.notice != "":
		note = styles.notice.Render(ansi.Truncate(" "+m.notice, m.width, "…"))
	}
	bar, _ := m.keybar()
	return pad(note, m.width) + "\n" + pad(ansi.Truncate(bar, m.width, ""), m.width)
}

// runningText lists the runs in progress: "bcm: committing… · mon: pushing…"
// or "pulling… 12/50".
func (m Model) runningText() string {
	if m.pull != nil {
		return fmt.Sprintf("pulling… %d/%d", m.pull.done, m.pull.total)
	}
	parts := make([]string, 0, len(m.running))
	for _, r := range m.repos {
		j, ok := m.running[r.Path]
		if !ok {
			continue
		}
		switch j.act {
		case actionCommit:
			parts = append(parts, r.Name+": committing…")
		case actionPush:
			parts = append(parts, r.Name+": committing and pushing…")
		case actionCommand:
			parts = append(parts, r.Name+": "+m.commands[j.cmd].Name+"…")
		}
	}
	slices.Sort(parts)
	return strings.Join(parts, " · ")
}

// clickKeybar presses the function key under column x; armed is what
// disarm returned for this click.
func (m Model) clickKeybar(x, armed int) (Model, tea.Cmd) {
	_, spans := m.keybar()
	bar := m.bar()
	for _, s := range spans {
		if x < s.from || x >= s.to {
			continue
		}
		if k := bar[s.idx]; k.cmd > 0 {
			return m.pressCommand(k.cmd-1, armed)
		}
		return m.key(tea.KeyPressMsg(bar[s.idx].key))
	}
	return m, nil
}
