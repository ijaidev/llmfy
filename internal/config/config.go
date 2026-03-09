package config

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"time"

	"gopkg.in/yaml.v3"
)

type Config struct {
	Sitemaps        []string      `yaml:"sitemaps"`
	OutDir          string        `yaml:"out_dir"`
	OutPattern      string        `yaml:"out_pattern"`
	OriginOverride  string        `yaml:"origin_override"`
	Workers         int           `yaml:"workers"`
	Timeout         time.Duration `yaml:"timeout"`
	UserAgent       string        `yaml:"user_agent"`
	MaxFailureRate  float64       `yaml:"max_failure_rate"`
	RespectRobots   bool          `yaml:"respect_robots"`
	RespectNoIndex  bool          `yaml:"respect_noindex"`
	IncludeSub      bool          `yaml:"include_subdomains"`
	ExcludePatterns []string      `yaml:"exclude_patterns"`
	RequestDelayMS  int           `yaml:"request_delay_ms"`
	TUI             *bool         `yaml:"tui"`
	ReportPath      string        `yaml:"report_path"`
	DryRun          bool          `yaml:"-"`
	Verbose         bool          `yaml:"-"`
}

func Default() Config {
	return Config{
		OutDir:         "./output",
		Workers:        8,
		Timeout:        15 * time.Second,
		UserAgent:      "llmfy/1.0",
		MaxFailureRate: 0.10,
		RespectRobots:  true,
		RespectNoIndex: true,
		ReportPath:     ".llmfy-report.json",
	}
}

func Load(path string) (Config, error) {
	cfg := Default()
	if path == "" {
		return cfg, nil
	}
	// #nosec G304 -- config path is intentionally user-provided CLI input.
	b, err := os.ReadFile(path)
	if err != nil {
		return Config{}, fmt.Errorf("read config: %w", err)
	}
	if err := yaml.Unmarshal(b, &cfg); err != nil {
		return Config{}, fmt.Errorf("parse config: %w", err)
	}
	if cfg.Timeout == 0 {
		cfg.Timeout = 15 * time.Second
	}
	if cfg.Workers == 0 {
		cfg.Workers = 8
	}
	if cfg.UserAgent == "" {
		cfg.UserAgent = "llmfy/1.0"
	}
	if cfg.MaxFailureRate == 0 {
		cfg.MaxFailureRate = 0.10
	}
	if cfg.OutDir == "" {
		cfg.OutDir = "./output"
	}
	if cfg.ReportPath == "" {
		cfg.ReportPath = ".llmfy-report.json"
	}
	return cfg, nil
}

func (c Config) Validate() error {
	if len(c.Sitemaps) == 0 {
		return errors.New("at least one --sitemap is required")
	}
	if c.OutPattern == "" {
		return errors.New("--out-pattern is required")
	}
	if c.Workers <= 0 {
		return errors.New("--workers must be > 0")
	}
	if c.MaxFailureRate < 0 || c.MaxFailureRate > 1 {
		return errors.New("--max-failure-rate must be between 0 and 1")
	}
	for _, s := range c.Sitemaps {
		u, err := url.Parse(s)
		if err != nil || u.Scheme == "" || u.Host == "" {
			return fmt.Errorf("invalid sitemap URL: %s", s)
		}
	}
	if c.OriginOverride != "" {
		u, err := url.Parse(c.OriginOverride)
		if err != nil || u.Scheme == "" || u.Host == "" {
			return fmt.Errorf("invalid origin override: %s", c.OriginOverride)
		}
	}
	return nil
}
