# llmfy

`llmfy` is an open-source Go CLI that converts sitemap pages into LLM-friendly Markdown files.

It can rewrite sitemap page origins to a local server (`--origin`) so you can parse production URL structures while crawling local content.

## Features

- Cobra CLI with YAML config support
- Bubble Tea TUI for progress, logs, warnings, and failures
- XML sitemap support: `urlset` + recursive `sitemapindex`
- Optional origin override (`--origin`) preserving path/query/fragment
- Same-host scope defaults with optional subdomain support
- Main-content extraction + HTML to Markdown conversion
- YAML frontmatter output (`url`, `source_url`, `title`, `status_code`, etc.)
- Output path templating: `{slug}`, `{path}`, `{host}`
- Collision-safe writes with deterministic hash suffixes
- Changed-only writes for cleaner diffs
- JSON run report artifact

## Install

```bash
go build -o llmfy ./cmd/llmfy
```

## Quickstart

```bash
./llmfy \
  --sitemap https://docs.example.com/sitemap.xml \
  --out-pattern /pages/{slug}.md \
  --out-dir ./output
```

Local origin override (crawl local server content using sitemap URLs):

```bash
./llmfy \
  --sitemap https://docs.example.com/sitemap.xml \
  --origin http://localhost:3000 \
  --out-pattern /app/{slug}.md \
  --out-dir ./output
```

## Flags

- `--sitemap` (repeatable)
- `--out-pattern`
- `--out-dir` (default `./output`)
- `--config`
- `--origin`
- `--workers` (default `8`)
- `--timeout` (default `15s`)
- `--user-agent` (default `llmfy/1.0`)
- `--max-failure-rate` (default `0.10`)
- `--respect-robots` (default `true`)
- `--respect-noindex` (default `true`)
- `--dry-run`
- `--verbose`
- `--no-tui`
- `--report` (default `.llmfy-report.json`)
- `--exclude` (glob or `re:<regex>`)
- `--request-delay-ms`
- `--include-subdomains`

## Config

See [`llmfy.yaml.example`](./llmfy.yaml.example).

Flags override config values.

## Output Format

Each output file contains YAML frontmatter + Markdown body:

```yaml
---
url: http://localhost:3000/docs/getting-started
source_url: https://docs.example.com/docs/getting-started
host: localhost
path: /docs/getting-started
slug: getting-started
title: Getting Started
description: Quick setup guide
canonical_url: https://docs.example.com/docs/getting-started
fetched_at: 2026-03-07T12:00:00Z
status_code: 200
content_sha256: <sha256>
---
```

## Testing

```bash
go test ./...
```

## License

MIT
