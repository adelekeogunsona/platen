package markdown

import (
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	md "github.com/egoist/mygo/ui/markdown"
	"github.com/egoist/mygo/ui/markdown/parser"

	"platen/internal/ui/icons"
	"platen/internal/ui/theme"
)

// live is the editable preview: the Markdown's text, its marks hidden and
// its blocks drawn as they read, but on the lines with a caret, whose
// source shows to edit.
type live struct {
	doc *parser.Document
	// key is what the shown replacements were made for: the text's
	// version, the caret lines, the zoom and the column width.
	key liveKey
	// heights are the measured heights of the tables and images drawn in
	// place of their source, by the offset of their block.
	heights  map[int]float32
	measured int // counts the changes of heights
	links    []link
	width    float32
	// placed is set once a press or a key moves the caret: until then the
	// caret of a file just opened shows no line's source.
	placed bool
	// table is a rendered view's hooks for the tables drawn in place.
	table md.Options
}

type liveKey struct {
	version uint64
	carets  string
	zoom    float64
	width   float32
	heights int
	tokens  *theme.Tokens
}

type link struct {
	start, end int
	dest       string
}

// headingSizes are the font sizes of headings of levels 1 to 6.
var headingSizes = [6]float32{theme.Text2XL, theme.TextXL, theme.TextLG, theme.TextProse, theme.TextProse, theme.TextProse}

// applyLive sets the replacements, line styles and backgrounds of the live
// preview, when the text, the carets or the layout changed.
func (v *Viewer) applyLive(c *ui.Context) {
	l := &v.live
	st := v.ed.St
	buf := st.Buffer
	t := theme.T()
	carets := map[int]bool{}
	caretsKey := ""
	if l.placed {
		carets, caretsKey = caretLines(st), caretKey(st)
	}
	key := liveKey{version: buf.Version(), carets: caretsKey, zoom: v.ed.Scale(), width: l.width, heights: l.measured, tokens: t}
	if key == l.key {
		return
	}
	if l.doc == nil {
		l.doc = parser.Parse("")
	}
	if key.version != l.key.version || l.key.version == 0 {
		l.doc.Set(buf.String())
	}
	l.key = key
	b := &builder{v: v, t: t, buf: buf, carets: carets, zoom: float32(v.ed.Scale())}
	b.blocks()
	l.links = b.links
	st.SetReplacements(b.repls)
	st.SetLineStyles(b.styles)
	st.LineBackgrounds = b.lines
	st.TextBackgrounds = b.texts
	c.Invalidate()
}

func caretLines(st *editor.State) map[int]bool {
	b := st.Buffer
	out := map[int]bool{}
	for _, s := range st.Selections() {
		for line := b.Pos(s.Start()).Line; line <= b.Pos(s.End()).Line; line++ {
			out[line] = true
		}
	}
	return out
}

func caretKey(st *editor.State) string {
	var out []byte
	b := st.Buffer
	for _, s := range st.Selections() {
		out = strconv.AppendInt(out, int64(b.Pos(s.Start()).Line), 10)
		out = append(out, '-')
		out = strconv.AppendInt(out, int64(b.Pos(s.End()).Line), 10)
		out = append(out, ',')
	}
	return string(out)
}

// builder collects what the live preview shows for one version of the
// text.
type builder struct {
	v      *Viewer
	t      *theme.Tokens
	buf    *editor.Buffer
	carets map[int]bool
	zoom   float32

	repls  []editor.Replacement
	styles []editor.LineStyle
	lines  []editor.LineBackground
	texts  []editor.TextBackground
	links  []link
	// anchors are the <a> tags open in the paragraph being built.
	anchors []link
}

func (b *builder) line(offset int) int { return b.buf.Pos(offset).Line }

// editing reports whether a caret is on a line from first to last.
func (b *builder) editing(first, last int) bool {
	for i := first; i <= last; i++ {
		if b.carets[i] {
			return true
		}
	}
	return false
}

func (b *builder) hide(start, end int) {
	b.repls = append(b.repls, editor.Replacement{Start: start, End: end})
}

func (b *builder) blocks() {
	d := b.v.live.doc
	for i := 1; i < d.Len(); i++ {
		blk := d.Block(i)
		first, last := b.line(blk.Start), b.line(max(blk.Start, blk.End-1))
		switch blk.Kind {
		case parser.Heading:
			if !b.formatted(i, blk, first, last) {
				b.heading(i, blk, first, last)
			}
		case parser.Paragraph:
			if !b.image(i, blk, first, last) && !b.formatted(i, blk, first, last) {
				b.inlines(i)
			}
		case parser.CodeBlock:
			b.codeBlock(i, blk, first, last)
		case parser.ThematicBreak:
			b.rule(blk, first)
		case parser.Quote:
			b.quote(first, last)
		case parser.Item:
			b.item(blk, first)
		case parser.Table:
			b.table(blk, first, last)
			i = blk.Next - 1
		case parser.HTMLBlock:
			b.html(blk, first, last)
		}
	}
}

func (b *builder) heading(i int, blk *parser.Block, first, last int) {
	size := headingSizes[blk.Level-1] * b.zoom
	for line := first; line <= last; line++ {
		b.styles = append(b.styles, editor.LineStyle{Line: line, Font: ui.Font{Size: size, Weight: 600}, LineHeight: 1.6})
	}
	text := b.buf.Line(first)
	if strings.HasPrefix(strings.TrimLeft(text, " "), "#") && !b.carets[first] {
		n := len(text) - len(strings.TrimLeft(text, " #"))
		start := b.buf.Offset(editor.Pos{Line: first})
		b.hide(start, start+n)
	}
	b.inlines(i)
}

// inlines hides the marks of emphasis, code and links, and tints code.
func (b *builder) inlines(i int) {
	d := b.v.live.doc
	src := d.Source()
	in := d.Inlines(i)
	b.anchors = b.anchors[:0]
	for k := 0; k < len(in); k++ {
		x := in[k]
		show := b.carets[b.line(x.Start)] || b.carets[b.line(max(x.Start, x.End-1))]
		switch x.Kind {
		case parser.Code:
			b.texts = append(b.texts, editor.TextBackground{Start: x.Start, End: x.End, Color: b.t.Code})
			if !show {
				n := run(src, x.Start, '`')
				b.hide(x.Start, x.Start+n)
				b.hide(x.End-n, x.End)
			}
		case parser.Emphasis, parser.Strong, parser.Strikethrough:
			if !show {
				n := 1
				if x.Kind != parser.Emphasis {
					n = min(2, run(src, x.Start, src[x.Start]))
				}
				b.hide(x.Start, x.Start+n)
				b.hide(x.End-n, x.End)
			}
		case parser.HTML:
			b.htmlTag(x, show)
		case parser.Link:
			b.links = append(b.links, link{x.Start, x.End, x.Dest})
			if !show && x.Auto && src[x.Start] == '<' {
				b.hide(x.Start, x.Start+1)
				b.hide(x.End-1, x.End)
			}
			if !show && !x.Auto && src[x.Start] == '[' {
				textEnd := x.Start + 1
				for j := k + 1; j < x.Next && j < len(in); j++ {
					textEnd = max(textEnd, in[j].End)
				}
				b.hide(x.Start, x.Start+1)
				b.hide(textEnd, x.End)
			}
		}
	}
}

// htmlTag hides a tag of inline HTML off the caret lines, and makes the
// text of <a href> a link.
func (b *builder) htmlTag(x parser.Inline, show bool) {
	name, closing, attrs := htmlTag(x.Text)
	switch {
	case name == "a" && !closing:
		b.anchors = append(b.anchors, link{start: x.End, dest: attrs["href"]})
	case name == "a" && len(b.anchors) > 0:
		a := b.anchors[len(b.anchors)-1]
		b.anchors = b.anchors[:len(b.anchors)-1]
		if a.dest != "" {
			b.links = append(b.links, link{a.start, x.Start, a.dest})
		}
	}
	if !show {
		b.hide(x.Start, x.End)
	}
}

// html draws a block of raw HTML rendered in place of its source, but on
// caret lines. Its source hides when it draws nothing, as a comment or a
// closing tag alone.
func (b *builder) html(blk *parser.Block, first, last int) {
	if b.editing(first, last) {
		return
	}
	src := b.v.live.doc.Source()[blk.Start:blk.End]
	if htmlDraws(src) {
		// The row starts one line high and takes the rendering's height once measured.
		b.block(blk, first, last, "HTML", theme.TextProse*b.zoom*theme.LeadingProse)
		return
	}
	start := b.buf.Offset(editor.Pos{Line: first})
	end := b.buf.Offset(editor.Pos{Line: last}) + len(b.buf.Line(last))
	if last+1 < b.buf.LineCount() {
		end++
	}
	b.hide(start, end)
}

// run is how many c start src at i.
func run(src string, i int, c byte) int {
	n := 0
	for i+n < len(src) && src[i+n] == c {
		n++
	}
	return max(n, 1)
}

// codeBlock sets the code on the code ground in the code font, its fences
// hidden but on caret lines, with a copy button on the opening one.
func (b *builder) codeBlock(i int, blk *parser.Block, first, last int) {
	t := b.t
	b.lines = append(b.lines, editor.LineBackground{First: first, Last: last, Color: t.Code})
	font := ui.Font{Family: t.Mono, Size: theme.TextBase * b.zoom}
	for line := first; line <= last; line++ {
		b.styles = append(b.styles, editor.LineStyle{Line: line, Font: font, LineHeight: 1.5})
	}
	if !blk.Fenced {
		return
	}
	code := b.v.live.doc.Lines(i)
	fence := func(line int, button bool) {
		if b.carets[line] || line > last {
			return
		}
		start := b.buf.Offset(editor.Pos{Line: line})
		end := start + len(b.buf.Line(line))
		if end == start {
			return
		}
		r := editor.Replacement{Start: start, End: end}
		if button {
			width := b.v.live.width
			copied := &b.v.copied
			r.Width, r.Interactive, r.Label = width, true, "Copy code"
			r.Content = func(c *ui.Context, e ui.Element, _ editor.Replacement) {
				e.Children(func() { copyButton(c, code, copied, blk.Start) })
			}
		}
		b.repls = append(b.repls, r)
	}
	fence(first, true)
	if text := strings.TrimSpace(b.buf.Line(last)); last > first && (strings.HasPrefix(text, "```") || strings.HasPrefix(text, "~~~")) {
		fence(last, false)
	}
}

// rule draws a thematic break as a line across the column.
func (b *builder) rule(blk *parser.Block, line int) {
	if b.carets[line] {
		return
	}
	start := b.buf.Offset(editor.Pos{Line: line})
	color := b.t.Line
	b.repls = append(b.repls, editor.Replacement{Start: start, End: start + len(b.buf.Line(line)), Width: b.v.live.width, Label: "Rule",
		Content: func(c *ui.Context, e ui.Element, _ editor.Replacement) {
			e.Draw(func(p *ui.Painter, r ui.Rect) { p.Fill(ui.Rect{X: r.X, Y: r.Y + r.H/2, W: r.W, H: 1}, color, 0) })
		}})
}

// quote draws the "> " of each line as the quote's bar.
func (b *builder) quote(first, last int) {
	color := b.t.Line
	for line := first; line <= last; line++ {
		text := b.buf.Line(line)
		n := 0
		for n < len(text) && (text[n] == ' ' || text[n] == '>') {
			n++
		}
		if n == 0 || !strings.Contains(text[:n], ">") || b.carets[line] {
			continue
		}
		start := b.buf.Offset(editor.Pos{Line: line})
		b.repls = append(b.repls, editor.Replacement{Start: start, End: start + n, Width: 16,
			Content: func(c *ui.Context, e ui.Element, _ editor.Replacement) {
				e.Draw(func(p *ui.Painter, r ui.Rect) { p.Fill(ui.Rect{X: r.X, Y: r.Y, W: 3, H: r.H}, color, 0) })
			}})
	}
}

// item draws a bullet as a dot and a task's box as a check box, which a
// click toggles.
func (b *builder) item(blk *parser.Block, line int) {
	text := b.buf.Line(line)
	start := b.buf.Offset(editor.Pos{Line: line})
	at := blk.Start - start
	if at < 0 || at >= len(text) {
		return
	}
	if blk.Task != parser.NoTask {
		open := strings.Index(text[at:], "[")
		if open < 0 || at+open+3 > len(text) {
			return
		}
		end := at + open + 3
		if end < len(text) && text[end] == ' ' {
			end++
		}
		if !b.carets[line] {
			b.repls = append(b.repls, b.checkbox(start+at, start+end, start+at+open+1, blk.Task == parser.Checked))
		}
		return
	}
	if strings.ContainsRune("-*+", rune(text[at])) && !b.carets[line] {
		end := at + 1
		if end < len(text) && text[end] == ' ' {
			end++
		}
		ink := b.t.Ink
		size := theme.TextProse * b.zoom
		b.repls = append(b.repls, editor.Replacement{Start: start + at, End: start + end, Width: size * 1.5, Label: "Bullet",
			Content: func(c *ui.Context, e ui.Element, _ editor.Replacement) {
				e.Draw(func(p *ui.Painter, r ui.Rect) {
					p.Fill(ui.Rect{X: r.X + size*0.4, Y: r.Y + r.H/2 - 3, W: 6, H: 6}, ink, 3)
				})
			}})
	}
}

func (b *builder) checkbox(start, end, mark int, done bool) editor.Replacement {
	t := b.t
	v := b.v
	label := "Not done"
	if done {
		label = "Done"
	}
	return editor.Replacement{Start: start, End: end, Width: 28, Interactive: !v.ed.ReadOnly, Label: label,
		Content: func(c *ui.Context, e ui.Element, r editor.Replacement) {
			e.AlignItems(ui.Center)
			e.Children(func() {
				box := ui.ButtonBase(c).Size(18, 18).Center().Radius(theme.RadiusXS).KeepFocus().
					Cursor(ui.CursorPointer).Label(label).Disabled(v.ed.ReadOnly)
				if done {
					box.Background(t.Accent).TextColor(t.AccentInk)
				} else {
					box.Border(1.5, t.InkFaint)
				}
				box.Children(func() {
					if done {
						icons.IconStroke(c, icons.Check, 12, 2.5)
					}
				})
				if box.Clicked() {
					text := "x"
					if done {
						text = " "
					}
					at := mark + (r.Start - start)
					v.ed.St.Buffer.Edit(editor.Edit{Start: at, End: at + 1, Text: text})
				}
			})
		}}
}

// table draws a table, rendered, in place of its source, on one row as
// high as the table.
func (b *builder) table(blk *parser.Block, first, last int) {
	if b.editing(first, last) {
		font := ui.Font{Family: b.t.Mono, Size: theme.TextBase * b.zoom}
		for line := first; line <= last; line++ {
			b.styles = append(b.styles, editor.LineStyle{Line: line, Font: font, LineHeight: 1.6})
		}
		return
	}
	b.block(blk, first, last, "Table", float32(last-first+1)*36)
}

// image draws a paragraph of one image in place of its source.
func (b *builder) image(i int, blk *parser.Block, first, last int) bool {
	in := b.v.live.doc.Inlines(i)
	if len(in) == 0 || in[0].Kind != parser.Image || in[0].Next != len(in) || b.editing(first, last) {
		return false
	}
	b.block(blk, first, last, "Image", 240)
	return true
}

// formatted draws a top-level paragraph or heading rendered in place of
// its source when its inline HTML formats text or shows images, which the
// editor's lines cannot draw.
func (b *builder) formatted(i int, blk *parser.Block, first, last int) bool {
	if blk.Parent != 0 || b.editing(first, last) {
		return false
	}
	for _, x := range b.v.live.doc.Inlines(i) {
		if x.Kind != parser.HTML {
			continue
		}
		name, _, attrs := htmlTag(x.Text)
		if formatTags[name] || name == "img" && attrs["src"] != "" {
			b.block(blk, first, last, "Text", float32(last-first+1)*theme.TextProse*b.zoom*theme.LeadingProse)
			return true
		}
	}
	return false
}

// block shows Markdown rendered in place of lines first to last, its row
// as high as the rendering was the last time it was measured.
func (b *builder) block(blk *parser.Block, first, last int, label string, guess float32) {
	l := &b.v.live
	src := inlineHTML(l.doc.Source()[blk.Start:blk.End])
	h, ok := l.heights[blk.Start]
	if !ok {
		h = guess
	}
	font := theme.TextProse * b.zoom
	b.styles = append(b.styles, editor.LineStyle{Line: first, LineHeight: (h + 16) / font})
	start := b.buf.Offset(editor.Pos{Line: first})
	end := b.buf.Offset(editor.Pos{Line: last}) + len(b.buf.Line(last))
	v := b.v
	key := blk.Start
	b.repls = append(b.repls, editor.Replacement{Start: start, End: end, Width: l.width, Label: label,
		Content: func(c *ui.Context, e ui.Element, _ editor.Replacement) {
			e.Children(func() {
				// Laid out apart from the row, the rendering takes its own height.
				inner := ui.Column(c).Absolute().Top(0).Left(0).Right(0).Padding(8, 0, 8, 0)
				inner.Children(func() { md.View(c, src, v.tableOptions()) })
				if got := inner.Bounds().H - 16; got > 0 && got != l.heights[key] {
					if l.heights == nil {
						l.heights = map[int]float32{}
					}
					l.heights[key] = got
					l.measured++
					c.Invalidate()
				}
			})
		}})
}

// tableOptions are those of the rendered pieces of the live preview: the
// preview's, at the editor's zoom.
func (v *Viewer) tableOptions() *md.Options {
	o := &v.live.table
	full := v.options(v.ed.Scale())
	o.Theme, o.LoadImage, o.OnLink, o.CodeBlock = full.Theme, full.LoadImage, full.OnLink, full.CodeBlock
	if o.HTML == nil {
		o.HTML = v.htmlHook(o)
	}
	return o
}

// linkAt is the destination of the link at offset.
func (l *live) linkAt(offset int) (string, bool) {
	for _, k := range l.links {
		if offset >= k.start && offset < k.end {
			return k.dest, true
		}
	}
	return "", false
}
