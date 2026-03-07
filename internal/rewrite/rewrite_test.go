package rewrite

import (
	"net/url"
	"testing"
)

func TestOriginRewritePreservesPathQueryFragment(t *testing.T) {
	rw, err := New("http://localhost:3000")
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	src, _ := url.Parse("https://example.com/docs/page?a=1#section")
	got, err := rw.Rewrite(src)
	if err != nil {
		t.Fatalf("Rewrite() error = %v", err)
	}
	if got.String() != "http://localhost:3000/docs/page?a=1#section" {
		t.Fatalf("unexpected rewrite: %s", got.String())
	}
}

func TestInvalidOriginFails(t *testing.T) {
	if _, err := New("://bad"); err == nil {
		t.Fatalf("expected invalid origin error")
	}
}
