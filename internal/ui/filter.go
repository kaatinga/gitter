package ui

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// filter chooses which repositories the left panel lists.
type filter int

const (
	filterAll     filter = iota
	filterChanged        // uncommitted changes, conflicts included
	filterIssues         // unresolved merge conflicts
)

// filterButtons is the toolbar above the repository list. Each button also
// has a digit key: digits do not depend on the keyboard layout.
var filterButtons = []struct {
	label string
	key   string
	f     filter
}{
	{label: "all", key: "1", f: filterAll},
	{label: "updated", key: "2", f: filterChanged},
	{label: "issues", key: "3", f: filterIssues},
}

// listed reports whether the repository at path belongs in the left panel
// under the current filter. Under updated and issues a repository whose
// status is not read yet is left out.
func (m Model) listed(path string) bool {
	st := m.state[path]
	switch m.filter {
	case filterChanged:
		// Changes to commit or commits to push.
		return st.statusLoaded && (len(st.status.Changes) > 0 || st.status.Ahead() > 0)
	case filterIssues:
		return st.statusLoaded && st.status.Conflicted()
	}
	return true
}

// visible returns the indexes into m.repos of the listed repositories.
func (m Model) visible() []int {
	v := make([]int, 0, len(m.repos))
	for i, r := range m.repos {
		if m.listed(r.Path) {
			v = append(v, i)
		}
	}
	return v
}

// indexOf returns the position of the repository at path in the visible
// list, or -1.
func (m Model) indexOf(path string) int {
	for i, ri := range m.visible() {
		if m.repos[ri].Path == path {
			return i
		}
	}
	return -1
}

// filterBar renders the filter toolbar and returns where each button lies,
// counted from the first inner column of the left panel.
func (m Model) filterBar() (string, []span) {
	var b strings.Builder
	spans := make([]span, 0, len(filterButtons))
	x := 0
	for i, fb := range filterButtons {
		b.WriteByte(' ')
		x++
		style := styles.filterOff
		if fb.f == m.filter {
			style = styles.filterOn
		}
		s := style.Render(" " + fb.label + " ")
		w := ansi.StringWidth(s)
		spans = append(spans, span{from: x, to: x + w, idx: i})
		b.WriteString(s)
		x += w
	}
	return b.String(), spans
}

// listEmpty is what the left panel says when no repository is listed.
func (m Model) listEmpty() string {
	for _, r := range m.repos {
		if !m.state[r.Path].statusLoaded {
			return "loading…"
		}
	}
	switch m.filter {
	case filterChanged:
		return "nothing to commit or push"
	case filterIssues:
		return "no merge conflicts"
	}
	return "no repositories"
}

// setFilter switches the left panel to f.
func (m Model) setFilter(f filter) (Model, tea.Cmd) {
	m.filter = f
	return m, nil
}

// clickFilter switches to the filter button under column x of the left
// panel's inner area.
func (m Model) clickFilter(x int) (Model, tea.Cmd) {
	_, spans := m.filterBar()
	for _, s := range spans {
		if x >= s.from && x < s.to {
			return m.setFilter(filterButtons[s.idx].f)
		}
	}
	return m, nil
}
