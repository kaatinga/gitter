package ui

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// row is one line of a pane: styled for normal display, plain for the
// highlighted cursor line, where per-column colours would fight the bar.
type row struct {
	plain  string
	styled string
}

// scroll is the cursor and viewport of one pane.
type scroll struct {
	cursor int
	offset int
}

// move shifts the cursor by delta within n rows.
func (s *scroll) move(delta, n int) {
	s.cursor = max(0, min(n-1, s.cursor+delta))
}

// fit keeps the cursor inside n rows and visible in a window of height h.
func (s *scroll) fit(n, h int) {
	s.cursor = max(0, min(n-1, s.cursor))
	if h <= 0 {
		return
	}
	if s.cursor < s.offset {
		s.offset = s.cursor
	}
	if s.cursor >= s.offset+h {
		s.offset = s.cursor - h + 1
	}
	s.offset = max(0, min(s.offset, n-h))
}

// pane draws a bordered box of exactly w×h cells with title in the top
// border and the cursor position in the bottom border.
type pane struct {
	title    string
	rows     []row
	empty    string // shown when rows is empty
	focused  bool
	noCursor bool   // a read-only panel: no cursor bar
	toolbar  string // optional first line, set off from the rows by a rule
}

// toolbarLines is how many inner lines a toolbar takes: itself and the rule.
const toolbarLines = 2

func (p pane) render(sc *scroll, w, h int) string {
	if w < 4 || h < 3 {
		return ""
	}
	iw, ih := w-2, h-2
	if p.toolbar != "" {
		ih -= toolbarLines
	}
	if ih < 1 {
		return ""
	}
	sc.fit(len(p.rows), ih)

	border := styles.border
	if p.focused {
		border = styles.borderFocused
	}
	title := styles.title
	if p.focused {
		title = styles.titleFocused
	}

	var b strings.Builder

	// Top border: ╭─ title ───╮
	t := ansi.Truncate(p.title, max(0, iw-3), "…")
	fill := max(0, iw-1-ansi.StringWidth(t)-2)
	b.WriteString(border.Render("╭─"))
	b.WriteString(title.Render(" " + t + " "))
	b.WriteString(border.Render(strings.Repeat("─", fill) + "╮"))
	b.WriteByte('\n')

	side := border.Render("│")
	if p.toolbar != "" {
		b.WriteString(side + pad(ansi.Truncate(p.toolbar, iw, ""), iw) + side + "\n")
		b.WriteString(border.Render("├"+strings.Repeat("─", iw)+"┤") + "\n")
	}
	for i := range ih {
		idx := sc.offset + i
		var line string
		switch {
		case idx < len(p.rows) && idx == sc.cursor && !p.noCursor:
			bar := styles.cursor
			if p.focused {
				bar = styles.cursorFocused
			}
			line = bar.Render(pad(ansi.Truncate(p.rows[idx].plain, iw, "…"), iw))
		case idx < len(p.rows):
			line = pad(ansi.Truncate(p.rows[idx].styled, iw, "…"), iw)
		case i == 0 && len(p.rows) == 0:
			line = pad(styles.dim.Render(ansi.Truncate(p.empty, iw, "…")), iw)
		default:
			line = strings.Repeat(" ", iw)
		}
		b.WriteString(side + line + side + "\n")
	}

	// Bottom border: ╰──── 3/120 ─╯
	pos := ""
	if len(p.rows) > 0 && !p.noCursor {
		pos = fmt.Sprintf(" %d/%d ", sc.cursor+1, len(p.rows))
	}
	if ansi.StringWidth(pos)+1 > iw {
		pos = ""
	}
	fill = iw - ansi.StringWidth(pos) - min(1, len(pos))
	b.WriteString(border.Render("╰" + strings.Repeat("─", fill) + pos + strings.Repeat("─", min(1, len(pos))) + "╯"))
	return b.String()
}

// pad right-fills s with spaces to display width w.
func pad(s string, w int) string {
	if n := ansi.StringWidth(s); n < w {
		return s + strings.Repeat(" ", w-n)
	}
	return s
}

var styles = struct {
	border, borderFocused lipgloss.Style
	title, titleFocused   lipgloss.Style
	cursor, cursorFocused lipgloss.Style
	dim, hash, date       lipgloss.Style
	author, refs          lipgloss.Style
	staged, unstaged      lipgloss.Style
	untracked, dirty, bad lipgloss.Style
	unpushed              lipgloss.Style
	help, notice, failure lipgloss.Style
	busy, conflict        lipgloss.Style
	filterOn, filterOff   lipgloss.Style
	fkeyNum, fkeyLabel    lipgloss.Style
	fkeyOff               lipgloss.Style
}{
	border:        lipgloss.NewStyle().Foreground(lipgloss.Color("8")),
	borderFocused: lipgloss.NewStyle().Foreground(lipgloss.Color("6")),
	title:         lipgloss.NewStyle().Foreground(lipgloss.Color("7")),
	titleFocused:  lipgloss.NewStyle().Foreground(lipgloss.Color("15")).Bold(true),
	cursor:        lipgloss.NewStyle().Background(lipgloss.Color("236")),
	cursorFocused: lipgloss.NewStyle().Background(lipgloss.Color("6")).Foreground(lipgloss.Color("0")),
	dim:           lipgloss.NewStyle().Foreground(lipgloss.Color("8")),
	hash:          lipgloss.NewStyle().Foreground(lipgloss.Color("3")),
	date:          lipgloss.NewStyle().Foreground(lipgloss.Color("8")),
	author:        lipgloss.NewStyle().Foreground(lipgloss.Color("4")),
	refs:          lipgloss.NewStyle().Foreground(lipgloss.Color("2")),
	staged:        lipgloss.NewStyle().Foreground(lipgloss.Color("2")),
	unstaged:      lipgloss.NewStyle().Foreground(lipgloss.Color("1")),
	untracked:     lipgloss.NewStyle().Foreground(lipgloss.Color("5")),
	dirty:         lipgloss.NewStyle().Background(lipgloss.Color("117")).Foreground(lipgloss.Color("0")), // light blue, inverted
	unpushed:      lipgloss.NewStyle().Background(lipgloss.Color("214")).Foreground(lipgloss.Color("0")), // orange, inverted
	bad:           lipgloss.NewStyle().Foreground(lipgloss.Color("1")),
	help:          lipgloss.NewStyle().Foreground(lipgloss.Color("8")),
	notice:        lipgloss.NewStyle().Foreground(lipgloss.Color("2")),
	failure:       lipgloss.NewStyle().Foreground(lipgloss.Color("1")),
	busy:          lipgloss.NewStyle().Foreground(lipgloss.Color("3")),
	filterOn:      lipgloss.NewStyle().Background(lipgloss.Color("6")).Foreground(lipgloss.Color("0")),
	filterOff:     lipgloss.NewStyle().Background(lipgloss.Color("238")).Foreground(lipgloss.Color("250")),
	conflict:      lipgloss.NewStyle().Background(lipgloss.Color("9")).Foreground(lipgloss.Color("0")), // red, inverted
	fkeyNum:       lipgloss.NewStyle().Foreground(lipgloss.Color("15")),
	fkeyLabel:     lipgloss.NewStyle().Background(lipgloss.Color("6")).Foreground(lipgloss.Color("0")),
	fkeyOff:       lipgloss.NewStyle().Background(lipgloss.Color("238")).Foreground(lipgloss.Color("244")),
}
