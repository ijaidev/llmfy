package filter

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
	"sync"

	"github.com/temoto/robotstxt"
)

type Matcher struct {
	patterns []string
	regexps  []*regexp.Regexp
}

func NewMatcher(patterns []string) (*Matcher, error) {
	m := &Matcher{patterns: patterns}
	for _, p := range patterns {
		if strings.HasPrefix(p, "re:") {
			re, err := regexp.Compile(strings.TrimPrefix(p, "re:"))
			if err != nil {
				return nil, fmt.Errorf("invalid regex exclude pattern %q: %w", p, err)
			}
			m.regexps = append(m.regexps, re)
		}
	}
	return m, nil
}

func (m *Matcher) Excluded(rawURL string) bool {
	for _, p := range m.patterns {
		if strings.HasPrefix(p, "re:") {
			continue
		}
		if ok, _ := filepath.Match(p, rawURL); ok {
			return true
		}
	}
	for _, re := range m.regexps {
		if re.MatchString(rawURL) {
			return true
		}
	}
	return false
}

func InScope(u *url.URL, rootHosts map[string]struct{}, includeSubdomains bool) bool {
	host := strings.ToLower(u.Hostname())
	if _, ok := rootHosts[host]; ok {
		return true
	}
	if includeSubdomains {
		for root := range rootHosts {
			if strings.HasSuffix(host, "."+root) {
				return true
			}
		}
	}
	return false
}

func HasNoIndexHeader(h http.Header) bool {
	for _, v := range h.Values("X-Robots-Tag") {
		if strings.Contains(strings.ToLower(v), "noindex") {
			return true
		}
	}
	return false
}

type RobotsChecker struct {
	client Client
	mu     sync.Mutex
	cache  map[string]*robotstxt.RobotsData
}

type Client interface {
	Do(req *http.Request) (*http.Response, error)
}

func NewRobotsChecker(client Client) *RobotsChecker {
	return &RobotsChecker{client: client, cache: map[string]*robotstxt.RobotsData{}}
}

func (r *RobotsChecker) Allowed(ctx context.Context, target *url.URL, userAgent string) (bool, error) {
	base := target.Scheme + "://" + target.Host
	data, err := r.load(ctx, base)
	if err != nil {
		return true, err
	}
	if data == nil {
		return true, nil
	}
	group := data.FindGroup(userAgent)
	return group.Test(target.Path), nil
}

func (r *RobotsChecker) load(ctx context.Context, base string) (*robotstxt.RobotsData, error) {
	r.mu.Lock()
	if d, ok := r.cache[base]; ok {
		r.mu.Unlock()
		return d, nil
	}
	r.mu.Unlock()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/robots.txt", http.NoBody)
	if err != nil {
		return nil, err
	}
	resp, err := r.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() {
		_ = resp.Body.Close()
	}()
	if resp.StatusCode == http.StatusNotFound {
		r.mu.Lock()
		r.cache[base] = nil
		r.mu.Unlock()
		return nil, nil
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("robots status %d for %s", resp.StatusCode, base)
	}
	d, err := robotstxt.FromResponse(resp)
	if err != nil {
		return nil, err
	}
	r.mu.Lock()
	r.cache[base] = d
	r.mu.Unlock()
	return d, nil
}
