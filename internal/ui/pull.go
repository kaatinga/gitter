package ui

import (
	"context"
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
)

// Puller fetches and integrates the remote changes of a repository.
type Puller interface {
	Pull(ctx context.Context, dir string) (string, error)
}

// pullTimeout bounds the pull of one repository.
const pullTimeout = 2 * time.Minute

// pullIssueLines is how many lines of git's output the Pull failed panel
// shows at most.
const pullIssueLines = 4

// pullRun counts the outcome of a Pull all while it runs.
type pullRun struct {
	total, done                int
	updated, upToDate          int
	conflicts, failed, skipped int
}

type pullDoneMsg struct {
	path string
	out  string
	err  error
}

// canPull reports whether Pull all may start: nothing else runs.
func (m Model) canPull() bool {
	return m.pull == nil && len(m.running) == 0 && len(m.repos) > 0
}

// startPull pulls every repository whose branch tracks a remote branch.
// Repositories without an upstream, or whose status is unknown, are skipped.
func (m Model) startPull() (Model, tea.Cmd) {
	if !m.canPull() {
		return m, nil
	}
	run := &pullRun{}
	var cmds []tea.Cmd
	p := m.puller
	for _, r := range m.repos {
		st := m.state[r.Path]
		if !st.statusLoaded || st.statusErr != nil || !st.status.HasUpstream() {
			run.skipped++
			continue
		}
		path := r.Path
		cmds = append(cmds, func() tea.Msg {
			ctx, cancel := context.WithTimeout(context.Background(), pullTimeout)
			defer cancel()
			out, err := p.Pull(ctx, path)
			return pullDoneMsg{path: path, out: out, err: err}
		})
	}
	m.notice, m.noticeFailed = "", false
	if len(cmds) == 0 {
		m.notice = fmt.Sprintf("pull all: nothing to pull, %d skipped (no upstream)", run.skipped)
		return m, nil
	}
	run.total = len(cmds)
	m.pull = run
	return m, tea.Batch(cmds...)
}

// finishPull records one repository's pull, reloads it and, after the last
// one, sums up.
func (m Model) finishPull(msg pullDoneMsg) (Model, tea.Cmd) {
	run := m.pull
	if run == nil {
		return m, nil
	}
	run.done++
	switch {
	case msg.err != nil && strings.Contains(msg.out, "CONFLICT"):
		run.conflicts++
	case msg.err != nil:
		run.failed++
	case strings.Contains(msg.out, "Already up to date"):
		run.upToDate++
	default:
		run.updated++
	}

	cmds := []tea.Cmd{m.loadStatus(msg.path)}
	if st := m.state[msg.path]; st != nil {
		st.pullOut, st.pullErr = msg.out, msg.err
		st.commitsLoaded = false
		if r, ok := m.selected(); ok && r.Path == msg.path {
			cmds = append(cmds, m.loadLog(msg.path))
		}
	}

	if run.done == run.total {
		m.pull = nil
		m.notice = run.summary()
		m.noticeFailed = run.conflicts+run.failed > 0
	}
	return m, tea.Batch(cmds...)
}

func (r *pullRun) summary() string {
	parts := []string{
		fmt.Sprintf("%d updated", r.updated),
		fmt.Sprintf("%d up to date", r.upToDate),
	}
	if r.conflicts > 0 {
		parts = append(parts, plural(r.conflicts, "conflict"))
	}
	if r.failed > 0 {
		parts = append(parts, fmt.Sprintf("%d failed", r.failed))
	}
	if r.skipped > 0 {
		parts = append(parts, fmt.Sprintf("%d skipped", r.skipped))
	}
	return "pull all: " + strings.Join(parts, " · ")
}

func plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return fmt.Sprintf("%d %ss", n, word)
}

// pullIssue returns the last lines of a failed pull of st, else nil.
func pullIssue(st *repoState) []string {
	if st == nil || st.pullErr == nil {
		return nil
	}
	var lines []string
	for l := range strings.SplitSeq(st.pullOut, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			lines = append(lines, l)
		}
	}
	if len(lines) == 0 {
		lines = []string{st.pullErr.Error()}
	}
	if len(lines) > pullIssueLines {
		lines = lines[len(lines)-pullIssueLines:]
	}
	return lines
}
