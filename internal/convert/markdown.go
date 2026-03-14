package convert

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"unicode"

	"github.com/PuerkitoBio/goquery"
	"golang.org/x/net/html"
)

type block interface{}

type headingBlock struct {
	level int
	text  string
}

type paragraphBlock struct {
	text string
}

type listBlock struct {
	ordered bool
	start   int
	items   []listItem
}

type listItem struct {
	blocks []block
}

type codeBlock struct {
	lang string
	code string
}

type blockQuoteBlock struct {
	blocks []block
}

type tableBlock struct {
	header []string
	rows   [][]string
	notes  []string
}

type definitionListBlock struct {
	items []definitionItem
}

type definitionItem struct {
	term       string
	definition string
}

type figureBlock struct {
	alt     string
	src     string
	caption string
}

type detailsBlock struct {
	summary string
	blocks  []block
}

type formBlock struct {
	action  string
	method  string
	fields  []string
	buttons []string
}

type mediaBlock struct {
	kind  string
	title string
	src   string
}

type rawHTMLBlock struct {
	html string
}

type thematicBreakBlock struct{}

type footnoteDefinitionsBlock struct {
	definitions []footnoteDefinition
}

type footnoteDefinition struct {
	label string
	text  string
}

type inlineFragment struct {
	text      string
	glueLeft  bool
	glueRight bool
}

type parser struct {
	base *url.URL
}

func renderMarkdown(contentHTML string) (string, error) {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(contentHTML))
	if err != nil {
		return "", err
	}

	var baseURL *url.URL
	if href, ok := doc.Find("base").First().Attr("href"); ok {
		if parsed, err := url.Parse(strings.TrimSpace(href)); err == nil {
			baseURL = parsed
		}
	}

	body := doc.Find("body").First()
	if body.Length() == 0 || len(body.Nodes) == 0 {
		body = doc.Selection
	}

	p := parser{base: baseURL}
	blocks := p.parseChildrenAsBlocks(body.Nodes[0])
	rendered := strings.TrimSpace(renderBlocks(blocks, 0))
	if rendered == "" {
		return "", nil
	}
	return rendered + "\n", nil
}

func (p *parser) parseChildrenAsBlocks(parent *html.Node) []block {
	if parent == nil {
		return nil
	}

	var blocks []block
	var inlineNodes []*html.Node
	flushInline := func() {
		if len(inlineNodes) == 0 {
			return
		}
		text := p.renderInlineNodes(inlineNodes)
		if text != "" {
			blocks = append(blocks, paragraphBlock{text: text})
		}
		inlineNodes = nil
	}

	for child := parent.FirstChild; child != nil; child = child.NextSibling {
		switch child.Type {
		case html.CommentNode:
			continue
		case html.TextNode:
			if strings.TrimSpace(child.Data) == "" {
				continue
			}
			inlineNodes = append(inlineNodes, child)
			case html.ElementNode:
				if shouldTreatAsBlock(child) {
					flushInline()
					blocks = append(blocks, p.parseElementBlock(child)...)
					continue
				}
				inlineNodes = append(inlineNodes, child)
		}
	}

	flushInline()
	return compactBlocks(blocks)
}

func (p *parser) parseElementBlock(node *html.Node) []block {
	switch strings.ToLower(node.Data) {
	case "p":
		if text := p.renderInlineChildren(node); text != "" {
			return []block{paragraphBlock{text: text}}
		}
	case "h1", "h2", "h3", "h4", "h5", "h6":
		if text := p.renderInlineChildren(node); text != "" {
			return []block{headingBlock{level: parseHeadingLevel(node.Data), text: text}}
		}
	case "ul", "ol":
		if list := p.parseList(node); list != nil {
			return []block{list}
		}
	case "pre":
		return []block{p.parseCodeBlock(node)}
	case "blockquote":
		blocks := p.parseChildrenAsBlocks(node)
		if len(blocks) == 0 {
			if text := p.renderInlineChildren(node); text != "" {
				blocks = []block{paragraphBlock{text: text}}
			}
		}
		return []block{blockQuoteBlock{blocks: blocks}}
	case "table":
		return []block{p.parseTable(node)}
	case "dl":
		return []block{p.parseDefinitionList(node)}
	case "figure":
		return []block{p.parseFigure(node)}
	case "details":
		return []block{p.parseDetails(node)}
	case "form":
		return []block{p.parseForm(node)}
	case "svg":
		return p.parseSVG(node)
	case "canvas":
		return p.parseCanvas(node)
	case "math":
		return []block{p.parseRawHTML(node)}
	case "iframe", "audio", "video":
		return []block{p.parseMedia(node)}
	case "hr":
		return []block{thematicBreakBlock{}}
	case "section", "article", "main", "div", "nav", "aside", "header", "footer", "body":
		return p.parseChildrenAsBlocks(node)
	case "figurecaption", "figcaption":
		if text := p.renderInlineChildren(node); text != "" {
			return []block{paragraphBlock{text: text}}
		}
	}

	if hasBlockChildren(node) {
		return p.parseChildrenAsBlocks(node)
	}
	if shouldPreserveRaw(node) && !hasMeaningfulText(node) {
		return []block{p.parseRawHTML(node)}
	}
	if text := p.renderInlineNode(node).text; text != "" {
		return []block{paragraphBlock{text: text}}
	}
	if shouldPreserveRaw(node) {
		return []block{p.parseRawHTML(node)}
	}
	return nil
}

func (p *parser) parseList(node *html.Node) block {
	ordered := strings.EqualFold(node.Data, "ol")
	start := 1
	if raw := attr(node, "start"); raw != "" {
		if v, err := strconv.Atoi(raw); err == nil && v > 0 {
			start = v
		}
	}

	var items []listItem
	var footnotes []footnoteDefinition
	allFootnotes := true
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		if child.Type != html.ElementNode || !strings.EqualFold(child.Data, "li") {
			continue
		}
		if label, ok := footnoteLabel(child); ok {
			footnotes = append(footnotes, footnoteDefinition{
				label: label,
				text:  p.renderFootnoteDefinition(child),
			})
			continue
		}
		allFootnotes = false
		items = append(items, listItem{blocks: p.parseChildrenAsBlocks(child)})
	}

	if allFootnotes && len(footnotes) > 0 {
		return footnoteDefinitionsBlock{definitions: footnotes}
	}
	return listBlock{
		ordered: ordered,
		start:   start,
		items:   items,
	}
}

func (p *parser) parseCodeBlock(node *html.Node) block {
	var lang string
	code := strings.Trim(rawText(node), "\n")

	for child := node.FirstChild; child != nil; child = child.NextSibling {
		if child.Type == html.ElementNode && strings.EqualFold(child.Data, "code") {
			code = strings.Trim(rawText(child), "\n")
			lang = detectLanguage(attr(child, "class"))
			break
		}
	}
	if lang == "" {
		lang = detectLanguage(attr(node, "class"))
	}

	return codeBlock{
		lang: lang,
		code: strings.TrimRight(code, "\n"),
	}
}

func (p *parser) parseTable(node *html.Node) block {
	var header []string
	var rows [][]string
	var notes []string

	for child := node.FirstChild; child != nil; child = child.NextSibling {
		if child.Type != html.ElementNode {
			continue
		}
		switch strings.ToLower(child.Data) {
		case "thead":
			headerRows := parseTableRows(p, child)
			if len(headerRows) > 0 {
				header = headerRows[0]
				rows = append(rows, headerRows[1:]...)
			}
		case "tbody":
			rows = append(rows, parseTableRows(p, child)...)
		case "tfoot":
			tFootRows, tFootNotes := parseTableFooterRows(p, child)
			rows = append(rows, tFootRows...)
			notes = append(notes, tFootNotes...)
		case "tr":
			row, headerRow, note := parseTableRow(p, child)
			if note != "" {
				notes = append(notes, note)
				continue
			}
			if len(header) == 0 && headerRow {
				header = row
			} else if len(row) > 0 {
				rows = append(rows, row)
			}
		}
	}

	colCount := maxColumns(header, rows)
	if colCount == 0 {
		return paragraphBlock{text: p.renderInlineChildren(node)}
	}
	if len(header) == 0 {
		header = make([]string, colCount)
		for i := range header {
			header[i] = fmt.Sprintf("Column %d", i+1)
		}
	}
	header = padRow(header, colCount)
	for i := range rows {
		rows[i] = padRow(rows[i], colCount)
	}

	return tableBlock{
		header: header,
		rows:   rows,
		notes:  notes,
	}
}

func parseTableRows(p *parser, parent *html.Node) [][]string {
	var rows [][]string
	for child := parent.FirstChild; child != nil; child = child.NextSibling {
		if child.Type != html.ElementNode || !strings.EqualFold(child.Data, "tr") {
			continue
		}
		row, _, note := parseTableRow(p, child)
		if note != "" {
			continue
		}
		if len(row) > 0 {
			rows = append(rows, row)
		}
	}
	return rows
}

func parseTableFooterRows(p *parser, parent *html.Node) ([][]string, []string) {
	var rows [][]string
	var notes []string
	for child := parent.FirstChild; child != nil; child = child.NextSibling {
		if child.Type != html.ElementNode || !strings.EqualFold(child.Data, "tr") {
			continue
		}
		row, _, note := parseTableRow(p, child)
		if note != "" {
			notes = append(notes, note)
			continue
		}
		if len(row) > 0 {
			rows = append(rows, row)
		}
	}
	return rows, notes
}

func parseTableRow(p *parser, rowNode *html.Node) ([]string, bool, string) {
	var row []string
	allHeader := true
	var cellCount int
	for cell := rowNode.FirstChild; cell != nil; cell = cell.NextSibling {
		if cell.Type != html.ElementNode {
			continue
		}
		tag := strings.ToLower(cell.Data)
		if tag != "td" && tag != "th" {
			continue
		}
		allHeader = allHeader && tag == "th"
		colspan := parsePositiveInt(attr(cell, "colspan"), 1)
		text := strings.TrimSpace(p.renderInlineChildren(cell))
		if text == "" {
			text = strings.TrimSpace(rawText(cell))
		}
		row = append(row, text)
		for i := 1; i < colspan; i++ {
			row = append(row, "")
		}
		cellCount += colspan
	}
	if cellCount == 0 {
		return nil, false, ""
	}
	if len(row) == 1 && parsePositiveInt(attr(firstTableCell(rowNode), "colspan"), 1) > 1 {
		return nil, false, row[0]
	}
	return row, allHeader, ""
}

func firstTableCell(node *html.Node) *html.Node {
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		if child.Type == html.ElementNode {
			tag := strings.ToLower(child.Data)
			if tag == "td" || tag == "th" {
				return child
			}
		}
	}
	return nil
}

func (p *parser) parseDefinitionList(node *html.Node) block {
	var items []definitionItem
	var currentTerms []string
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		if child.Type != html.ElementNode {
			continue
		}
		switch strings.ToLower(child.Data) {
		case "dt":
			if term := p.renderInlineChildren(child); term != "" {
				currentTerms = append(currentTerms, term)
			}
		case "dd":
			definition := p.renderInlineChildren(child)
			if definition == "" {
				definition = strings.TrimSpace(rawText(child))
			}
			if len(currentTerms) == 0 {
				currentTerms = []string{"Definition"}
			}
			for _, term := range currentTerms {
				items = append(items, definitionItem{
					term:       term,
					definition: definition,
				})
			}
			currentTerms = nil
		}
	}
	return definitionListBlock{items: items}
}

func (p *parser) parseFigure(node *html.Node) block {
	imgNode := findDescendant(node, "img")
	if imgNode == nil {
		return paragraphBlock{text: p.renderInlineChildren(node)}
	}

	var caption string
	if figcaption := findDescendant(node, "figcaption"); figcaption != nil {
		caption = p.renderInlineChildren(figcaption)
	}

	return figureBlock{
		alt:     attr(imgNode, "alt"),
		src:     p.resolveURL(attr(imgNode, "src")),
		caption: caption,
	}
}

func (p *parser) parseDetails(node *html.Node) block {
	var summary string
	var content []block
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		if child.Type != html.ElementNode {
			continue
		}
		if strings.EqualFold(child.Data, "summary") {
			summary = p.renderInlineChildren(child)
			continue
		}
		content = append(content, p.parseElementBlock(child)...)
	}
	if len(content) == 0 {
		content = p.parseChildrenAsBlocks(node)
	}
	return detailsBlock{
		summary: summary,
		blocks:  compactBlocks(content),
	}
}

func (p *parser) parseForm(node *html.Node) block {
	form := formBlock{
		action: attr(node, "action"),
		method: strings.ToUpper(defaultString(attr(node, "method"), "GET")),
	}

	labelByID := map[string]string{}
	collectFormLabels(node, labelByID)
	handled := map[*html.Node]struct{}{}

	var walk func(*html.Node)
	walk = func(curr *html.Node) {
		for child := curr.FirstChild; child != nil; child = child.NextSibling {
			if child.Type != html.ElementNode {
				continue
			}
			if _, ok := handled[child]; ok {
				continue
			}

			switch strings.ToLower(child.Data) {
			case "fieldset":
				field := p.summarizeFieldset(child, labelByID, handled)
				if field != "" {
					form.fields = append(form.fields, field)
				}
				continue
			case "input":
				if field := p.summarizeInput(child, labelByID, handled); field != "" {
					form.fields = append(form.fields, field)
				}
				continue
			case "select":
				label := p.labelForControl(child, labelByID)
				if label == "" {
					label = "Select"
				}
				form.fields = append(form.fields, fmt.Sprintf("%s: select", label))
				handled[child] = struct{}{}
				continue
			case "textarea":
				label := p.labelForControl(child, labelByID)
				if label == "" {
					label = "Textarea"
				}
				form.fields = append(form.fields, fmt.Sprintf("%s: textarea", label))
				handled[child] = struct{}{}
				continue
			case "button":
				label := p.renderInlineChildren(child)
				if label != "" {
					form.buttons = append(form.buttons, label)
				}
				handled[child] = struct{}{}
				continue
			}

			walk(child)
		}
	}
	walk(node)

	return form
}

func collectFormLabels(node *html.Node, labels map[string]string) {
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		if child.Type == html.ElementNode && strings.EqualFold(child.Data, "label") {
			if target := attr(child, "for"); target != "" {
				labels[target] = compactWhitespace(textWithoutControls(child))
			}
		}
		collectFormLabels(child, labels)
	}
}

func (p *parser) summarizeFieldset(node *html.Node, labelByID map[string]string, handled map[*html.Node]struct{}) string {
	legend := compactWhitespace(textOfTag(node, "legend"))
	if legend == "" {
		legend = "Options"
	}

	var options []string
	groupKind := "options"
	var walk func(*html.Node)
	walk = func(curr *html.Node) {
		for child := curr.FirstChild; child != nil; child = child.NextSibling {
			if child.Type != html.ElementNode {
				continue
			}
			if strings.EqualFold(child.Data, "input") {
				inputType := strings.ToLower(defaultString(attr(child, "type"), "text"))
				if inputType == "radio" || inputType == "checkbox" {
					label := p.labelForControl(child, labelByID)
					if label != "" {
						options = append(options, label)
					}
					handled[child] = struct{}{}
					if inputType == "radio" {
						groupKind = "radio options"
					}
					if inputType == "checkbox" && groupKind == "options" {
						groupKind = "checkbox options"
					}
					continue
				}
			}
			walk(child)
		}
	}
	walk(node)

	if len(options) == 0 {
		return ""
	}
	return fmt.Sprintf("%s: %s %s", legend, groupKind, strings.Join(options, " | "))
}

func (p *parser) summarizeInput(node *html.Node, labelByID map[string]string, handled map[*html.Node]struct{}) string {
	if _, ok := handled[node]; ok {
		return ""
	}

	inputType := strings.ToLower(defaultString(attr(node, "type"), "text"))
	switch inputType {
	case "hidden", "submit", "radio":
		handled[node] = struct{}{}
		return ""
	case "checkbox":
		label := p.labelForControl(node, labelByID)
		handled[node] = struct{}{}
		if label == "" {
			return "Checkbox: checkbox"
		}
		return fmt.Sprintf("%s: checkbox", label)
		default:
			label := p.labelForControl(node, labelByID)
			if label == "" {
				label = defaultString(attr(node, "name"), titleize(inputType))
			}
			kind := inputType + " input"
			if inputType == "text" {
				kind = "text input"
		}
		handled[node] = struct{}{}
		return fmt.Sprintf("%s: %s", label, kind)
	}
}

func (p *parser) labelForControl(node *html.Node, labelByID map[string]string) string {
	if id := attr(node, "id"); id != "" {
		if label, ok := labelByID[id]; ok {
			return label
		}
	}

	if labelNode := findAncestor(node, "label"); labelNode != nil {
		if label := compactWhitespace(textWithoutControls(labelNode)); label != "" {
			return label
		}
	}

	if ariaLabel := compactWhitespace(attr(node, "aria-label")); ariaLabel != "" {
		return ariaLabel
	}
	if placeholder := compactWhitespace(attr(node, "placeholder")); placeholder != "" {
		return placeholder
	}
	if name := compactWhitespace(attr(node, "name")); name != "" {
		return name
	}
	return ""
}

func (p *parser) parseMedia(node *html.Node) block {
	tag := strings.ToLower(node.Data)
	switch tag {
	case "iframe":
		title := compactWhitespace(attr(node, "title"))
		if title == "" {
			title = p.resolveURL(attr(node, "src"))
		}
		return mediaBlock{kind: "Embedded iframe", title: title}
	case "audio":
		src := p.resolveURL(firstMediaSource(node))
		return mediaBlock{kind: "Audio", src: src}
	case "video":
		src := p.resolveURL(firstMediaSource(node))
		return mediaBlock{kind: "Video", src: src}
	default:
		return paragraphBlock{text: p.renderInlineChildren(node)}
	}
}

func (p *parser) parseSVG(node *html.Node) []block {
	title := compactWhitespace(attr(node, "aria-label"))
	if title == "" {
		title = compactWhitespace(textOfTag(node, "title"))
	}
	desc := compactWhitespace(textOfTag(node, "desc"))

	var blocks []block
	if title != "" {
		blocks = append(blocks, paragraphBlock{text: "[SVG: " + title + "]"})
	}
	if desc != "" {
		blocks = append(blocks, paragraphBlock{text: desc})
	}
	if len(blocks) > 0 {
		return blocks
	}
	return []block{p.parseRawHTML(node)}
}

func (p *parser) parseCanvas(node *html.Node) []block {
	label := compactWhitespace(attr(node, "aria-label"))
	if label == "" {
		label = compactWhitespace(attr(node, "title"))
	}
	if label == "" {
		label = compactWhitespace(attr(node, "data-label"))
	}
	if label != "" {
		return []block{paragraphBlock{text: "[Canvas: " + label + "]"}}
	}
	return []block{p.parseRawHTML(node)}
}

func (p *parser) parseRawHTML(node *html.Node) block {
	return rawHTMLBlock{html: serializeNode(node)}
}

func firstMediaSource(node *html.Node) string {
	if src := attr(node, "src"); src != "" {
		return src
	}
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		if child.Type == html.ElementNode && strings.EqualFold(child.Data, "source") {
			if src := attr(child, "src"); src != "" {
				return src
			}
		}
	}
	return ""
}

func (p *parser) renderFootnoteDefinition(node *html.Node) string {
	var fragments []inlineFragment
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		fragments = append(fragments, p.renderInlineNodeSkippingBackrefs(child)...)
	}
	return joinFragments(fragments)
}

func (p *parser) renderInlineChildren(node *html.Node) string {
	var fragments []inlineFragment
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		fragments = append(fragments, p.renderInlineNode(child))
	}
	return joinFragments(fragments)
}

func (p *parser) renderInlineNodes(nodes []*html.Node) string {
	var fragments []inlineFragment
	for _, node := range nodes {
		fragments = append(fragments, p.renderInlineNode(node))
	}
	return joinFragments(fragments)
}

func (p *parser) renderInlineNode(node *html.Node) inlineFragment {
	fragments := p.renderInlineNodeFragments(node, false)
	return mergeFragments(fragments)
}

func (p *parser) renderInlineNodeSkippingBackrefs(node *html.Node) []inlineFragment {
	return p.renderInlineNodeFragments(node, true)
}

func (p *parser) renderInlineNodeFragments(node *html.Node, skipBackRefs bool) []inlineFragment {
	switch node.Type {
	case html.TextNode:
		text := compactWhitespace(node.Data)
		if text == "" {
			return nil
		}
		return []inlineFragment{{text: text}}
	case html.ElementNode:
		tag := strings.ToLower(node.Data)
		switch tag {
		case "a":
			href := attr(node, "href")
			if skipBackRefs && strings.HasPrefix(href, "#fnref-") {
				return nil
			}
			text := p.renderInlineChildren(node)
			if strings.HasPrefix(href, "#fn-") {
				label := strings.TrimPrefix(href, "#fn-")
				if label == "" {
					label = compactWhitespace(text)
				}
				return []inlineFragment{{text: "[^" + label + "]", glueLeft: true}}
			}
			if text == "" {
				text = p.resolveURL(href)
			}
			if href == "" {
				return []inlineFragment{{text: text}}
			}
			return []inlineFragment{{text: fmt.Sprintf("[%s](%s)", text, p.resolveURL(href))}}
		case "img":
			alt := compactWhitespace(attr(node, "alt"))
			return []inlineFragment{{text: fmt.Sprintf("![%s](%s)", alt, p.resolveURL(attr(node, "src")))}}
		case "code":
			return []inlineFragment{{text: "`" + compactWhitespace(rawText(node)) + "`"}}
		case "strong", "b":
			text := p.renderInlineChildren(node)
			if text == "" {
				return nil
			}
			return []inlineFragment{{text: "**" + text + "**"}}
		case "em", "i":
			text := p.renderInlineChildren(node)
			if text == "" {
				return nil
			}
			return []inlineFragment{{text: "*" + text + "*"}}
		case "br":
			return []inlineFragment{{text: "\n"}}
		case "abbr":
			text := p.renderInlineChildren(node)
			title := compactWhitespace(attr(node, "title"))
			if title != "" && title != text {
				return []inlineFragment{{text: fmt.Sprintf("%s (%s)", text, title)}}
			}
			return []inlineFragment{{text: text}}
		case "sub":
			text := p.renderInlineChildren(node)
			if text == "" {
				return nil
			}
			return []inlineFragment{{text: "<sub>" + text + "</sub>", glueLeft: true, glueRight: true}}
		case "sup":
			if href := childHref(node); strings.HasPrefix(href, "#fn-") {
				label := strings.TrimPrefix(href, "#fn-")
				if label == "" {
					label = compactWhitespace(rawText(node))
				}
				return []inlineFragment{{text: "[^" + label + "]", glueLeft: true}}
			}
			text := p.renderInlineChildren(node)
			if text == "" {
				return nil
			}
			return []inlineFragment{{text: "<sup>" + text + "</sup>", glueLeft: true, glueRight: true}}
		case "kbd":
			text := p.renderInlineChildren(node)
			if text == "" {
				return nil
			}
			return []inlineFragment{{text: "`" + text + "`"}}
		case "mark":
			text := p.renderInlineChildren(node)
			if text == "" {
				return nil
			}
			return []inlineFragment{{text: "**" + text + "**"}}
		case "time", "span", "small", "data":
			text := p.renderInlineChildren(node)
			if text == "" {
				return nil
			}
			return []inlineFragment{{text: text}}
		case "svg":
			if title := compactWhitespace(attr(node, "aria-label")); title != "" {
				return []inlineFragment{{text: "[SVG: " + title + "]"}}
			}
			if title := compactWhitespace(textOfTag(node, "title")); title != "" {
				return []inlineFragment{{text: "[SVG: " + title + "]"}}
			}
			return []inlineFragment{{text: "`" + serializeNodeCompact(node) + "`"}}
		case "canvas":
			label := compactWhitespace(attr(node, "aria-label"))
			if label == "" {
				label = compactWhitespace(attr(node, "title"))
			}
			if label != "" {
				return []inlineFragment{{text: "[Canvas: " + label + "]"}}
			}
			return []inlineFragment{{text: "`" + serializeNodeCompact(node) + "`"}}
		case "math":
			return []inlineFragment{{text: "`" + serializeNodeCompact(node) + "`"}}
		case "input", "select", "textarea", "button", "source":
			return nil
		default:
			var fragments []inlineFragment
			for child := node.FirstChild; child != nil; child = child.NextSibling {
				fragments = append(fragments, p.renderInlineNodeFragments(child, skipBackRefs)...)
			}
			if len(fragments) == 0 && shouldPreserveRaw(node) {
				return []inlineFragment{{text: "`" + serializeNodeCompact(node) + "`"}}
			}
			return fragments
		}
	}
	return nil
}

func childHref(node *html.Node) string {
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		if child.Type == html.ElementNode && strings.EqualFold(child.Data, "a") {
			return attr(child, "href")
		}
	}
	return ""
}

func (p *parser) resolveURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if p.base == nil {
		return raw
	}
	ref, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	return p.base.ResolveReference(ref).String()
}

func renderBlocks(blocks []block, indent int) string {
	var rendered []string
	for _, blk := range blocks {
		text := renderBlock(blk, indent)
		if strings.TrimSpace(text) == "" {
			continue
		}
		rendered = append(rendered, text)
	}
	return strings.Join(rendered, "\n\n")
}

func renderBlock(blk block, indent int) string {
	switch b := blk.(type) {
	case headingBlock:
		level := b.level
		if level < 1 {
			level = 1
		}
		if level > 6 {
			level = 6
		}
		return strings.Repeat("#", level) + " " + b.text
	case paragraphBlock:
		return b.text
	case listBlock:
		return renderListBlock(b, indent)
	case codeBlock:
		info := ""
		if b.lang != "" {
			info = b.lang
		}
		return "```" + info + "\n" + b.code + "\n```"
	case blockQuoteBlock:
		content := renderBlocks(b.blocks, indent)
		return prefixLines(content, "> ")
	case tableBlock:
		return renderTableBlock(b)
	case definitionListBlock:
		var items []string
		for _, item := range b.items {
			items = append(items, item.term+"\n: "+item.definition)
		}
		return strings.Join(items, "\n\n")
	case figureBlock:
		var parts []string
		if b.src != "" {
			parts = append(parts, fmt.Sprintf("![%s](%s)", b.alt, b.src))
		}
		if b.caption != "" {
			parts = append(parts, "*"+b.caption+"*")
		}
		return strings.Join(parts, "\n\n")
	case detailsBlock:
		var parts []string
		if b.summary != "" {
			parts = append(parts, "**"+b.summary+"**")
		}
		if content := renderBlocks(b.blocks, indent); content != "" {
			parts = append(parts, content)
		}
		return strings.Join(parts, "\n\n")
	case formBlock:
		var lines []string
		lines = append(lines, "### Form")
		if b.action != "" {
			lines = append(lines, "Action: "+b.action)
		}
		if b.method != "" {
			lines = append(lines, "Method: "+strings.ToUpper(b.method))
		}
		if len(b.fields) > 0 {
			lines = append(lines, "")
			lines = append(lines, "Fields:")
			for _, field := range b.fields {
				lines = append(lines, "- "+field)
			}
		}
		if len(b.buttons) > 0 {
			lines = append(lines, "")
			lines = append(lines, "Buttons:")
			for _, button := range b.buttons {
				lines = append(lines, "- "+button)
			}
		}
		return strings.Join(lines, "\n")
	case mediaBlock:
		if b.title != "" {
			return "[" + b.kind + ": " + b.title + "]"
		}
		if b.src != "" {
			return "[" + b.kind + ": " + b.src + "]"
		}
		return "[" + b.kind + "]"
	case rawHTMLBlock:
		return "```html\n" + strings.TrimSpace(b.html) + "\n```"
	case thematicBreakBlock:
		return "---"
	case footnoteDefinitionsBlock:
		var defs []string
		for _, def := range b.definitions {
			defs = append(defs, fmt.Sprintf("[^%s]: %s", def.label, def.text))
		}
		return strings.Join(defs, "\n")
	default:
		return ""
	}
}

func renderListBlock(list listBlock, indent int) string {
	var lines []string
	index := list.start
	for _, item := range list.items {
		marker := "- "
		if list.ordered {
			marker = fmt.Sprintf("%d. ", index)
			index++
		}
		lines = append(lines, renderListItem(item, indent, marker))
	}
	return strings.Join(lines, "\n")
}

func renderListItem(item listItem, indent int, marker string) string {
	prefix := strings.Repeat(" ", indent)
	continuation := prefix + strings.Repeat(" ", len(marker))
	if len(item.blocks) == 0 {
		return prefix + marker
	}

	first := item.blocks[0]
	rest := item.blocks[1:]
	switch b := first.(type) {
	case paragraphBlock:
		lines := splitLines(b.text)
		if len(lines) == 0 {
			return prefix + marker
		}
		out := prefix + marker + lines[0]
		for _, line := range lines[1:] {
			out += "\n" + continuation + line
		}
		for _, blk := range rest {
			rendered := strings.TrimSpace(renderBlock(blk, indent+len(marker)))
			if rendered == "" {
				continue
			}
			out += "\n" + indentLines(rendered, continuation)
		}
		return out
	case headingBlock:
		out := prefix + marker + b.text
		for _, blk := range rest {
			rendered := strings.TrimSpace(renderBlock(blk, indent+len(marker)))
			if rendered == "" {
				continue
			}
			out += "\n" + indentLines(rendered, continuation)
		}
		return out
	default:
		out := prefix + marker
		rendered := strings.TrimSpace(renderBlock(first, indent+len(marker)))
		if rendered != "" {
			out += "\n" + indentLines(rendered, continuation)
		}
		for _, blk := range rest {
			rendered := strings.TrimSpace(renderBlock(blk, indent+len(marker)))
			if rendered == "" {
				continue
			}
			out += "\n" + indentLines(rendered, continuation)
		}
		return out
	}
}

func renderTableBlock(table tableBlock) string {
	var lines []string
	lines = append(lines, "| "+strings.Join(table.header, " | ")+" |")

	separator := make([]string, len(table.header))
	for i := range separator {
		separator[i] = "---"
	}
	lines = append(lines, "| "+strings.Join(separator, " | ")+" |")

	for _, row := range table.rows {
		lines = append(lines, "| "+strings.Join(row, " | ")+" |")
	}
	for _, note := range table.notes {
		if strings.TrimSpace(note) != "" {
			lines = append(lines, "")
			lines = append(lines, note)
		}
	}
	return strings.Join(lines, "\n")
}

func joinFragments(fragments []inlineFragment) string {
	var out strings.Builder
	var prev *inlineFragment
	for _, fragment := range fragments {
		if fragment.text == "" {
			continue
		}
		if prev != nil && needsSpace(*prev, fragment) {
			out.WriteByte(' ')
		}
		out.WriteString(fragment.text)
		fragCopy := fragment
		prev = &fragCopy
	}
	return strings.TrimSpace(out.String())
}

func mergeFragments(fragments []inlineFragment) inlineFragment {
	return inlineFragment{
		text: joinFragments(fragments),
	}
}

func needsSpace(prev, next inlineFragment) bool {
	if prev.glueRight || next.glueLeft {
		return false
	}
	prevRune := lastRune(prev.text)
	nextRune := firstRune(next.text)
	if prevRune == 0 || nextRune == 0 {
		return false
	}
	if prevRune == '\n' || nextRune == '\n' {
		return false
	}
	if strings.HasPrefix(next.text, "[^") {
		return false
	}
	if prevRune == '/' || nextRune == '/' {
		return false
	}
	if prevRune == '(' || nextRune == ')' {
		return false
	}
	if prevRune == '<' || nextRune == '>' {
		return false
	}
	if nextRune == ',' || nextRune == '.' || nextRune == ';' || nextRune == ':' || nextRune == '!' || nextRune == '?' {
		return false
	}
	return true
}

func compactBlocks(blocks []block) []block {
	out := make([]block, 0, len(blocks))
	for _, blk := range blocks {
		switch b := blk.(type) {
		case paragraphBlock:
			if strings.TrimSpace(b.text) == "" {
				continue
			}
		case listBlock:
			if len(b.items) == 0 {
				continue
			}
		case definitionListBlock:
			if len(b.items) == 0 {
				continue
			}
		case footnoteDefinitionsBlock:
			if len(b.definitions) == 0 {
				continue
			}
		}
		out = append(out, blk)
	}
	return out
}

func hasBlockChildren(node *html.Node) bool {
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		if child.Type == html.ElementNode && isBlockTag(strings.ToLower(child.Data)) {
			return true
		}
	}
	return false
}

func isBlockTag(tag string) bool {
	switch tag {
	case "article", "aside", "blockquote", "body", "details", "div", "dl", "fieldset",
		"figure", "figcaption", "footer", "form", "h1", "h2", "h3", "h4", "h5", "h6",
		"header", "hr", "iframe", "li", "main", "nav", "ol", "p", "pre", "section",
		"table", "tbody", "tfoot", "thead", "tr", "ul", "audio", "video":
		return true
	default:
		return false
	}
}

func shouldTreatAsBlock(node *html.Node) bool {
	if node == nil || node.Type != html.ElementNode {
		return false
	}
	tag := strings.ToLower(node.Data)
	if isBlockTag(tag) {
		return true
	}
	if tag == "svg" || tag == "canvas" || tag == "math" {
		return true
	}
	if strings.Contains(tag, "-") {
		return true
	}
	if hasBlockChildren(node) {
		return true
	}
	return false
}

func parseHeadingLevel(tag string) int {
	if len(tag) == 2 && tag[0] == 'h' {
		if level, err := strconv.Atoi(tag[1:]); err == nil {
			return level
		}
	}
	return 1
}

func detectLanguage(className string) string {
	for _, part := range strings.Fields(className) {
		part = strings.TrimSpace(part)
		switch {
		case strings.HasPrefix(part, "language-"):
			return strings.TrimPrefix(part, "language-")
		case strings.HasPrefix(part, "lang-"):
			return strings.TrimPrefix(part, "lang-")
		}
	}
	return ""
}

func parsePositiveInt(raw string, fallback int) int {
	if raw == "" {
		return fallback
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value <= 0 {
		return fallback
	}
	return value
}

func maxColumns(header []string, rows [][]string) int {
	maxCols := len(header)
	for _, row := range rows {
		if len(row) > maxCols {
			maxCols = len(row)
		}
	}
	return maxCols
}

func padRow(row []string, width int) []string {
	if len(row) >= width {
		return row
	}
	out := append([]string{}, row...)
	for len(out) < width {
		out = append(out, "")
	}
	return out
}

func prefixLines(text, prefix string) string {
	lines := splitLines(text)
	for i, line := range lines {
		if line == "" {
			lines[i] = prefix
			continue
		}
		lines[i] = prefix + line
	}
	return strings.Join(lines, "\n")
}

func indentLines(text, indent string) string {
	lines := splitLines(text)
	for i, line := range lines {
		if line == "" {
			lines[i] = indent
			continue
		}
		lines[i] = indent + line
	}
	return strings.Join(lines, "\n")
}

func splitLines(text string) []string {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil
	}
	return strings.Split(text, "\n")
}

func compactWhitespace(input string) string {
	fields := strings.Fields(strings.TrimSpace(html.UnescapeString(input)))
	return strings.Join(fields, " ")
}

func rawText(node *html.Node) string {
	if node == nil {
		return ""
	}
	if node.Type == html.TextNode {
		return html.UnescapeString(node.Data)
	}
	var out strings.Builder
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		out.WriteString(rawText(child))
	}
	return out.String()
}

func attr(node *html.Node, key string) string {
	if node == nil {
		return ""
	}
	for _, attribute := range node.Attr {
		if strings.EqualFold(attribute.Key, key) {
			return strings.TrimSpace(attribute.Val)
		}
	}
	return ""
}

func defaultString(value, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return value
}

func shouldPreserveRaw(node *html.Node) bool {
	if node == nil || node.Type != html.ElementNode {
		return false
	}
	tag := strings.ToLower(node.Data)
	if tag == "" {
		return false
	}
	if tag == "svg" || tag == "canvas" || tag == "math" {
		return true
	}
	if strings.Contains(tag, "-") {
		return true
	}
	if len(node.Attr) > 0 || node.FirstChild != nil {
		return true
	}
	return false
}

func hasMeaningfulText(node *html.Node) bool {
	return compactWhitespace(rawText(node)) != ""
}

func footnoteLabel(node *html.Node) (string, bool) {
	id := attr(node, "id")
	if !strings.HasPrefix(id, "fn-") {
		return "", false
	}
	return strings.TrimPrefix(id, "fn-"), true
}

func findDescendant(node *html.Node, tag string) *html.Node {
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		if child.Type == html.ElementNode && strings.EqualFold(child.Data, tag) {
			return child
		}
		if nested := findDescendant(child, tag); nested != nil {
			return nested
		}
	}
	return nil
}

func findAncestor(node *html.Node, tag string) *html.Node {
	for parent := node.Parent; parent != nil; parent = parent.Parent {
		if parent.Type == html.ElementNode && strings.EqualFold(parent.Data, tag) {
			return parent
		}
	}
	return nil
}

func textWithoutControls(node *html.Node) string {
	if node == nil {
		return ""
	}
	if node.Type == html.TextNode {
		return node.Data
	}
	if node.Type == html.ElementNode {
		switch strings.ToLower(node.Data) {
		case "input", "select", "textarea", "button", "source":
			return ""
		}
	}
	var out strings.Builder
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		out.WriteString(textWithoutControls(child))
		out.WriteByte(' ')
	}
	return out.String()
}

func textOfTag(node *html.Node, tag string) string {
	target := findDescendant(node, tag)
	if target == nil {
		return ""
	}
	return rawText(target)
}

func serializeNode(node *html.Node) string {
	if node == nil {
		return ""
	}
	cloned := cloneHTMLNode(node)
	var out strings.Builder
	if err := html.Render(&out, cloned); err != nil {
		return ""
	}
	return out.String()
}

func serializeNodeCompact(node *html.Node) string {
	return compactWhitespace(serializeNode(node))
}

func cloneHTMLNode(node *html.Node) *html.Node {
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
		cloned.AppendChild(cloneHTMLNode(child))
	}
	return cloned
}

func firstRune(input string) rune {
	for _, r := range input {
		return r
	}
	return 0
}

func lastRune(input string) rune {
	var last rune
	for _, r := range input {
		last = r
	}
	return last
}

func titleize(input string) string {
	if input == "" {
		return ""
	}
	runes := []rune(strings.ToLower(input))
	runes[0] = unicode.ToUpper(runes[0])
	return string(runes)
}
