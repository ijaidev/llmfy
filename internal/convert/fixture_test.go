package convert

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"llmfy/internal/extract"
)

func TestFixtureMarkdownPreservesStructuredContent(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		htmlRel string
		pageURL string
		want    []string
	}{
		{
			name:    "getting started keeps lists code and quote",
			htmlRel: "docs/getting-started.html",
			pageURL: "http://127.0.0.1:4173/docs/getting-started.html",
			want: []string{
				"1. Install dependencies",
				"- Go 1.25+",
				"- Bun runtime",
				"```bash",
				"--sitemap http://127.0.0.1:4173/sitemap.xml",
				"> Focus on clean source HTML before conversion.",
			},
		},
		{
			name:    "advanced layouts keeps table structure",
			htmlRel: "docs/advanced-layouts.html",
			pageURL: "http://127.0.0.1:4173/docs/advanced-layouts.html",
			want: []string{
				"| Version | Date | Highlights |",
				"| v1.0 | Jan 10, 2026 | Initial feature set |",
				"| v1.1 | Feb 21, 2026 | Better extraction heuristics |",
				"See changelog for details.",
				"**Warning:** Conversion quality depends on semantic HTML.",
			},
		},
		{
			name:    "post one keeps metadata and footnotes",
			htmlRel: "blog/post-1.html",
			pageURL: "http://127.0.0.1:4173/blog/post-1.html",
			want: []string{
				"Published February 18, 2026 by [Fixture Labs](http://127.0.0.1:4173/about.html)",
				"## Footnotes",
				"Tests should include note references.[^1]",
				"[^1]: Example footnote text.",
			},
		},
		{
			name:    "post two keeps iframe code and table",
			htmlRel: "blog/post-2.html",
			pageURL: "http://127.0.0.1:4173/blog/post-2.html",
			want: []string{
				"[Embedded iframe: Demo frame]",
				"```json",
				`"quality": "high"`,
				"| URL | Status |",
				"| /blog/post-1.html | Published |",
			},
		},
		{
			name:    "accessibility keeps a readable form summary",
			htmlRel: "guides/accessibility.html",
			pageURL: "http://127.0.0.1:4173/guides/accessibility.html",
			want: []string{
				"### Form",
				"Action: /search",
				"Method: GET",
				"- Search docs: search input",
				"- Content type: radio options Docs | Blog",
				"- Exact phrase: checkbox",
				"- Search",
			},
		},
		{
			name:    "performance keeps media placeholders",
			htmlRel: "guides/performance.html",
			pageURL: "http://127.0.0.1:4173/guides/performance.html",
			want: []string{
				"![Latency chart](http://127.0.0.1:4173/assets/perf.png)",
				"Benchmark target: 76% completion under 2 minutes.",
				"[Audio: http://127.0.0.1:4173/assets/chime.mp3]",
			},
		},
		{
			name:    "about keeps definition lists",
			htmlRel: "about.html",
			pageURL: "http://127.0.0.1:4173/about.html",
			want: []string{
				"Fixture",
				": A repeatable test input.",
				"Parseability",
				": How cleanly content can be transformed.",
			},
		},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			md := renderFixtureMarkdown(t, tc.htmlRel, tc.pageURL)
			for _, want := range tc.want {
				if !strings.Contains(md, want) {
					t.Fatalf("markdown missing %q\n\n%s", want, md)
				}
			}
		})
	}
}

func renderFixtureMarkdown(t *testing.T, htmlRel, pageURL string) string {
	t.Helper()

	_, thisFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("failed to locate test file path")
	}

	htmlPath := filepath.Join(filepath.Dir(thisFile), "..", "..", "test_projects", "test", filepath.FromSlash(htmlRel))
	b, err := os.ReadFile(htmlPath)
	if err != nil {
		t.Fatalf("read fixture %s: %v", htmlPath, err)
	}

	doc, err := extract.FromHTML(b, pageURL)
	if err != nil {
		t.Fatalf("extract fixture %s: %v", htmlPath, err)
	}

	md, err := New().ToMarkdown(doc.ContentHTML)
	if err != nil {
		t.Fatalf("convert fixture %s: %v", htmlPath, err)
	}
	return md
}
