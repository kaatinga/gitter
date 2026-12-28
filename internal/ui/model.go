// Package ui is the terminal interface: repositories on the left, the
// selected repository's changes and commits on the right.
package ui

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/kaatinga/gitter/internal/command"
	"github.com/kaatinga/gitter/internal/git"
	"github.com/kaatinga/gitter/internal/repos"
)

// Inspector reads the state of a repository.
type Inspector interface {
	Status(ctx context.Context, dir string) (git.Status, error)
	Log(ctx context.Context, dir string, limit int) ([]git.Commit, error)
}

const (
	logLimit     = 500
	queryTimeout = 15 * time.Second
)

type focus int

const (
	focusRepos focus = iota
	focusChanges
	focusCommits
)

// repoState is what is known about one repository. A nil commits slice with
// commitsLoaded false means the log has not been asked for yet.
type repoState struct {
	status        git.Status
	statusLoaded  bool
	statusErr     error
	commits       []git.Commit
	commitsLoaded bool
	commitsErr    error
	pullOut       string // output of the last Pull all
	pullErr       error  // its failure, conflicts included
}

type statusMsg struct {
	path   string
	status git.Status
	err    error
}

type logMsg struct {
	path    string
	commits []git.Commit
	err     error
}

// Model is the Bubble Tea model of the whole screen.
type Model struct {
	root    string
	repos   []repos.Repo
	git     Inspector
	puller  Puller
	state   map[string]*repoState
	running map[string]job // repository path → run in progress there
	pull    *pullRun       // Pull all in progress, else nil

	commands []command.Command // the user's own key bar commands
	runner   Runner
	armed    int // 1 + index of the command waiting for its second press, 0 none

	refreshEvery time.Duration // re-read all repositories this often; 0 never

	notice       string // result of the last action, shown in the bottom line
	noticeFailed bool

	filter  filter // which repositories the left panel lists
	selPath string // the repository the user last selected

	focus                   focus
	repoSc, changeSc, logSc scroll
	width, height           int
}

// New returns the model for the repositories found below root.
func New(root string, list []repos.Repo, g Inspector, p Puller) Model {
	m := Model{
		root: root, repos: list, git: g, puller: p,
		state:   make(map[string]*repoState),
		running: make(map[string]job),
		filter:  filterChanged,
	}
	for _, r := range list {
		m.state[r.Path] = &repoState{}
	}
	return m
}

func (m Model) Init() tea.Cmd { return tea.Batch(m.loadAll(), m.nextRefresh()) }

// loadAll reads the status of every repository (for the dirty markers) and
// the log of the selected one.
func (m Model) loadAll() tea.Cmd {
	cmds := make([]tea.Cmd, 0, len(m.repos)+1)
	if r, ok := m.selected(); ok {
		cmds = append(cmds, m.loadLog(r.Path))
	}
	for _, r := range m.repos {
		cmds = append(cmds, m.loadStatus(r.Path))
	}
	return tea.Batch(cmds...)
}

func (m Model) loadStatus(path string) tea.Cmd {
	g := m.git
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), queryTimeout)
		defer cancel()
		st, err := g.Status(ctx, path)
		return statusMsg{path: path, status: st, err: err}
	}
}

func (m Model) loadLog(path string) tea.Cmd {
	g := m.git
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), queryTimeout)
		defer cancel()
		commits, err := g.Log(ctx, path, logLimit)
		return logMsg{path: path, commits: commits, err: err}
	}
}

// selected returns the repository under the cursor of the left panel; there
// is none when the filter lists nothing.
func (m Model) selected() (repos.Repo, bool) {
	v := m.visible()
	if len(v) == 0 {
		return repos.Repo{}, false
	}
	return m.repos[v[max(0, min(len(v)-1, m.repoSc.cursor))]], true
}

func (m Model) selectedState() *repoState {
	r, ok := m.selected()
	if !ok {
		return nil
	}
	return m.state[r.Path]
}

// showChanges reports whether the changes pane is on screen: only when the
// selected repository has changed files.
func (m Model) showChanges() bool {
	st := m.selectedState()
	return st != nil && len(st.status.Changes) > 0
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	before, _ := m.selected()
	cursor := m.repoSc.cursor
	next, cmd := m.update(msg)

	// The list can change under the cursor: a filter switch, a repository
	// turning clean or conflicted. Unless the user moved the cursor, keep it
	// on the repository they chose, if it is still listed.
	if next.repoSc.cursor != cursor {
		if r, ok := next.selected(); ok {
			next.selPath = r.Path
		}
	} else if i := next.indexOf(next.selPath); i >= 0 {
		next.repoSc.cursor = i
	}
	after, ok := next.selected()
	if ok && next.selPath == "" {
		next.selPath = after.Path
	}
	if after.Path != before.Path {
		next.changeSc, next.logSc = scroll{}, scroll{}
		if st := next.selectedState(); st != nil && !st.commitsLoaded {
			cmd = tea.Batch(cmd, next.loadLog(after.Path))
		}
	}
	next.fitAll()
	return next, cmd
}

// fitAll keeps every pane's viewport around its cursor. It runs after each
// update so View, which works on a copy, starts from the scrolled offsets.
func (m *Model) fitAll() {
	m.fixFocus()
	l := m.layout()
	m.repoSc.fit(len(m.visible()), l.bodyH-2-toolbarLines)
	if st := m.selectedState(); st != nil {
		m.changeSc.fit(len(st.status.Changes), l.changesH-2)
		m.logSc.fit(len(st.commits), l.commitsH-2)
	}
}

func (m Model) update(msg tea.Msg) (Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		return m, nil

	case statusMsg:
		if st := m.state[msg.path]; st != nil {
			st.status, st.statusErr, st.statusLoaded = msg.status, msg.err, true
		}
		return m, nil

	case logMsg:
		if st := m.state[msg.path]; st != nil {
			st.commits, st.commitsErr, st.commitsLoaded = msg.commits, msg.err, true
		}
		return m, nil

	case actionDoneMsg:
		return m.finish(msg)

	case refreshMsg:
		return m.refresh()

	case pullDoneMsg:
		return m.finishPull(msg)

	case tea.MouseClickMsg:
		return m.click(msg)

	case tea.MouseWheelMsg:
		return m.wheel(msg)

	case tea.KeyPressMsg:
		return m.key(msg)
	}
	return m, nil
}

func (m Model) key(msg tea.KeyPressMsg) (Model, tea.Cmd) {
	armed := m.disarm()
	for i, c := range m.commands {
		if slices.Contains(c.Keys(), msg.String()) {
			return m.pressCommand(i, armed)
		}
	}
	switch msg.String() {
	case "q", "ctrl+c", "f10":
		return m, tea.Quit
	case "tab":
		m.cycleFocus(1)
		return m, nil
	case "shift+tab":
		m.cycleFocus(-1)
		return m, nil
	case "left", "h":
		m.focus = focusRepos
		return m, nil
	case "right", "l":
		if m.focus == focusRepos {
			m.cycleFocus(1)
		}
		return m, nil
	case keyPullAll, keyPullAllLegacy, keyPullAllFn:
		return m.startPull()
	case "1", "2", "3":
		for _, fb := range filterButtons {
			if fb.key == msg.String() {
				return m.setFilter(fb.f)
			}
		}
	case "r", "f5":
		for _, r := range m.repos {
			m.state[r.Path] = &repoState{}
		}
		return m, m.loadAll()
	}

	sc, n, page := m.focused()
	if sc == nil {
		return m, nil
	}
	switch msg.String() {
	case "up", "k":
		sc.move(-1, n)
	case "down", "j":
		sc.move(1, n)
	case "pgup", "ctrl+b":
		sc.move(-page, n)
	case "pgdown", "ctrl+f", "space":
		sc.move(page, n)
	case "home", "g":
		sc.move(-n, n)
	case "end", "G":
		sc.move(n, n)
	}

	return m, nil
}

// focused returns the scroll state of the focused pane, its row count and
// the number of rows a page moves.
func (m *Model) focused() (*scroll, int, int) {
	l := m.layout()
	st := m.selectedState()
	switch m.focus {
	case focusRepos:
		return &m.repoSc, len(m.visible()), max(1, l.bodyH-2-toolbarLines)
	case focusChanges:
		if st == nil {
			return nil, 0, 0
		}
		return &m.changeSc, len(st.status.Changes), max(1, l.changesH-2)
	case focusCommits:
		if st == nil {
			return nil, 0, 0
		}
		return &m.logSc, len(st.commits), max(1, l.commitsH-2)
	}
	return nil, 0, 0
}

func (m *Model) cycleFocus(dir int) {
	order := []focus{focusRepos, focusCommits}
	if m.showChanges() {
		order = []focus{focusRepos, focusChanges, focusCommits}
	}
	i := 0
	for j, f := range order {
		if f == m.focus {
			i = j
		}
	}
	m.focus = order[(i+dir+len(order))%len(order)]
}

// fixFocus moves focus off the changes pane once it disappears.
func (m *Model) fixFocus() {
	if m.focus == focusChanges && !m.showChanges() {
		m.focus = focusCommits
	}
}

type layout struct {
	leftW, rightW int
	bodyH         int
	changesH      int // 0 when the changes pane is hidden
	issueH        int // 0 when the Pull failed pane is hidden
	commitsH      int
}

func (m Model) layout() layout {
	l := layout{bodyH: max(0, m.height-bottomLines)}

	longest := 0
	for _, r := range m.repos {
		longest = max(longest, len(r.Name))
	}
	bar, _ := m.filterBar()
	inner := max(longest+1, ansi.StringWidth(bar)) // a leading space before names
	l.leftW = min(inner+2, m.width/3)
	l.rightW = max(0, m.width-l.leftW)

	if st := m.selectedState(); st != nil && len(st.status.Changes) > 0 {
		want := len(st.status.Changes) + 2
		l.changesH = max(3, min(want, l.bodyH/2))
	}
	if issue := pullIssue(m.selectedState()); len(issue) > 0 {
		l.issueH = min(len(issue)+2, l.bodyH-l.changesH-3)
		if l.issueH < 3 {
			l.issueH = 0
		}
	}
	l.commitsH = l.bodyH - l.changesH - l.issueH
	return l
}

func (m Model) View() tea.View {
	v := tea.NewView(m.screen())
	v.AltScreen = true
	v.MouseMode = tea.MouseModeCellMotion
	v.WindowTitle = "gitter · " + filepath.Base(m.root)
	return v
}

func (m Model) screen() string {
	if m.width == 0 || m.height == 0 {
		return ""
	}
	if len(m.repos) == 0 {
		return fmt.Sprintf("No git repositories found below %s\n\nq quit\n", m.root)
	}
	l := m.layout()

	bar, _ := m.filterBar()
	left := pane{
		title:   filepath.Base(m.root),
		toolbar: bar,
		rows:    m.repoRows(),
		empty:   m.listEmpty(),
		focused: m.focus == focusRepos,
	}.render(&m.repoSc, l.leftW, l.bodyH)

	var right []string
	st := m.selectedState()
	r, ok := m.selected()
	if !ok {
		right = append(right, pane{
			title: "Commits",
			empty: "no repository selected",
		}.render(&m.logSc, l.rightW, l.bodyH))
		body := lipgloss.JoinHorizontal(lipgloss.Top, left, lipgloss.JoinVertical(lipgloss.Left, right...))
		return body + "\n" + m.bottomLines()
	}
	if l.changesH > 0 {
		right = append(right, pane{
			title:   fmt.Sprintf("Changes (%d)", len(st.status.Changes)),
			rows:    changeRows(st.status.Changes),
			focused: m.focus == focusChanges,
		}.render(&m.changeSc, l.rightW, l.changesH))
	}
	if l.issueH > 0 {
		var issue []row
		for _, line := range pullIssue(st) {
			issue = append(issue, row{plain: line, styled: styles.failure.Render(line)})
		}
		right = append(right, pane{
			title:    "Pull failed",
			rows:     issue,
			noCursor: true,
		}.render(&scroll{}, l.rightW, l.issueH))
	}
	right = append(right, pane{
		title:   commitsTitle(r, st),
		rows:    commitRows(st.commits),
		empty:   commitsEmpty(st),
		focused: m.focus == focusCommits,
	}.render(&m.logSc, l.rightW, l.commitsH))

	body := lipgloss.JoinHorizontal(lipgloss.Top, left, lipgloss.JoinVertical(lipgloss.Left, right...))
	return body + "\n" + m.bottomLines()
}

// repoRows colours each name by the repository's state: a merge conflict
// inverted on red, a failed pull or an unreadable status in red, changes
// inverted on light blue, not read yet dim, clean in the normal colour.
func (m Model) repoRows() []row {
	v := m.visible()
	rows := make([]row, len(v))
	for i, ri := range v {
		r := m.repos[ri]
		st := m.state[r.Path]
		style := lipgloss.NewStyle()
		switch {
		case !st.statusLoaded:
			style = styles.dim
		case st.statusErr != nil:
			style = styles.bad
		case st.status.Conflicted():
			style = styles.conflict
		case st.pullErr != nil:
			style = styles.bad
		case len(st.status.Changes) > 0:
			style = styles.dirty
		case st.status.Ahead() > 0:
			style = styles.unpushed
		}
		rows[i] = row{
			plain:  " " + r.Name,
			styled: " " + style.Render(r.Name),
		}
	}
	return rows
}

func changeRows(changes []git.Change) []row {
	rows := make([]row, len(changes))
	for i, c := range changes {
		path := c.Path
		if c.Orig != "" {
			path = c.Orig + " → " + c.Path
		}
		var code string
		if c.Untracked() {
			code = styles.untracked.Render("??")
		} else {
			code = styles.staged.Render(string(c.X)) + styles.unstaged.Render(string(c.Y))
		}
		rows[i] = row{
			plain:  string(c.X) + string(c.Y) + " " + path,
			styled: code + " " + path,
		}
	}
	return rows
}

func commitRows(commits []git.Commit) []row {
	rows := make([]row, len(commits))
	for i, c := range commits {
		author := truncate(c.Author, 14)
		refs := ""
		if c.Refs != "" {
			refs = "(" + c.Refs + ") "
		}
		rows[i] = row{
			plain: fmt.Sprintf("%s %s %-14s %s%s", c.Hash, c.Date, author, refs, c.Subject),
			styled: styles.hash.Render(c.Hash) + " " +
				styles.date.Render(c.Date) + " " +
				styles.author.Render(fmt.Sprintf("%-14s", author)) + " " +
				styles.refs.Render(refs) + c.Subject,
		}
	}
	return rows
}

func commitsTitle(r repos.Repo, st *repoState) string {
	title := "Commits · " + r.Name
	if st != nil && st.status.Branch != "" {
		title += " · " + st.status.Branch
	}
	return title
}

func commitsEmpty(st *repoState) string {
	switch {
	case st == nil:
		return ""
	case st.statusErr != nil:
		return st.statusErr.Error()
	case st.commitsErr != nil:
		return st.commitsErr.Error()
	case !st.commitsLoaded:
		return "loading…"
	}
	return "no commits yet"
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return strings.TrimSpace(string(r[:n-1])) + "…"
}
