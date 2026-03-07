package convert

import (
	"strings"

	htmltomarkdown "github.com/JohannesKaufmann/html-to-markdown/v2"
)

type Converter struct{}

func New() *Converter {
	return &Converter{}
}

func (c *Converter) ToMarkdown(contentHTML string) (string, error) {
	out, err := htmltomarkdown.ConvertString(contentHTML)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(out) + "\n", nil
}
