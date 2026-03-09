package root

import (
	"context"
	"fmt"
	"os"

	"github.com/spf13/cobra"
	"golang.org/x/term"

	"llmfy/internal/app"
	"llmfy/internal/config"
	"llmfy/internal/events"
	"llmfy/internal/report"
	"llmfy/internal/ui"
)

func Execute(ctx context.Context) error {
	return newRootCmd().ExecuteContext(ctx)
}

func newRootCmd() *cobra.Command {
	cfg := config.Default()
	var cfgPath string
	var noTUI bool

	cmd := &cobra.Command{
		Use:   "llmfy",
		Short: "Convert sitemap website pages into LLM-friendly markdown files",
		RunE: func(cmd *cobra.Command, _ []string) error {
			loaded, err := config.Load(cfgPath)
			if err != nil {
				return err
			}
			merged := loaded
			applyFlagOverrides(cmd, &merged, noTUI)
			cfg = merged
			if err := cfg.Validate(); err != nil {
				return err
			}

			useTUI := shouldUseTUI(cfg, noTUI)
			reporters := make([]events.Reporter, 0, 3)
			if useTUI {
				reporters = append(reporters, ui.NewReporter())
			} else {
				reporters = append(reporters, report.NewConsole(cfg.Verbose))
			}
			reporters = append(reporters, report.NewJSON(cfg.ReportPath))
			multi := report.NewMulti(reporters...)

			summary, runErr := app.Run(cmd.Context(), cfg, multi)
			finalErr := multi.Finalize(summary)
			if runErr != nil {
				return runErr
			}
			if finalErr != nil {
				return finalErr
			}
			if failureRateExceeded(summary, cfg.MaxFailureRate) {
				failureRate := float64(summary.Failed) / float64(summary.Processed)
				return fmt.Errorf("failure rate %.2f exceeded threshold %.2f", failureRate, cfg.MaxFailureRate)
			}
			return nil
		},
	}

	cmd.Flags().StringSliceVar(&cfg.Sitemaps, "sitemap", nil, "Sitemap URL (repeatable)")
	cmd.Flags().StringVar(&cfg.OutPattern, "out-pattern", cfg.OutPattern, "Output path pattern, e.g. /app/{slug}.md")
	cmd.Flags().StringVar(&cfg.OutDir, "out-dir", cfg.OutDir, "Output base directory")
	cmd.Flags().StringVar(&cfgPath, "config", "", "Path to YAML config")
	cmd.Flags().StringVar(&cfg.OriginOverride, "origin", "", "Rewrite sitemap URL origin (scheme+host+port)")
	cmd.Flags().IntVar(&cfg.Workers, "workers", cfg.Workers, "Concurrent workers")
	cmd.Flags().DurationVar(&cfg.Timeout, "timeout", cfg.Timeout, "Request timeout")
	cmd.Flags().StringVar(&cfg.UserAgent, "user-agent", cfg.UserAgent, "HTTP User-Agent")
	cmd.Flags().Float64Var(&cfg.MaxFailureRate, "max-failure-rate", cfg.MaxFailureRate, "Failure rate threshold 0..1")
	cmd.Flags().BoolVar(&cfg.RespectRobots, "respect-robots", cfg.RespectRobots, "Respect robots.txt")
	cmd.Flags().BoolVar(&cfg.RespectNoIndex, "respect-noindex", cfg.RespectNoIndex, "Respect noindex tags")
	cmd.Flags().BoolVar(&cfg.DryRun, "dry-run", false, "Plan output without writing files")
	cmd.Flags().BoolVar(&cfg.Verbose, "verbose", false, "Verbose logs")
	cmd.Flags().BoolVar(&noTUI, "no-tui", false, "Disable interactive TUI")
	cmd.Flags().StringVar(&cfg.ReportPath, "report", cfg.ReportPath, "JSON report output path")
	cmd.Flags().StringSliceVar(&cfg.ExcludePatterns, "exclude", nil, "Exclude URL pattern (glob or re:<regex>)")
	cmd.Flags().IntVar(&cfg.RequestDelayMS, "request-delay-ms", 0, "Delay before each request in milliseconds")
	cmd.Flags().BoolVar(&cfg.IncludeSub, "include-subdomains", false, "Include subdomains in scope")

	return cmd
}

func applyFlagOverrides(cmd *cobra.Command, cfg *config.Config, noTUI bool) {
	sitemaps, _ := cmd.Flags().GetStringSlice("sitemap")
	if cmd.Flags().Changed("sitemap") || len(sitemaps) > 0 {
		cfg.Sitemaps = sitemaps
	}
	if cmd.Flags().Changed("out-pattern") {
		cfg.OutPattern, _ = cmd.Flags().GetString("out-pattern")
	}
	if cmd.Flags().Changed("out-dir") {
		cfg.OutDir, _ = cmd.Flags().GetString("out-dir")
	}
	if cmd.Flags().Changed("origin") {
		cfg.OriginOverride, _ = cmd.Flags().GetString("origin")
	}
	if cmd.Flags().Changed("workers") {
		cfg.Workers, _ = cmd.Flags().GetInt("workers")
	}
	if cmd.Flags().Changed("timeout") {
		cfg.Timeout, _ = cmd.Flags().GetDuration("timeout")
	}
	if cmd.Flags().Changed("user-agent") {
		cfg.UserAgent, _ = cmd.Flags().GetString("user-agent")
	}
	if cmd.Flags().Changed("max-failure-rate") {
		cfg.MaxFailureRate, _ = cmd.Flags().GetFloat64("max-failure-rate")
	}
	if cmd.Flags().Changed("respect-robots") {
		cfg.RespectRobots, _ = cmd.Flags().GetBool("respect-robots")
	}
	if cmd.Flags().Changed("respect-noindex") {
		cfg.RespectNoIndex, _ = cmd.Flags().GetBool("respect-noindex")
	}
	if cmd.Flags().Changed("dry-run") {
		cfg.DryRun, _ = cmd.Flags().GetBool("dry-run")
	}
	if cmd.Flags().Changed("verbose") {
		cfg.Verbose, _ = cmd.Flags().GetBool("verbose")
	}
	if cmd.Flags().Changed("report") {
		cfg.ReportPath, _ = cmd.Flags().GetString("report")
	}
	if cmd.Flags().Changed("exclude") {
		cfg.ExcludePatterns, _ = cmd.Flags().GetStringSlice("exclude")
	}
	if cmd.Flags().Changed("request-delay-ms") {
		cfg.RequestDelayMS, _ = cmd.Flags().GetInt("request-delay-ms")
	}
	if cmd.Flags().Changed("include-subdomains") {
		cfg.IncludeSub, _ = cmd.Flags().GetBool("include-subdomains")
	}
	if noTUI {
		v := false
		cfg.TUI = &v
	}
}

func shouldUseTUI(cfg config.Config, noTUI bool) bool {
	if noTUI {
		return false
	}
	if cfg.TUI != nil {
		return *cfg.TUI
	}
	if os.Getenv("CI") != "" {
		return false
	}
	return term.IsTerminal(int(os.Stdout.Fd()))
}

func failureRateExceeded(summary events.RunSummary, threshold float64) bool {
	if summary.Processed == 0 {
		return false
	}
	return float64(summary.Failed)/float64(summary.Processed) > threshold
}
