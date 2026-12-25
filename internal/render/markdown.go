package render

import (
	"bytes"
	"fmt"
	"html"
	"slices"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	east "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/text"

	"github.com/fmind/cli/v8/internal/api"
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
	limit := effectiveMaxBytes(opts.MaxBytes)
	scanBudget := limit
	return renderMarkdownBudget(source, opts, limit, &scanBudget)
}

func renderMarkdownBudget(source string, opts Options, budget int, scanBudget *int) (string, error) {
	limit := effectiveMaxBytes(opts.MaxBytes)
	if opts.Width <= 0 {
		opts.Width = 80
	}
	if budget < 0 {
		budget = 0
	}
	// Reject raw control chars before normalizing CRLF so sequences like \r\r\n or code controls cannot slip through.
	if api.HasControlChars(source) {
		return "", &api.Error{Code: "runtime_error", Msg: "the website returned terminal control characters"}
	}
	source = strings.ReplaceAll(source, "\r\n", "\n")
	srcBytes := []byte(source)
	doc := mdParser.Parser().Parse(text.NewReader(srcBytes))
	if err := checkASTControls(doc, srcBytes, scanBudget, limit); err != nil {
		return "", err
	}
	r := &mdRenderer{
		src:     srcBytes,
		colored: opts.Color,
		width:   opts.Width,
		budget:  budget,
	}
	r.renderBlocks(doc, "")
	if r.overflow {
		return "", &api.Error{Code: "runtime_error", Msg: fmt.Sprintf("the rendered output exceeded %d bytes", limit)}
	}
	return strings.TrimRight(r.out.String(), "\n"), nil
}

// checkASTControls rejects deeply nested Markdown ASTs, excessive expanded link/text byte scans,
// and HTML entities decoded into terminal, CR, or bidi control characters in non-code nodes.
func checkASTControls(doc ast.Node, src []byte, remaining *int, limit int) error {
	checker := &astChecker{src: src, remaining: remaining, limit: limit}
	return checker.checkNode(doc, 0)
}

type astChecker struct {
	src       []byte
	remaining *int
	limit     int
}

func (c *astChecker) checkBytes(b []byte) error {
	*c.remaining -= len(b)
	if *c.remaining < 0 {
		return &api.Error{Code: "runtime_error", Msg: fmt.Sprintf("the rendered output exceeded %d bytes", c.limit)}
	}
	if bytes.IndexByte(b, '&') >= 0 {
		unescaped := html.UnescapeString(string(b))
		if strings.ContainsRune(unescaped, '\r') || api.HasControlChars(unescaped) {
			return &api.Error{Code: "runtime_error", Msg: "the website returned terminal control characters"}
		}
		return nil
	}
	if bytes.IndexByte(b, '\r') >= 0 || api.HasControlChars(string(b)) {
		return &api.Error{Code: "runtime_error", Msg: "the website returned terminal control characters"}
	}
	return nil
}

func (c *astChecker) checkSegments(segs *text.Segments) error {
	for i := range segs.Len() {
		seg := segs.At(i)
		if err := c.checkBytes(seg.Value(c.src)); err != nil {
			return err
		}
	}
	return nil
}

func (c *astChecker) checkNode(n ast.Node, depth int) error {
	if depth > api.MaxDepth {
		return &api.Error{Code: "runtime_error", Msg: fmt.Sprintf("the article Markdown nested over %d levels", api.MaxDepth)}
	}
	switch n.(type) {
	case *ast.FencedCodeBlock, *ast.CodeBlock, *ast.CodeSpan:
		return nil
	}
	if err := c.checkNodeControls(n); err != nil {
		return err
	}
	for ch := n.FirstChild(); ch != nil; ch = ch.NextSibling() {
		if err := c.checkNode(ch, depth+1); err != nil {
			return err
		}
	}
	return nil
}

func (c *astChecker) checkNodeControls(n ast.Node) error {
	switch node := n.(type) {
	case *ast.Text:
		return c.checkBytes(node.Segment.Value(c.src))
	case *ast.String:
		return c.checkBytes(node.Value)
	case *ast.Link:
		if err := c.checkBytes(node.Destination); err != nil {
			return err
		}
		return c.checkBytes(node.Title)
	case *ast.AutoLink:
		return c.checkBytes(node.URL(c.src))
	case *ast.Image:
		if err := c.checkBytes(node.Destination); err != nil {
			return err
		}
		return c.checkBytes(node.Title)
	case *ast.RawHTML:
		return c.checkSegments(node.Segments)
	case *ast.HTMLBlock:
		return c.checkSegments(node.Lines())
	default:
		return nil
	}
}

type mdRenderer struct {
	src       []byte
	colored   bool
	width     int
	budget    int
	tempBytes int
	styles    []string
	out       strings.Builder
	overflow  bool
}

func (r *mdRenderer) writeString(s string) {
	if r.overflow {
		return
	}
	if r.out.Len()+len(s) > r.budget {
		r.overflow = true
		return
	}
	r.out.WriteString(s)
}

func (r *mdRenderer) writeNewline() {
	if r.overflow {
		return
	}
	if r.out.Len()+1 > r.budget {
		r.overflow = true
		return
	}
	r.out.WriteByte('\n')
}

func (r *mdRenderer) writeBuf(b *strings.Builder, s string) {
	if r.overflow || s == "" {
		return
	}
	if r.out.Len()+r.tempBytes+len(s) > r.budget {
		r.overflow = true
		return
	}
	r.tempBytes += len(s)
	b.WriteString(s)
}

func (r *mdRenderer) renderBlocks(parent ast.Node, prefix string) {
	first := true
	for child := parent.FirstChild(); child != nil; child = child.NextSibling() {
		if r.overflow {
			return
		}
		if !first {
			if prefix != "" {
				r.writeString(strings.TrimRight(prefix, " "))
			}
			r.writeNewline()
		}
		first = false
		r.renderBlock(child, prefix)
	}
}

func (r *mdRenderer) renderBlock(node ast.Node, prefix string) {
	if r.overflow {
		return
	}
	switch n := node.(type) {
	case *ast.Heading:
		before := r.tempBytes
		var b strings.Builder
		code := ansiBold
		if n.Level <= 2 {
			code = ansiAccent
		}
		r.writeStyled(&b, code, func(dst *strings.Builder) {
			if n.Level > 2 {
				r.writeBuf(dst, strings.Repeat("#", n.Level)+" ")
			}
			r.writeInlineChildren(dst, n, false)
		})
		r.tempBytes = before
		r.writePrefixedLines(b.String(), prefix)
	case *ast.Paragraph, *ast.TextBlock:
		txt := r.inlineText(n, true)
		avail := max(20, r.width-len([]rune(prefix)))
		for _, line := range wrapText(txt, avail) {
			r.writeString(prefix + line + "\n")
		}
	case *ast.Blockquote:
		r.renderBlocks(n, prefix+"│ ")
	case *ast.List:
		r.renderList(n, prefix)
	case *ast.FencedCodeBlock:
		r.renderCodeLines(n, prefix)
	case *ast.CodeBlock:
		r.renderCodeLines(n, prefix)
	case *ast.ThematicBreak:
		r.writeString(prefix + strings.Repeat("─", min(40, max(10, r.width-len([]rune(prefix))))) + "\n")
	case *east.Table:
		r.renderTable(n, prefix)
	case *ast.HTMLBlock:
		for i := range n.Lines().Len() {
			seg := n.Lines().At(i)
			r.writeString(prefix + string(seg.Value(r.src)))
		}
	default:
		r.renderBlocks(node, prefix)
	}
}

func (r *mdRenderer) renderList(n *ast.List, prefix string) {
	idx := n.Start
	for item := n.FirstChild(); item != nil; item = item.NextSibling() {
		if r.overflow {
			return
		}
		marker := "• "
		if n.IsOrdered() {
			marker = fmt.Sprintf("%d. ", idx)
			idx++
		}
		indent := prefix + strings.Repeat(" ", len([]rune(marker)))
		sub := &mdRenderer{
			src:     r.src,
			colored: r.colored,
			width:   max(20, r.width-len([]rune(indent))),
			budget:  max(0, r.budget-r.out.Len()),
		}
		sub.renderBlocks(item, "")
		if sub.overflow {
			r.overflow = true
			return
		}
		lines := strings.Split(strings.TrimRight(sub.out.String(), "\n"), "\n")
		for i, line := range lines {
			if r.overflow {
				return
			}
			if i == 0 {
				r.writeString(prefix + marker + line + "\n")
			} else if line == "" {
				if prefix != "" {
					r.writeString(strings.TrimRight(prefix, " "))
				}
				r.writeNewline()
			} else {
				r.writeString(indent + line + "\n")
			}
		}
	}
}

func (r *mdRenderer) renderCodeLines(node ast.Node, prefix string) {
	lines := node.Lines()
	for i := range lines.Len() {
		if r.overflow {
			return
		}
		seg := lines.At(i)
		line := strings.TrimRight(string(seg.Value(r.src)), "\r\n")
		if r.colored {
			var ok bool
			line, ok = highlightCodeLine(line, max(0, r.budget-r.out.Len()))
			if !ok {
				r.overflow = true
				return
			}
		}
		r.writeString(prefix + "  " + line + "\n")
	}
}

// highlightCodeLine applies standard ANSI blue (\x1b[34m) to language keywords within limit bytes,
// avoiding bright 256/truecolor slots so light and dark terminals stay readable.
func highlightCodeLine(line string, limit int) (string, bool) {
	var b strings.Builder
	b.Grow(min(len(line), limit))
	write := func(s string) bool {
		if b.Len()+len(s) > limit {
			return false
		}
		b.WriteString(s)
		return true
	}
	for i := 0; i < len(line); {
		if isIdentStart(line[i]) {
			start := i
			i++
			for i < len(line) && isIdentPart(line[i]) {
				i++
			}
			word := line[start:i]
			if codeKeywords[word] {
				if !write(ansiBlue + word + ansiReset) {
					return "", false
				}
			} else if !write(word) {
				return "", false
			}
			continue
		}
		if b.Len()+1 > limit {
			return "", false
		}
		b.WriteByte(line[i])
		i++
	}
	return b.String(), true
}

func isIdentStart(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || b == '_'
}

func isIdentPart(b byte) bool {
	return isIdentStart(b) || (b >= '0' && b <= '9')
}

func (r *mdRenderer) writePrefixedLines(content, prefix string) {
	if !strings.ContainsRune(content, '\n') {
		r.writeString(prefix + content + "\n")
		return
	}
	var active []string
	for line := range strings.SplitSeq(content, "\n") {
		if r.overflow {
			return
		}
		if line == "" {
			if prefix != "" {
				r.writeString(strings.TrimRight(prefix, " "))
			}
			r.writeNewline()
			continue
		}
		r.writeString(prefix + strings.Join(active, "") + line)
		active = updateSGR(active, line)
		if len(active) > 0 {
			r.writeString(ansiReset)
		}
		r.writeNewline()
	}
}

func (r *mdRenderer) renderTable(tbl *east.Table, prefix string) {
	for row := tbl.FirstChild(); row != nil; row = row.NextSibling() {
		if r.overflow {
			return
		}
		before := r.tempBytes
		writeRow := func(dst *strings.Builder) {
			first := true
			for cell := row.FirstChild(); cell != nil; cell = cell.NextSibling() {
				if r.overflow {
					return
				}
				if !first {
					r.writeBuf(dst, " | ")
				}
				first = false
				cellText := strings.ReplaceAll(r.inlineText(cell, false), "\n", " ")
				r.writeBuf(dst, cellText)
			}
		}
		var b strings.Builder
		if _, isHeader := row.(*east.TableHeader); isHeader {
			r.writeStyled(&b, ansiBold, writeRow)
		} else {
			writeRow(&b)
		}
		r.tempBytes = before
		r.writeString(prefix + b.String() + "\n")
	}
}

func (r *mdRenderer) inlineText(parent ast.Node, keepLinks bool) string {
	var b strings.Builder
	before := r.tempBytes
	r.writeInlineChildren(&b, parent, keepLinks)
	r.tempBytes = before
	return b.String()
}

func (r *mdRenderer) writeStyled(b *strings.Builder, code string, fn func(*strings.Builder)) {
	if r.overflow {
		return
	}
	if !r.colored || slices.Contains(r.styles, code) {
		fn(b)
		return
	}
	var sub strings.Builder
	before := r.tempBytes
	r.styles = append(r.styles, code)
	fn(&sub)
	r.styles = r.styles[:len(r.styles)-1]
	r.tempBytes = before
	if r.overflow || sub.Len() == 0 {
		return
	}
	r.writeBuf(b, code)
	r.writeBuf(b, sub.String())
	r.writeBuf(b, ansiReset)
	for _, s := range r.styles {
		r.writeBuf(b, s)
	}
}

func (r *mdRenderer) writeInlineChildren(b *strings.Builder, parent ast.Node, keepLinks bool) {
	for child := parent.FirstChild(); child != nil; child = child.NextSibling() {
		if r.overflow {
			return
		}
		r.writeInlineNode(b, child, keepLinks)
	}
}

func (r *mdRenderer) writeInlineNode(b *strings.Builder, child ast.Node, keepLinks bool) {
	if r.overflow {
		return
	}
	switch n := child.(type) {
	case *ast.Text:
		r.writeBuf(b, html.UnescapeString(string(n.Segment.Value(r.src))))
		if n.HardLineBreak() {
			r.writeBuf(b, "\n")
		} else if n.SoftLineBreak() {
			r.writeBuf(b, " ")
		}
	case *ast.String:
		r.writeBuf(b, html.UnescapeString(string(n.Value)))
	case *ast.CodeSpan:
		code := r.codeSpanText(n)
		r.writeStyled(b, ansiBlue, func(dst *strings.Builder) {
			r.writeBuf(dst, code)
		})
	case *ast.Emphasis:
		code := ansiItalic
		if n.Level >= 2 {
			code = ansiBold
		}
		r.writeStyled(b, code, func(dst *strings.Builder) {
			r.writeInlineChildren(dst, n, keepLinks)
		})
	case *east.TaskCheckBox:
		if n.IsChecked {
			r.writeBuf(b, "[x] ")
		} else {
			r.writeBuf(b, "[ ] ")
		}
	case *east.Strikethrough:
		if r.colored {
			r.writeStyled(b, ansiStrike, func(dst *strings.Builder) {
				r.writeInlineChildren(dst, n, keepLinks)
			})
		} else {
			r.writeBuf(b, "~~")
			r.writeInlineChildren(b, n, keepLinks)
			r.writeBuf(b, "~~")
		}
	case *ast.Link:
		inner := r.inlineText(n, keepLinks)
		r.writeBuf(b, inner)
		if keepLinks {
			dest := string(n.Destination)
			if dest != "" && dest != inner {
				r.writeBuf(b, " ("+dest+")")
			}
		}
	case *ast.AutoLink:
		r.writeBuf(b, string(n.URL(r.src)))
	case *ast.Image:
		r.writeBuf(b, r.inlineText(n, keepLinks))
	case *ast.RawHTML:
		for i := range n.Segments.Len() {
			if r.overflow {
				return
			}
			seg := n.Segments.At(i)
			r.writeBuf(b, html.UnescapeString(string(seg.Value(r.src))))
		}
	default:
		r.writeInlineChildren(b, child, keepLinks)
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
