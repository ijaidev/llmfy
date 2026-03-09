package sitemap

import (
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
)

type Client interface {
	Do(req *http.Request) (*http.Response, error)
}

type urlSet struct {
	URLs []struct {
		Loc string `xml:"loc"`
	} `xml:"url"`
}

type sitemapIndex struct {
	Sitemaps []struct {
		Loc string `xml:"loc"`
	} `xml:"sitemap"`
}

func Discover(ctx context.Context, client Client, roots []string) ([]string, error) {
	seenSitemaps := map[string]struct{}{}
	queue := append([]string{}, roots...)
	urls := map[string]struct{}{}

	for len(queue) > 0 {
		sm := queue[0]
		queue = queue[1:]
		if _, ok := seenSitemaps[sm]; ok {
			continue
		}
		seenSitemaps[sm] = struct{}{}

		body, finalURL, err := fetchXML(ctx, client, sm)
		if err != nil {
			return nil, err
		}

		rootName, err := detectRoot(body)
		if err != nil {
			return nil, fmt.Errorf("parse sitemap %s: %w", sm, err)
		}

		switch rootName {
		case "urlset":
			var us urlSet
			if err := xml.Unmarshal(body, &us); err != nil {
				return nil, fmt.Errorf("unmarshal urlset %s: %w", sm, err)
			}
			for _, u := range us.URLs {
				loc := strings.TrimSpace(u.Loc)
				if loc == "" {
					continue
				}
				abs, err := resolveURL(finalURL, loc)
				if err != nil {
					continue
				}
				urls[abs] = struct{}{}
			}
		case "sitemapindex":
			var si sitemapIndex
			if err := xml.Unmarshal(body, &si); err != nil {
				return nil, fmt.Errorf("unmarshal sitemapindex %s: %w", sm, err)
			}
			for _, s := range si.Sitemaps {
				loc := strings.TrimSpace(s.Loc)
				if loc == "" {
					continue
				}
				abs, err := resolveURL(finalURL, loc)
				if err != nil {
					continue
				}
				queue = append(queue, abs)
			}
		default:
			return nil, fmt.Errorf("unsupported sitemap root <%s> in %s", rootName, sm)
		}
	}

	out := make([]string, 0, len(urls))
	for u := range urls {
		out = append(out, u)
	}
	sort.Strings(out)
	return out, nil
}

func fetchXML(ctx context.Context, client Client, sitemapURL string) ([]byte, *url.URL, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, sitemapURL, http.NoBody)
	if err != nil {
		return nil, nil, fmt.Errorf("build sitemap request %s: %w", sitemapURL, err)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, nil, fmt.Errorf("fetch sitemap %s: %w", sitemapURL, err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, nil, fmt.Errorf("fetch sitemap %s: status %d", sitemapURL, resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 10<<20))
	if err != nil {
		return nil, nil, fmt.Errorf("read sitemap %s: %w", sitemapURL, err)
	}
	if len(b) == 0 {
		return nil, nil, fmt.Errorf("empty sitemap %s", sitemapURL)
	}
	return b, resp.Request.URL, nil
}

func detectRoot(data []byte) (string, error) {
	d := xml.NewDecoder(strings.NewReader(string(data)))
	for {
		tok, err := d.Token()
		if err != nil {
			return "", err
		}
		if se, ok := tok.(xml.StartElement); ok {
			return strings.ToLower(se.Name.Local), nil
		}
	}
}

func resolveURL(base *url.URL, loc string) (string, error) {
	u, err := url.Parse(loc)
	if err != nil {
		return "", err
	}
	if base != nil {
		u = base.ResolveReference(u)
	}
	if u.Scheme == "" || u.Host == "" {
		return "", fmt.Errorf("invalid URL: %s", loc)
	}
	return u.String(), nil
}
