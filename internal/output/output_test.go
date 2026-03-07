package output

import (
	"testing"
)

func TestResolvePath(t *testing.T) {
	rel, slug, err := ResolvePath("/app/{slug}.md", "docs.example.com", "/guides/getting-started")
	if err != nil {
		t.Fatalf("ResolvePath() error = %v", err)
	}
	if rel != "app/getting-started.md" {
		t.Fatalf("unexpected path: %s", rel)
	}
	if slug != "getting-started" {
		t.Fatalf("unexpected slug: %s", slug)
	}
}

func TestEnsureUniquePathCollision(t *testing.T) {
	used := map[string]string{}
	first := EnsureUniquePath("app/index.md", "https://a.test/", used)
	second := EnsureUniquePath("app/index.md", "https://b.test/", used)
	if first != "app/index.md" {
		t.Fatalf("unexpected first path: %s", first)
	}
	if second == "app/index.md" {
		t.Fatalf("expected collision suffix, got %s", second)
	}
	third := EnsureUniquePath("app/index.md", "https://b.test/", used)
	if third != second {
		t.Fatalf("expected deterministic collision path, got %s != %s", third, second)
	}
}
