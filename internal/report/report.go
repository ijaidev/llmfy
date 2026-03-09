package report

import (
	"encoding/json"
	"fmt"
	"os"
	"sync"
	"time"

	"llmfy/internal/events"
)

type MultiReporter struct {
	reporters []events.Reporter
}

func NewMulti(reporters ...events.Reporter) *MultiReporter {
	return &MultiReporter{reporters: reporters}
}

func (m *MultiReporter) Emit(ev events.RunEvent) {
	for _, r := range m.reporters {
		r.Emit(ev)
	}
}

func (m *MultiReporter) Finalize(sum events.RunSummary) error {
	for _, r := range m.reporters {
		if err := r.Finalize(sum); err != nil {
			return err
		}
	}
	return nil
}

type ConsoleReporter struct {
	verbose bool
	mu      sync.Mutex
}

func NewConsole(verbose bool) *ConsoleReporter {
	return &ConsoleReporter{verbose: verbose}
}

func (c *ConsoleReporter) Emit(ev events.RunEvent) {
	if ev.Level == events.LevelDebug && !c.verbose {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	ts := ev.Time.Format(time.RFC3339)
	if ev.URL != "" {
		fmt.Printf("[%s] %-5s %-8s %s (%s)\n", ts, ev.Level, ev.Kind, ev.Message, ev.URL)
		return
	}
	fmt.Printf("[%s] %-5s %-8s %s\n", ts, ev.Level, ev.Kind, ev.Message)
}

func (c *ConsoleReporter) Finalize(sum events.RunSummary) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	fmt.Println("\nRun Summary")
	fmt.Printf("discovered: %d\n", sum.Discovered)
	fmt.Printf("processed:  %d\n", sum.Processed)
	fmt.Printf("written:    %d\n", sum.Written)
	fmt.Printf("unchanged:  %d\n", sum.Unchanged)
	fmt.Printf("skipped:    %d\n", sum.Skipped)
	fmt.Printf("failed:     %d\n", sum.Failed)
	fmt.Printf("warnings:   %d\n", sum.Warnings)
	return nil
}

type JSONReporter struct {
	path   string
	mu     sync.Mutex
	events []events.RunEvent
}

type jsonReport struct {
	GeneratedAt string            `json:"generated_at"`
	Summary     events.RunSummary `json:"summary"`
	Events      []events.RunEvent `json:"events"`
	Warnings    []events.RunEvent `json:"warnings"`
	Failures    []events.RunEvent `json:"failures"`
}

func NewJSON(path string) *JSONReporter {
	return &JSONReporter{path: path}
}

func (j *JSONReporter) Emit(ev events.RunEvent) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.events = append(j.events, ev)
}

func (j *JSONReporter) Finalize(sum events.RunSummary) error {
	j.mu.Lock()
	defer j.mu.Unlock()
	var warns []events.RunEvent
	var fails []events.RunEvent
	for i := range j.events {
		ev := j.events[i]
		if ev.Level == events.LevelWarn || ev.Kind == events.KindWarning {
			warns = append(warns, ev)
		}
		if ev.Level == events.LevelError || ev.Kind == events.KindFailure {
			fails = append(fails, ev)
		}
	}
	report := jsonReport{
		GeneratedAt: time.Now().UTC().Format(time.RFC3339),
		Summary:     sum,
		Events:      j.events,
		Warnings:    warns,
		Failures:    fails,
	}
	b, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return err
	}
	// #nosec G306 -- report artifact is intentionally readable by CI/users.
	if err := os.WriteFile(j.path, b, 0o644); err != nil {
		return fmt.Errorf("write report file: %w", err)
	}
	return nil
}
