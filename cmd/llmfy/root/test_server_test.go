package root

import (
	"fmt"
	"net/http"
	"net/http/httptest"
)

func newTestServer(_ interface{}, sitemapMode bool) *httptest.Server {
	var srv *httptest.Server
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if sitemapMode {
			if r.URL.Path == "/sitemap.xml" {
				w.Header().Set("Content-Type", "application/xml")
				_, _ = fmt.Fprintf(w, `<?xml version="1.0" encoding="UTF-8"?>
<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">
  <url><loc>%s/ok</loc></url>
</urlset>`, srv.URL)
				return
			}
			w.WriteHeader(http.StatusNotFound)
			return
		}
		switch r.URL.Path {
		case "/ok":
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte(`<html><head><title>OK</title><meta name="description" content="desc"></head><body><main><h1>Hello</h1><p>World</p></main></body></html>`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})
	srv = httptest.NewServer(h)
	return srv
}
