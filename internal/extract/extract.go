package extract

import (
	"bytes"
	"net/url"
	"strings"

	"github.com/PuerkitoBio/goquery"
	readability "github.com/go-shiori/go-readability"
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

	article, rerr := readability.FromReader(bytes.NewReader(html), u)
	if rerr == nil && strings.TrimSpace(article.Content) != "" {
		doc.ContentHTML = article.Content
		doc.Title = strings.TrimSpace(article.Title)
		if doc.Description == "" {
			doc.Description = strings.TrimSpace(article.Excerpt)
		}
	}

	if doc.ContentHTML == "" {
		if bodyHTML, err := gq.Find("body").Html(); err == nil && strings.TrimSpace(bodyHTML) != "" {
			doc.ContentHTML = bodyHTML
		}
	}
	if doc.ContentHTML == "" {
		doc.ContentHTML = string(html)
	}
	if doc.Title == "" {
		doc.Title = strings.TrimSpace(gq.Find("title").First().Text())
	}
	return doc, nil
}
