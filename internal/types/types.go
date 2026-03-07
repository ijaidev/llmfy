package types

import (
	"net/url"
	"time"
)

type PageTask struct {
	SourceURL    *url.URL
	EffectiveURL *url.URL
}

type PageDocument struct {
	Task        PageTask
	StatusCode  int
	FetchedAt   time.Time
	Title       string
	Description string
	Canonical   string
	Markdown    string
	SHA256      string
}
