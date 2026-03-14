package convert

type Converter struct{}

func New() *Converter {
	return &Converter{}
}

func (c *Converter) ToMarkdown(contentHTML string) (string, error) {
	return renderMarkdown(contentHTML)
}
