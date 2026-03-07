package root

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/spf13/cobra"

	"llmfy/internal/config"
	"llmfy/internal/events"
)

func TestApplyFlagOverridesFlagsWin(t *testing.T) {
	cfg := config.Default()
	cfg.OutPattern = "/from-config/{slug}.md"
	cfg.Workers = 2

	cmd := &cobra.Command{Use: "test"}
	cmd.Flags().StringSlice("sitemap", nil, "")
	cmd.Flags().String("out-pattern", "", "")
	cmd.Flags().Int("workers", 0, "")

	if err := cmd.Flags().Set("sitemap", "https://site.test/sitemap.xml"); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Flags().Set("out-pattern", "/from-flag/{slug}.md"); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Flags().Set("workers", "8"); err != nil {
		t.Fatal(err)
	}

	applyFlagOverrides(cmd, &cfg, false)
	if cfg.Workers != 8 {
		t.Fatalf("workers override failed: %d", cfg.Workers)
	}
	if cfg.OutPattern != "/from-flag/{slug}.md" {
		t.Fatalf("out-pattern override failed: %s", cfg.OutPattern)
	}
	if len(cfg.Sitemaps) != 1 || cfg.Sitemaps[0] != "https://site.test/sitemap.xml" {
		t.Fatalf("sitemap override failed: %#v", cfg.Sitemaps)
	}
}

func TestFailureRateExceededBoundaries(t *testing.T) {
	s := events.RunSummary{Processed: 10, Failed: 1}
	if failureRateExceeded(s, 0.10) {
		t.Fatalf("1/10 should not exceed 0.10 threshold")
	}
	s2 := events.RunSummary{Processed: 10, Failed: 2}
	if !failureRateExceeded(s2, 0.10) {
		t.Fatalf("2/10 should exceed 0.10 threshold")
	}
}

func TestRootCommandNoTUIWritesReport(t *testing.T) {
	prod := newTestServer(t, true)
	defer prod.Close()
	local := newTestServer(t, false)
	defer local.Close()

	outDir := t.TempDir()
	reportPath := filepath.Join(outDir, "report.json")

	cmd := newRootCmd()
	cmd.SetArgs([]string{
		"--sitemap", prod.URL + "/sitemap.xml",
		"--origin", local.URL,
		"--out-pattern", "/app/{slug}.md",
		"--out-dir", outDir,
		"--report", reportPath,
		"--no-tui",
		"--respect-robots=false",
		"--timeout", (2 * time.Second).String(),
	})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("root command failed: %v", err)
	}
	if _, err := os.Stat(reportPath); err != nil {
		t.Fatalf("report not written: %v", err)
	}
	if _, err := os.Stat(filepath.Join(outDir, "app", "ok.md")); err != nil {
		t.Fatalf("expected output file missing: %v", err)
	}
}
