package extract

import (
	"bytes"
	"fmt"
	"net/url"
	"sort"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"golang.org/x/net/html"
)

type Document struct {
	Title       string
	Description string
	Canonical   string
	ContentHTML string
	NoIndex     bool
}

func FromHTML(html []byte, pageURL string) (Document, error) {
	var doc Document

	u, err := url.Parse(pageURL)
	if err != nil {
		return doc, err
	}

	gq, err := goquery.NewDocumentFromReader(bytes.NewReader(html))
	if err != nil {
		return doc, err
	}

	if content, ok := gq.Find("meta[name='description']").Attr("content"); ok {
		doc.Description = strings.TrimSpace(content)
	}
	if href, ok := gq.Find("link[rel='canonical']").Attr("href"); ok {
		doc.Canonical = strings.TrimSpace(href)
	}
	if robots, ok := gq.Find("meta[name='robots']").Attr("content"); ok {
		if strings.Contains(strings.ToLower(robots), "noindex") {
			doc.NoIndex = true
		}
	}

	root := selectContentRoot(gq)
	contentHTML, err := serializeContent(root, u.String())
	if err != nil {
		return doc, err
	}
	doc.ContentHTML = contentHTML
	doc.Title = selectTitle(gq, root)
	if doc.Description == "" {
		doc.Description = summarizeText(root.Text(), 240)
	}
	if doc.Title == "" {
		doc.Title = strings.TrimSpace(gq.Find("title").First().Text())
	}
	return doc, nil
}

type scoredSelection struct {
	score int
	size  int
	order int
	node  *goquery.Selection
}

func selectContentRoot(doc *goquery.Document) *goquery.Selection {
	candidates := make([]scoredSelection, 0, 32)
	seen := map[*html.Node]struct{}{}
	selectors := []string{
		"main article",
		"main section",
		"article",
		"main",
		"[role='main']",
		"#content",
		"#main",
		".content",
		".main-content",
		".post-content",
		"body",
	}

	order := 0
	for _, selector := range selectors {
		doc.Find(selector).Each(func(_ int, sel *goquery.Selection) {
			if sel.Length() == 0 || len(sel.Nodes) == 0 {
				return
			}
			node := sel.Nodes[0]
			if _, ok := seen[node]; ok {
				return
			}
			seen[node] = struct{}{}

			score, size := scoreSelection(sel)
			if score <= 0 {
				return
			}
			candidates = append(candidates, scoredSelection{
				score: score,
				size:  size,
				order: order,
				node:  sel,
			})
			order++
		})
	}

	if len(candidates) == 0 {
		return doc.Find("body").First()
	}

	sort.SliceStable(candidates, func(i, j int) bool {
		if candidates[i].score != candidates[j].score {
			return candidates[i].score > candidates[j].score
		}
		if candidates[i].size != candidates[j].size {
			return candidates[i].size < candidates[j].size
		}
		return candidates[i].order < candidates[j].order
	})
	return candidates[0].node
}

func scoreSelection(sel *goquery.Selection) (int, int) {
	text := strings.TrimSpace(sel.Text())
	textLen := len(strings.Fields(text))
	if textLen == 0 {
		return 0, 0
	}

	linkWords := len(strings.Fields(sel.Find("a").Text()))
	score := textLen
	score += sel.Find("p").Length() * 25
	score += sel.Find("li").Length() * 20
	score += sel.Find("pre, code").Length() * 40
	score += sel.Find("table").Length() * 70
	score += sel.Find("blockquote").Length() * 35
	score += sel.Find("figure, img").Length() * 20
	score += sel.Find("dl dt").Length() * 20
	score += sel.Find("details").Length() * 20
	score += sel.Find("form").Length() * 40
	score += sel.Find("h1, h2, h3").Length() * 15
	score -= sel.Find("script, style, template, noscript").Length() * 200

	if textLen > 0 {
		linkDensityPenalty := (linkWords * 100) / textLen
		score -= linkDensityPenalty
	}

	classID := strings.ToLower(strings.TrimSpace(attrValue(sel, "class") + " " + attrValue(sel, "id")))
	for _, negative := range []string{"nav", "menu", "sidebar", "breadcrumb", "footer", "header", "banner", "promo", "ad"} {
		if strings.Contains(classID, negative) {
			score -= 150
		}
	}
	for _, positive := range []string{"content", "article", "post", "doc", "main"} {
		if strings.Contains(classID, positive) {
			score += 60
		}
	}

	return score, textLen
}

func attrValue(sel *goquery.Selection, key string) string {
	if v, ok := sel.Attr(key); ok {
		return v
	}
	return ""
}

func serializeContent(root *goquery.Selection, pageURL string) (string, error) {
	if root == nil || root.Length() == 0 || len(root.Nodes) == 0 {
		return "", fmt.Errorf("no content root selected")
	}

	nodeCopy := cloneNode(root.Nodes[0])
	pruneNode(nodeCopy)
	var body strings.Builder
	if err := html.Render(&body, nodeCopy); err != nil {
		return "", err
	}

	var out strings.Builder
	out.WriteString("<!doctype html><html><head>")
	out.WriteString(`<base href="`)
	out.WriteString(html.EscapeString(pageURL))
	out.WriteString(`">`)
	out.WriteString("</head><body>")
	out.WriteString(body.String())
	out.WriteString("</body></html>")
	return out.String(), nil
}

func pruneNode(node *html.Node) {
	for child := node.FirstChild; child != nil; {
		next := child.NextSibling
		if child.Type == html.ElementNode {
			tag := strings.ToLower(child.Data)
			switch tag {
			case "script", "style", "noscript", "template":
				node.RemoveChild(child)
				child = next
				continue
			}
			if attrHasValue(child, "aria-hidden", "true") {
				node.RemoveChild(child)
				child = next
				continue
			}
		}
		pruneNode(child)
		child = next
	}
}

func attrHasValue(node *html.Node, key, want string) bool {
	for _, attr := range node.Attr {
		if strings.EqualFold(attr.Key, key) && strings.EqualFold(strings.TrimSpace(attr.Val), want) {
			return true
		}
	}
	return false
}

func cloneNode(node *html.Node) *html.Node {
	if node == nil {
		return nil
	}
	cloned := &html.Node{
		Type:      node.Type,
		DataAtom:  node.DataAtom,
		Data:      node.Data,
		Namespace: node.Namespace,
		Attr:      append([]html.Attribute(nil), node.Attr...),
	}
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		cloned.AppendChild(cloneNode(child))
	}
	return cloned
}

func selectTitle(doc *goquery.Document, root *goquery.Selection) string {
	if root != nil {
		if heading := strings.TrimSpace(root.Find("h1").First().Text()); heading != "" {
			return heading
		}
	}
	if title := strings.TrimSpace(doc.Find("title").First().Text()); title != "" {
		return title
	}
	return ""
}

func summarizeText(text string, maxWords int) string {
	words := strings.Fields(strings.TrimSpace(text))
	if len(words) == 0 {
		return ""
	}
	if len(words) > maxWords {
		words = words[:maxWords]
	}
	return strings.Join(words, " ")
}
