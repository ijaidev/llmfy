package events

import "time"

type Level string

const (
	LevelDebug Level = "debug"
	LevelInfo  Level = "info"
	LevelWarn  Level = "warn"
	LevelError Level = "error"
)

type Kind string

const (
	KindLog      Kind = "log"
	KindProgress Kind = "progress"
	KindWarning  Kind = "warning"
	KindFailure  Kind = "failure"
	KindSummary  Kind = "summary"
)

type RunEvent struct {
	Time      time.Time `json:"time"`
	Level     Level     `json:"level"`
	Kind      Kind      `json:"kind"`
	URL       string    `json:"url,omitempty"`
	Message   string    `json:"message"`
	Err       string    `json:"err,omitempty"`
	Processed int       `json:"processed,omitempty"`
	Total     int       `json:"total,omitempty"`
	Written   int       `json:"written,omitempty"`
	Unchanged int       `json:"unchanged,omitempty"`
	Skipped   int       `json:"skipped,omitempty"`
	Failed    int       `json:"failed,omitempty"`
	Warnings  int       `json:"warnings,omitempty"`
}

type RunSummary struct {
	Discovered int `json:"discovered"`
	Processed  int `json:"processed"`
	Written    int `json:"written"`
	Unchanged  int `json:"unchanged"`
	Skipped    int `json:"skipped"`
	Failed     int `json:"failed"`
	Warnings   int `json:"warnings"`
}

type Reporter interface {
	Emit(RunEvent)
	Finalize(RunSummary) error
}
