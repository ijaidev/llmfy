package ui

import (
	"fmt"
	"strings"
	"sync"

	tea "github.com/charmbracelet/bubbletea"

	"llmfy/internal/events"
)

type eventMsg events.RunEvent
type summaryMsg events.RunSummary

type model struct {
	width, height int
	logs          []string
	warnings      []string
	failures      []string
	processed     int
	total         int
	written       int
	unchanged     int
	skipped       int
	failed        int
	warnCount     int
	done          bool
	summary       events.RunSummary
}

func newModel() model {
	return model{
		logs:     []string{},
		warnings: []string{},
		failures: []string{},
	}
}

func (m model) Init() tea.Cmd { return nil }

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch v := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = v.Width
		m.height = v.Height
		return m, nil
	case eventMsg:
		ev := events.RunEvent(v)
		line := fmt.Sprintf("[%s] %s", strings.ToUpper(string(ev.Level)), ev.Message)
		if ev.URL != "" {
			line += " (" + ev.URL + ")"
		}
		switch {
		case ev.Level == events.LevelWarn || ev.Kind == events.KindWarning:
			m.warnings = appendCap(m.warnings, line, 50)
		case ev.Level == events.LevelError || ev.Kind == events.KindFailure:
			m.failures = appendCap(m.failures, line, 50)
		default:
			m.logs = appendCap(m.logs, line, 100)
		}
		if ev.Total > 0 {
			m.total = ev.Total
		}
		if ev.Processed >= 0 {
			m.processed = ev.Processed
		}
		m.written = ev.Written
		m.unchanged = ev.Unchanged
		m.skipped = ev.Skipped
		m.failed = ev.Failed
		m.warnCount = ev.Warnings
		return m, nil
	case summaryMsg:
		m.done = true
		m.summary = events.RunSummary(v)
		return m, tea.Quit
	case tea.KeyMsg:
		if v.String() == "q" || v.String() == "ctrl+c" {
			return m, tea.Quit
		}
	}
	return m, nil
}

func (m model) View() string {
	var b strings.Builder
	b.WriteString("llmfy\n")
	if m.total > 0 {
		pct := float64(m.processed) / float64(m.total) * 100
		b.WriteString(fmt.Sprintf("Progress: %d/%d (%.1f%%)\n", m.processed, m.total, pct))
	} else {
		b.WriteString(fmt.Sprintf("Progress: %d\n", m.processed))
	}
	b.WriteString(fmt.Sprintf("written=%d unchanged=%d skipped=%d failed=%d warnings=%d\n\n", m.written, m.unchanged, m.skipped, m.failed, m.warnCount))

	b.WriteString("Logs:\n")
	for _, l := range tail(m.logs, 8) {
		b.WriteString("  " + l + "\n")
	}
	b.WriteString("\nWarnings:\n")
	for _, l := range tail(m.warnings, 6) {
		b.WriteString("  " + l + "\n")
	}
	b.WriteString("\nFailures:\n")
	for _, l := range tail(m.failures, 6) {
		b.WriteString("  " + l + "\n")
	}
	if m.done {
		b.WriteString("\nDone. Press q to exit.\n")
	}
	return b.String()
}

func appendCap(in []string, item string, capN int) []string {
	in = append(in, item)
	if len(in) > capN {
		return in[len(in)-capN:]
	}
	return in
}

func tail(in []string, n int) []string {
	if len(in) <= n {
		return in
	}
	return in[len(in)-n:]
}

type Reporter struct {
	program *tea.Program
	once    sync.Once
}

func NewReporter() *Reporter {
	m := newModel()
	p := tea.NewProgram(m)
	r := &Reporter{program: p}
	go func() {
		_, _ = p.Run()
	}()
	return r
}

func (r *Reporter) Emit(ev events.RunEvent) {
	r.program.Send(eventMsg(ev))
}

func (r *Reporter) Finalize(sum events.RunSummary) error {
	r.once.Do(func() {
		r.program.Send(summaryMsg(sum))
	})
	return nil
}
