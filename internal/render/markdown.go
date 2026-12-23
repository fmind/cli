package render

import (
	"fmt"
	"html"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	east "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/text"

	"github.com/fmind/cli/v5/internal/api"
)

var mdParser = goldmark.New(goldmark.WithExtensions(extension.GFM))

var codeKeywords = map[string]bool{
	"as": true, "async": true, "await": true, "break": true, "case": true,
	"chan": true, "class": true, "const": true, "continue": true, "def": true,
	"default": true, "defer": true, "elif": true, "else": true, "except": true,
	"export": true, "false": true, "False": true, "finally": true, "for": true,
	"from": true, "func": true, "go": true, "if": true, "import": true, "in": true,
	"interface": true, "is": true, "lambda": true, "let": true, "map": true,
	"none": true, "None": true, "nil": true, "not": true, "or": true, "package": true,
	"pass": true, "raise": true, "range": true, "return": true, "select": true,
	"struct": true, "switch": true, "true": true, "True": true, "try": true,
	"type": true, "var": true, "while": true, "with": true, "yield": true,
}

func renderMarkdown(source string, opts Options) (string, error) {
	if opts.Width <= 0 {
		opts.Width = 80
	}
	srcBytes := []byte(source)
	doc := mdParser.Parser().Parse(text.NewReader(srcBytes))
	if err := checkASTControls(doc, srcBytes); err != nil {
		return "", err
	}
	r := &mdRenderer{
		src:     srcBytes,
		colored: opts.Color,
		width:   opts.Width,
	}
	r.renderBlocks(doc, "")
	return strings.TrimRight(r.out.String(), "\n"), nil
}

// checkASTControls rejects HTML entities decoded into terminal or bidi control characters
// in non-code nodes, while keeping code blocks and code spans literal.
func checkASTControls(doc ast.Node, src []byte) error {
	errCtrl := &api.Error{Msg: "the website returned terminal control characters"}
	return ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch n.(type) {
		case *ast.FencedCodeBlock, *ast.CodeBlock, *ast.CodeSpan:
			return ast.WalkSkipChildren, nil
		}
		if nodeHasControls(n, src) {
			return ast.WalkStop, errCtrl
		}
		return ast.WalkContinue, nil
	})
}

func nodeHasControls(n ast.Node, src []byte) bool {
	switch node := n.(type) {
	case *ast.Text:
		return bytesHaveEntityControls(node.Segment.Value(src))
	case *ast.String:
		return bytesHaveEntityControls(node.Value)
	case *ast.Link:
		return bytesHaveEntityControls(node.Destination) || bytesHaveEntityControls(node.Title)
	case *ast.Image:
		return bytesHaveEntityControls(node.Destination) || bytesHaveEntityControls(node.Title)
	case *ast.RawHTML:
		return segmentsHaveEntityControls(node.Segments, src)
	case *ast.HTMLBlock:
		return segmentsHaveEntityControls(node.Lines(), src)
	default:
		return false
	}
}

func bytesHaveEntityControls(b []byte) bool {
	return api.HasControlChars(html.UnescapeString(string(b)))
}

func segmentsHaveEntityControls(segs *text.Segments, src []byte) bool {
	for i := range segs.Len() {
		seg := segs.At(i)
		if bytesHaveEntityControls(seg.Value(src)) {
			return true
		}
	}
	return false
}

type mdRenderer struct {
	src     []byte
	colored bool
	width   int
	out     strings.Builder
}

func (r *mdRenderer) renderBlocks(parent ast.Node, prefix string) {
	first := true
	for child := parent.FirstChild(); child != nil; child = child.NextSibling() {
		if !first {
			if prefix != "" {
				r.out.WriteString(strings.TrimRight(prefix, " "))
			}
			r.out.WriteByte('\n')
		}
		first = false
		r.renderBlock(child, prefix)
	}
}

func (r *mdRenderer) renderBlock(node ast.Node, prefix string) {
	switch n := node.(type) {
	case *ast.Heading:
		txt := r.inlineText(n, false)
		line := strings.Repeat("#", n.Level) + " " + txt
		if n.Level <= 2 {
			line = accent(txt, r.colored)
		} else {
			line = bold(line, r.colored)
		}
		r.out.WriteString(prefix + line + "\n")
	case *ast.Paragraph, *ast.TextBlock:
		txt := r.inlineText(n, true)
		avail := max(20, r.width-len([]rune(prefix)))
		for _, line := range wrapText(txt, avail) {
			r.out.WriteString(prefix + line + "\n")
		}
	case *ast.Blockquote:
		r.renderBlocks(n, prefix+"│ ")
	case *ast.List:
		idx := n.Start
		for item := n.FirstChild(); item != nil; item = item.NextSibling() {
			marker := "• "
			if n.IsOrdered() {
				marker = fmt.Sprintf("%d. ", idx)
				idx++
			}
			indent := prefix + strings.Repeat(" ", len([]rune(marker)))
			sub := &mdRenderer{src: r.src, colored: r.colored, width: max(20, r.width-len([]rune(indent)))}
			sub.renderBlocks(item, "")
			lines := strings.Split(strings.TrimRight(sub.out.String(), "\n"), "\n")
			for i, line := range lines {
				if i == 0 {
					r.out.WriteString(prefix + marker + line + "\n")
				} else if line == "" {
					r.out.WriteByte('\n')
				} else {
					r.out.WriteString(indent + line + "\n")
				}
			}
		}
	case *ast.FencedCodeBlock:
		r.renderCodeLines(n, prefix)
	case *ast.CodeBlock:
		r.renderCodeLines(n, prefix)
	case *ast.ThematicBreak:
		r.out.WriteString(prefix + strings.Repeat("─", min(40, max(10, r.width-len([]rune(prefix))))) + "\n")
	case *east.Table:
		r.renderTable(n, prefix)
	case *ast.HTMLBlock:
		for i := range n.Lines().Len() {
			seg := n.Lines().At(i)
			r.out.WriteString(prefix + string(seg.Value(r.src)))
		}
	default:
		r.renderBlocks(node, prefix)
	}
}

func (r *mdRenderer) renderCodeLines(node ast.Node, prefix string) {
	lines := node.Lines()
	for i := range lines.Len() {
		seg := lines.At(i)
		line := strings.TrimRight(string(seg.Value(r.src)), "\r\n")
		if r.colored {
			line = highlightCodeLine(line)
		}
		r.out.WriteString(prefix + "  " + line + "\n")
	}
}

// highlightCodeLine applies standard ANSI blue (\x1b[34m) to language keywords,
// avoiding bright 256/truecolor slots so light and dark terminals stay readable.
func highlightCodeLine(line string) string {
	var b strings.Builder
	b.Grow(len(line))
	for i := 0; i < len(line); {
		if isIdentStart(line[i]) {
			start := i
			i++
			for i < len(line) && isIdentPart(line[i]) {
				i++
			}
			word := line[start:i]
			if codeKeywords[word] {
				b.WriteString(ansiBlue + word + ansiReset)
			} else {
				b.WriteString(word)
			}
			continue
		}
		b.WriteByte(line[i])
		i++
	}
	return b.String()
}

func isIdentStart(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || b == '_'
}

func isIdentPart(b byte) bool {
	return isIdentStart(b) || (b >= '0' && b <= '9')
}

func (r *mdRenderer) renderTable(tbl *east.Table, prefix string) {
	for row := tbl.FirstChild(); row != nil; row = row.NextSibling() {
		var cells []string
		for cell := row.FirstChild(); cell != nil; cell = cell.NextSibling() {
			cells = append(cells, r.inlineText(cell, false))
		}
		line := strings.Join(cells, " | ")
		if _, isHeader := row.(*east.TableHeader); isHeader {
			line = bold(line, r.colored)
		}
		r.out.WriteString(prefix + line + "\n")
	}
}

func (r *mdRenderer) inlineText(parent ast.Node, keepLinks bool) string {
	var b strings.Builder
	r.writeInlineChildren(&b, parent, keepLinks)
	return b.String()
}

func (r *mdRenderer) writeInlineChildren(b *strings.Builder, parent ast.Node, keepLinks bool) {
	for child := parent.FirstChild(); child != nil; child = child.NextSibling() {
		switch n := child.(type) {
		case *ast.Text:
			b.WriteString(html.UnescapeString(string(n.Segment.Value(r.src))))
			if n.HardLineBreak() {
				b.WriteByte('\n')
			} else if n.SoftLineBreak() {
				b.WriteByte(' ')
			}
		case *ast.String:
			b.WriteString(html.UnescapeString(string(n.Value)))
		case *ast.CodeSpan:
			b.WriteString(styled(r.codeSpanText(n), ansiBlue, r.colored))
		case *ast.Emphasis:
			inner := r.inlineText(n, keepLinks)
			if n.Level == 2 {
				b.WriteString(bold(inner, r.colored))
			} else {
				b.WriteString(inner)
			}
		case *ast.Link:
			inner := r.inlineText(n, keepLinks)
			b.WriteString(inner)
			if keepLinks {
				dest := string(n.Destination)
				if dest != "" && dest != inner {
					b.WriteString(" (" + dest + ")")
				}
			}
		case *ast.AutoLink:
			b.Write(n.URL(r.src))
		case *ast.Image:
			b.WriteString(r.inlineText(n, keepLinks))
		case *ast.RawHTML:
			for i := range n.Segments.Len() {
				seg := n.Segments.At(i)
				b.WriteString(html.UnescapeString(string(seg.Value(r.src))))
			}
		default:
			r.writeInlineChildren(b, child, keepLinks)
		}
	}
}

func (r *mdRenderer) codeSpanText(n *ast.CodeSpan) string {
	var code strings.Builder
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		if t, ok := c.(*ast.Text); ok {
			code.Write(t.Segment.Value(r.src))
		}
	}
	return code.String()
}
