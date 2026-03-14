package convert

import (
	"strings"
	"testing"
)

func TestUnsupportedHTMLFallsBackToReadablePreservation(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		html string
		want []string
	}{
		{
			name: "svg and canvas become readable placeholders",
			html: `<!doctype html><html><body><main><article>
<h1>Graphics</h1>
<svg role="img" aria-label="Revenue chart"><title>Revenue chart</title><desc>Quarterly revenue trend</desc><text>Q1</text></svg>
<canvas aria-label="Conversion funnel"></canvas>
</article></main></body></html>`,
			want: []string{
				"# Graphics",
				"[SVG: Revenue chart]",
				"Quarterly revenue trend",
				"[Canvas: Conversion funnel]",
			},
		},
		{
			name: "math markup is preserved as raw html when unsupported",
			html: `<!doctype html><html><body><main><article>
<h1>Math</h1>
<math display="block"><mrow><mi>E</mi><mo>=</mo><mi>m</mi><msup><mi>c</mi><mn>2</mn></msup></mrow></math>
</article></main></body></html>`,
			want: []string{
				"# Math",
				"```html",
				"<math display=\"block\">",
				"</math>",
			},
		},
		{
			name: "custom elements are preserved as raw html blocks when no semantic handler exists",
			html: `<!doctype html><html><body><main><article>
<h1>Widgets</h1>
<chart-widget data-type="bar" data-endpoint="/metrics/revenue"></chart-widget>
</article></main></body></html>`,
			want: []string{
				"# Widgets",
				"```html",
				"<chart-widget data-type=\"bar\" data-endpoint=\"/metrics/revenue\"></chart-widget>",
			},
		},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			md, err := renderMarkdown(tc.html)
			if err != nil {
				t.Fatalf("renderMarkdown() error = %v", err)
			}
			for _, want := range tc.want {
				if !strings.Contains(md, want) {
					t.Fatalf("markdown missing %q\n\n%s", want, md)
				}
			}
		})
	}
}
