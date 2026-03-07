package app

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"time"

	"gopkg.in/yaml.v3"

	"llmfy/internal/config"
	"llmfy/internal/convert"
	"llmfy/internal/events"
	"llmfy/internal/extract"
	"llmfy/internal/fetch"
	"llmfy/internal/filter"
	"llmfy/internal/output"
	"llmfy/internal/rewrite"
	"llmfy/internal/sitemap"
	"llmfy/internal/types"
)

type processedResult struct {
	Doc    *types.PageDocument
	Task   types.PageTask
	Skip   bool
	Reason string
	Err    error
}

func Run(ctx context.Context, cfg config.Config, reporter events.Reporter) (events.RunSummary, error) {
	summary := events.RunSummary{}
	fetcher := fetch.New(cfg.Timeout, cfg.UserAgent)

	sourceURLs, err := sitemap.Discover(ctx, fetcher.HTTPClient(), cfg.Sitemaps)
	if err != nil {
		return summary, err
	}
	summary.Discovered = len(sourceURLs)
	emit(reporter, events.LevelInfo, events.KindLog, "", fmt.Sprintf("discovered %d URLs", len(sourceURLs)), "", summary, 0)

	rewriter, err := rewrite.New(cfg.OriginOverride)
	if err != nil {
		return summary, err
	}
	matcher, err := filter.NewMatcher(cfg.ExcludePatterns)
	if err != nil {
		return summary, err
	}
	rootHosts, err := determineRootHosts(cfg.Sitemaps, rewriter)
	if err != nil {
		return summary, err
	}

	tasks := make([]types.PageTask, 0, len(sourceURLs))
	for _, raw := range sourceURLs {
		src, err := url.Parse(raw)
		if err != nil {
			summary.Skipped++
			summary.Warnings++
			emit(reporter, events.LevelWarn, events.KindWarning, raw, "skip invalid URL", err.Error(), summary, 0)
			continue
		}
		eff, err := rewriter.Rewrite(src)
		if err != nil {
			summary.Skipped++
			summary.Warnings++
			emit(reporter, events.LevelWarn, events.KindWarning, raw, "skip URL rewrite error", err.Error(), summary, 0)
			continue
		}
		if !filter.InScope(eff, rootHosts, cfg.IncludeSub) {
			summary.Skipped++
			emit(reporter, events.LevelInfo, events.KindLog, raw, "skip out-of-scope URL", "", summary, 0)
			continue
		}
		if matcher.Excluded(eff.String()) {
			summary.Skipped++
			emit(reporter, events.LevelInfo, events.KindLog, raw, "skip excluded URL", "", summary, 0)
			continue
		}
		tasks = append(tasks, types.PageTask{SourceURL: src, EffectiveURL: eff})
	}

	total := len(tasks)
	if total == 0 {
		emit(reporter, events.LevelWarn, events.KindWarning, "", "no URLs left after filtering", "", summary, 0)
		return summary, nil
	}

	jobs := make(chan types.PageTask)
	results := make(chan processedResult)
	wg := sync.WaitGroup{}

	robots := filter.NewRobotsChecker(fetcher.HTTPClient())
	converter := convert.New()

	for i := 0; i < cfg.Workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for task := range jobs {
				res := processTask(ctx, cfg, task, fetcher, robots, converter)
				results <- res
			}
		}()
	}

	go func() {
		for _, t := range tasks {
			jobs <- t
		}
		close(jobs)
		wg.Wait()
		close(results)
	}()

	usedPaths := map[string]string{}
	for res := range results {
		summary.Processed++
		if res.Err != nil {
			summary.Failed++
			emit(reporter, events.LevelError, events.KindFailure, res.Task.EffectiveURL.String(), "page processing failed", res.Err.Error(), summary, total)
			emit(reporter, events.LevelInfo, events.KindProgress, "", "progress", "", summary, total)
			continue
		}
		if res.Skip {
			summary.Skipped++
			summary.Warnings++
			emit(reporter, events.LevelWarn, events.KindWarning, res.Task.EffectiveURL.String(), "page skipped", res.Reason, summary, total)
			emit(reporter, events.LevelInfo, events.KindProgress, "", "progress", "", summary, total)
			continue
		}

		relPath, slug, err := output.ResolvePath(cfg.OutPattern, res.Doc.Task.EffectiveURL.Hostname(), res.Doc.Task.EffectiveURL.Path)
		if err != nil {
			summary.Failed++
			emit(reporter, events.LevelError, events.KindFailure, res.Task.EffectiveURL.String(), "failed to resolve output path", err.Error(), summary, total)
			emit(reporter, events.LevelInfo, events.KindProgress, "", "progress", "", summary, total)
			continue
		}
		relPath = output.EnsureUniquePath(relPath, res.Doc.Task.SourceURL.String(), usedPaths)

		content, err := buildContent(*res.Doc, slug)
		if err != nil {
			summary.Failed++
			emit(reporter, events.LevelError, events.KindFailure, res.Task.EffectiveURL.String(), "failed to build frontmatter", err.Error(), summary, total)
			emit(reporter, events.LevelInfo, events.KindProgress, "", "progress", "", summary, total)
			continue
		}

		written, unchanged, fullPath, err := output.WriteIfChanged(cfg.OutDir, relPath, content, cfg.DryRun)
		if err != nil {
			summary.Failed++
			emit(reporter, events.LevelError, events.KindFailure, res.Task.EffectiveURL.String(), "failed to write output", err.Error(), summary, total)
			emit(reporter, events.LevelInfo, events.KindProgress, "", "progress", "", summary, total)
			continue
		}
		if written {
			summary.Written++
			emit(reporter, events.LevelInfo, events.KindLog, res.Task.EffectiveURL.String(), "wrote "+fullPath, "", summary, total)
		} else if unchanged {
			summary.Unchanged++
			emit(reporter, events.LevelDebug, events.KindLog, res.Task.EffectiveURL.String(), "unchanged "+fullPath, "", summary, total)
		} else {
			emit(reporter, events.LevelInfo, events.KindLog, res.Task.EffectiveURL.String(), "dry-run would write "+fullPath, "", summary, total)
		}
		emit(reporter, events.LevelInfo, events.KindProgress, "", "progress", "", summary, total)
	}

	return summary, nil
}

func processTask(
	ctx context.Context,
	cfg config.Config,
	task types.PageTask,
	fetcher *fetch.Client,
	robots *filter.RobotsChecker,
	converter *convert.Converter,
) processedResult {
	if cfg.RequestDelayMS > 0 {
		time.Sleep(time.Duration(cfg.RequestDelayMS) * time.Millisecond)
	}
	if cfg.RespectRobots {
		allowed, err := robots.Allowed(ctx, task.EffectiveURL, cfg.UserAgent)
		if err != nil {
			return processedResult{Task: task, Skip: true, Reason: "robots check error: " + err.Error()}
		}
		if !allowed {
			return processedResult{Task: task, Skip: true, Reason: "disallowed by robots.txt"}
		}
	}

	resp, err := fetcher.Get(ctx, task.EffectiveURL.String())
	if err != nil {
		return processedResult{Task: task, Err: err}
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 400 {
		return processedResult{Task: task, Err: fmt.Errorf("status code %d", resp.StatusCode)}
	}
	if cfg.RespectNoIndex && filter.HasNoIndexHeader(resp.Header) {
		return processedResult{Task: task, Skip: true, Reason: "x-robots-tag noindex"}
	}
	ct := strings.ToLower(resp.Header.Get("Content-Type"))
	if ct != "" && !strings.Contains(ct, "text/html") && !strings.Contains(ct, "application/xhtml") {
		return processedResult{Task: task, Skip: true, Reason: "non-html content"}
	}
	doc, err := extract.FromHTML(resp.Body, task.EffectiveURL.String())
	if err != nil {
		return processedResult{Task: task, Err: err}
	}
	if cfg.RespectNoIndex && doc.NoIndex {
		return processedResult{Task: task, Skip: true, Reason: "meta robots noindex"}
	}
	markdown, err := converter.ToMarkdown(doc.ContentHTML)
	if err != nil {
		return processedResult{Task: task, Err: err}
	}

	pageDoc := &types.PageDocument{
		Task:        task,
		StatusCode:  resp.StatusCode,
		FetchedAt:   time.Now().UTC(),
		Title:       doc.Title,
		Description: doc.Description,
		Canonical:   doc.Canonical,
		Markdown:    markdown,
		SHA256:      output.SHA256Hex(markdown),
	}
	return processedResult{Task: task, Doc: pageDoc}
}

func emit(reporter events.Reporter, level events.Level, kind events.Kind, rawURL, msg, errMsg string, sum events.RunSummary, total int) {
	reporter.Emit(events.RunEvent{
		Time:      time.Now().UTC(),
		Level:     level,
		Kind:      kind,
		URL:       rawURL,
		Message:   msg,
		Err:       errMsg,
		Processed: sum.Processed,
		Total:     total,
		Written:   sum.Written,
		Unchanged: sum.Unchanged,
		Skipped:   sum.Skipped,
		Failed:    sum.Failed,
		Warnings:  sum.Warnings,
	})
}

func determineRootHosts(sitemaps []string, rewriter rewrite.URLRewriter) (map[string]struct{}, error) {
	out := map[string]struct{}{}
	for _, raw := range sitemaps {
		u, err := url.Parse(raw)
		if err != nil {
			return nil, err
		}
		eff, err := rewriter.Rewrite(u)
		if err != nil {
			return nil, err
		}
		host := strings.ToLower(eff.Hostname())
		if host != "" {
			out[host] = struct{}{}
		}
	}
	return out, nil
}

func buildContent(doc types.PageDocument, slug string) (string, error) {
	type frontmatter struct {
		URL         string `yaml:"url"`
		SourceURL   string `yaml:"source_url"`
		Host        string `yaml:"host"`
		Path        string `yaml:"path"`
		Slug        string `yaml:"slug"`
		Title       string `yaml:"title,omitempty"`
		Description string `yaml:"description,omitempty"`
		Canonical   string `yaml:"canonical_url,omitempty"`
		FetchedAt   string `yaml:"fetched_at"`
		StatusCode  int    `yaml:"status_code"`
		ContentSHA  string `yaml:"content_sha256"`
	}
	fm := frontmatter{
		URL:         doc.Task.EffectiveURL.String(),
		SourceURL:   doc.Task.SourceURL.String(),
		Host:        doc.Task.EffectiveURL.Hostname(),
		Path:        doc.Task.EffectiveURL.Path,
		Slug:        slug,
		Title:       doc.Title,
		Description: doc.Description,
		Canonical:   doc.Canonical,
		FetchedAt:   doc.FetchedAt.Format(time.RFC3339),
		StatusCode:  doc.StatusCode,
		ContentSHA:  doc.SHA256,
	}
	b, err := yaml.Marshal(fm)
	if err != nil {
		return "", err
	}
	return "---\n" + string(b) + "---\n\n" + doc.Markdown, nil
}
