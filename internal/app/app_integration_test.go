package app

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"llmfy/internal/config"
	"llmfy/internal/report"
)

func TestRunWithOriginOverrideNoindexAndFailure(t *testing.T) {
	var sitemapSrv *httptest.Server
	sitemapSrv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/sitemap.xml" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/xml")
		_, _ = fmt.Fprintf(w, `<?xml version="1.0" encoding="UTF-8"?>
<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">
  <url><loc>%s/ok</loc></url>
  <url><loc>%s/noindex</loc></url>
  <url><loc>%s/fail</loc></url>
</urlset>`, sitemapSrv.URL, sitemapSrv.URL, sitemapSrv.URL)
	}))
	defer sitemapSrv.Close()

	localSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/robots.txt":
			_, _ = w.Write([]byte("User-agent: *\nAllow: /\n"))
		case "/ok":
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte(`<html><head><title>Home</title></head><body><main><h1>Welcome</h1><p>Body</p></main></body></html>`))
		case "/noindex":
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte(`<html><head><meta name="robots" content="noindex"><title>NoIndex</title></head><body><main><h1>Hidden</h1></main></body></html>`))
		case "/fail":
			w.WriteHeader(http.StatusInternalServerError)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer localSrv.Close()

	outDir := t.TempDir()
	reportPath := filepath.Join(outDir, "report.json")
	cfg := config.Default()
	cfg.Sitemaps = []string{sitemapSrv.URL + "/sitemap.xml"}
	cfg.OutDir = outDir
	cfg.OutPattern = "/pages/{slug}.md"
	cfg.OriginOverride = localSrv.URL
	cfg.Workers = 2
	cfg.ReportPath = reportPath

	reporter := report.NewMulti(report.NewJSON(reportPath))
	summary, err := Run(context.Background(), cfg, reporter)
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if err := reporter.Finalize(summary); err != nil {
		t.Fatalf("Finalize() error = %v", err)
	}

	if summary.Discovered != 3 {
		t.Fatalf("unexpected discovered=%d", summary.Discovered)
	}
	if summary.Processed != 3 {
		t.Fatalf("unexpected processed=%d", summary.Processed)
	}
	if summary.Written != 1 || summary.Skipped != 1 || summary.Failed != 1 {
		t.Fatalf("unexpected summary: %+v", summary)
	}

	outFile := filepath.Join(outDir, "pages", "ok.md")
	// #nosec G304 -- test reads file path generated within temporary test directory.
	b, err := os.ReadFile(outFile)
	if err != nil {
		t.Fatalf("read output file: %v", err)
	}
	content := string(b)
	if !strings.Contains(content, "source_url: "+sitemapSrv.URL+"/ok") {
		t.Fatalf("missing source_url frontmatter: %s", content)
	}
	if !strings.Contains(content, "url: "+localSrv.URL+"/ok") {
		t.Fatalf("missing rewritten url frontmatter: %s", content)
	}
	if _, err := os.Stat(reportPath); err != nil {
		t.Fatalf("report file missing: %v", err)
	}
}
