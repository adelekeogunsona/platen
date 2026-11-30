package markdown

import (
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/egoist/mygo/ui"
	md "github.com/egoist/mygo/ui/markdown"
	"github.com/egoist/mygo/ui/markdown/parser"
	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"platen/internal/ui/icons"
	"platen/internal/ui/theme"
)

// Raw HTML in Markdown draws as GitHub shows it. The rendered view applies
// the formatting tags within text itself (<b>, <kbd>, <sub>, <br> and the
// like); inlineHTML turns the other tags within text into Markdown, and
// htmlView draws blocks of HTML from the elements of layout and text that
// GitHub keeps. Scripts, styles, forms and embeds draw nothing.

// formatTags are the tags within text that the rendered view applies.
var formatTags = map[string]bool{
	"b": true, "strong": true, "i": true, "em": true, "u": true, "ins": true, "s": true, "del": true, "strike": true,
	"code": true, "kbd": true, "samp": true, "mark": true, "sub": true, "sup": true, "small": true, "br": true,
}

// inlineTags are the elements that flow within a line of text.
var inlineTags = map[atom.Atom]bool{
	atom.A: true, atom.Abbr: true, atom.B: true, atom.Bdi: true, atom.Bdo: true, atom.Br: true, atom.Cite: true,
	atom.Code: true, atom.Del: true, atom.Dfn: true, atom.Em: true, atom.Font: true, atom.I: true, atom.Img: true,
	atom.Ins: true, atom.Kbd: true, atom.Label: true, atom.Mark: true, atom.Picture: true, atom.Q: true, atom.S: true,
	atom.Samp: true, atom.Small: true, atom.Span: true, atom.Strike: true, atom.Strong: true, atom.Sub: true,
	atom.Sup: true, atom.Time: true, atom.Tt: true, atom.U: true, atom.Var: true, atom.Wbr: true,
}

// hiddenTags draw nothing, their content included.
var hiddenTags = map[atom.Atom]bool{
	atom.Script: true, atom.Style: true, atom.Template: true, atom.Noscript: true, atom.Iframe: true, atom.Object: true,
	atom.Embed: true, atom.Head: true, atom.Title: true, atom.Meta: true, atom.Link: true, atom.Base: true, atom.Form: true,
	atom.Input: true, atom.Button: true, atom.Select: true, atom.Textarea: true, atom.Svg: true, atom.Math: true,
	atom.Audio: true, atom.Video: true, atom.Canvas: true,
}

type edit struct {
	start, end int
	text       string
}

// inlineHTML returns src with the raw HTML within paragraphs, headings and
// table cells written as Markdown: <a href> as links, <img> as images, the
// formatting tags kept, and comments and other tags dropped. Each line
// stays on its line, so lines of the result are lines of src.
func inlineHTML(src string) string {
	if !strings.Contains(src, "<") {
		return src
	}
	d := parser.Parse(src)
	var edits []edit
	for i := 1; i < d.Len(); i++ {
		switch d.Block(i).Kind {
		case parser.Paragraph, parser.Heading, parser.TableCell:
		default:
			continue
		}
		var links []int
		var dests []string
		for _, x := range d.Inlines(i) {
			if x.Kind != parser.HTML {
				continue
			}
			keep := strings.Repeat("\n", strings.Count(x.Text, "\n"))
			name, closing, attrs := htmlTag(x.Text)
			switch {
			case formatTags[name]:
				continue
			case name == "a" && !closing:
				links, dests = append(links, len(edits)), append(dests, attrs["href"])
				open := ""
				if attrs["href"] != "" {
					open = "["
				}
				edits = append(edits, edit{x.Start, x.End, open + keep})
			case name == "a":
				text := ""
				if n := len(links); n > 0 {
					if dests[n-1] != "" {
						text = "](" + mdDest(dests[n-1]) + ")"
					}
					links, dests = links[:n-1], dests[:n-1]
				}
				edits = append(edits, edit{x.Start, x.End, text + keep})
			case name == "img" && attrs["src"] != "":
				edits = append(edits, edit{x.Start, x.End, "![" + mdEscape(attrs["alt"]) + "](" + mdDest(attrs["src"]) + ")" + keep})
			default:
				edits = append(edits, edit{x.Start, x.End, keep})
			}
		}
		for _, k := range links {
			edits[k].text = strings.TrimPrefix(edits[k].text, "[")
		}
	}
	if len(edits) == 0 {
		return src
	}
	slices.SortFunc(edits, func(a, b edit) int { return a.start - b.start })
	var out strings.Builder
	at := 0
	for _, e := range edits {
		if e.start < at {
			continue
		}
		out.WriteString(src[at:e.start])
		out.WriteString(e.text)
		at = e.end
	}
	out.WriteString(src[at:])
	return out.String()
}

// htmlTag reads one tag: its name in lower case, whether it closes an
// element, and its attributes. A comment has no name.
func htmlTag(text string) (name string, closing bool, attrs map[string]string) {
	z := html.NewTokenizer(strings.NewReader(text))
	tt := z.Next()
	if tt != html.StartTagToken && tt != html.EndTagToken && tt != html.SelfClosingTagToken {
		return "", false, nil
	}
	tok := z.Token()
	attrs = map[string]string{}
	for _, a := range tok.Attr {
		attrs[a.Key] = a.Val
	}
	return tok.Data, tt == html.EndTagToken, attrs
}

// mdEscape escapes the ASCII punctuation of text, so Markdown shows it as
// written.
func mdEscape(text string) string {
	var b strings.Builder
	for _, r := range text {
		if r < 128 && strings.ContainsRune("\\`*_{}[]<>()#+-.!|~&\"'", r) {
			b.WriteByte('\\')
		}
		b.WriteRune(r)
	}
	return b.String()
}

// mdDest writes a link destination between < and >, which allows spaces
// and parentheses.
func mdDest(dest string) string {
	r := strings.NewReplacer("<", "%3C", ">", "%3E", "\n", "")
	return "<" + r.Replace(strings.TrimSpace(dest)) + ">"
}

// htmlImage is an image of a block of HTML, loading or loaded.
type htmlImage struct {
	mu   sync.Mutex
	src  ui.ImageSource
	done bool
}

// htmlImages loads the images of blocks of HTML, each once.
type htmlImages struct {
	mu sync.Mutex
	m  map[string]*htmlImage
}

// get returns the image at url once loaded, starting to load it with load
// the first time.
func (s *htmlImages) get(c *ui.Context, load func(string) (ui.ImageSource, error), url string) (ui.ImageSource, bool) {
	s.mu.Lock()
	if s.m == nil {
		s.m = map[string]*htmlImage{}
	}
	e, ok := s.m[url]
	if !ok {
		e = &htmlImage{}
		s.m[url] = e
		services := c.Services()
		go func() {
			src, _ := load(url)
			e.mu.Lock()
			e.src, e.done = src, true
			e.mu.Unlock()
			services.Invalidate()
		}()
	}
	s.mu.Unlock()
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.src, e.done
}

// prune drops the images whose URLs are missing from text, as those of an
// <img> tag the user is still typing.
func (s *htmlImages) prune(text string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for url := range s.m {
		if !strings.Contains(text, url) && !strings.Contains(text, html.EscapeString(url)) {
			delete(s.m, url)
		}
	}
}

func (s *htmlImages) reset() {
	s.mu.Lock()
	s.m = nil
	s.mu.Unlock()
}

// parseHTML parses a block of HTML as the content of a body.
func parseHTML(src string) []*html.Node {
	nodes, err := html.ParseFragment(strings.NewReader(src), &html.Node{Type: html.ElementNode, Data: "body", DataAtom: atom.Body})
	if err != nil {
		return nil
	}
	return nodes
}

// htmlDraws reports whether a block of HTML draws anything: one of a
// comment or a closing tag alone draws nothing.
func htmlDraws(src string) bool {
	var draws func(n *html.Node) bool
	draws = func(n *html.Node) bool {
		switch {
		case n.Type == html.TextNode:
			return strings.TrimSpace(n.Data) != ""
		case n.Type != html.ElementNode || hiddenTags[n.DataAtom]:
			return false
		case n.DataAtom == atom.Img || n.DataAtom == atom.Hr:
			return true
		}
		for k := n.FirstChild; k != nil; k = k.NextSibling {
			if draws(k) {
				return true
			}
		}
		return false
	}
	return slices.ContainsFunc(parseHTML(src), draws)
}

// htmlHook draws blocks of HTML for the rendered view of options o.
func (v *Viewer) htmlHook(o *md.Options) func(c *ui.Context, src string) {
	return func(c *ui.Context, src string) {
		h := &htmlView{v: v, o: o, th: o.Theme, key: src}
		h.blocks(c, parseHTML(src), ui.Start)
	}
}

// htmlView draws one block of HTML.
type htmlView struct {
	v   *Viewer
	o   *md.Options
	th  *md.Theme
	key string
	// details counts the <details> elements drawn, for their keys.
	details int
}

func (h *htmlView) em(v float32) float32 { return h.th.FontSize * v }

// px scales a length in CSS pixels by the view's zoom.
func (h *htmlView) px(v float32) float32 { return v * h.th.FontSize / theme.TextProse }

// blocks draws nodes in a column: each run of text and inline elements as
// a paragraph, the other elements as blocks.
func (h *htmlView) blocks(c *ui.Context, nodes []*html.Node, align ui.Align) {
	var run []*html.Node
	flush := func() {
		if len(run) > 0 {
			h.inline(c, run, align)
			run = run[:0]
		}
	}
	for _, n := range nodes {
		switch {
		case n.Type == html.TextNode, n.Type == html.ElementNode && inlineTags[n.DataAtom]:
			run = append(run, n)
		case n.Type == html.ElementNode:
			flush()
			h.block(c, n, align)
		}
	}
	flush()
}

func children(n *html.Node) []*html.Node {
	var out []*html.Node
	for k := n.FirstChild; k != nil; k = k.NextSibling {
		out = append(out, k)
	}
	return out
}

func attr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

// alignOf is the alignment an element's align attribute sets, or align.
func alignOf(n *html.Node, align ui.Align) ui.Align {
	if n.DataAtom == atom.Center {
		return ui.Center
	}
	switch strings.ToLower(attr(n, "align")) {
	case "center", "middle":
		return ui.Center
	case "right", "end":
		return ui.End
	case "left", "start":
		return ui.Start
	}
	return align
}

// column is a column of blocks across the view, its text aligned.
func (h *htmlView) column(c *ui.Context, align ui.Align) ui.Element {
	return ui.Column(c).AlignSelf(ui.Stretch).Gap(h.em(h.th.BlockSpacing)).TextAlign(align)
}

// markdown draws Markdown that a block of HTML stands for.
func (h *htmlView) markdown(c *ui.Context, src string, align ui.Align) {
	if strings.TrimSpace(src) == "" {
		return
	}
	h.column(c, align).Children(func() { md.View(c, src, h.o) })
}

func (h *htmlView) block(c *ui.Context, n *html.Node, align ui.Align) {
	if hiddenTags[n.DataAtom] {
		return
	}
	align = alignOf(n, align)
	switch n.DataAtom {
	case atom.H1, atom.H2, atom.H3, atom.H4, atom.H5, atom.H6:
		level := int(n.Data[1] - '0')
		h.markdown(c, strings.Repeat("#", level)+" "+inlineMarkdown(children(n)), align)
	case atom.Ul, atom.Ol:
		var b strings.Builder
		listMarkdown(&b, n, "")
		h.markdown(c, b.String(), align)
	case atom.Pre:
		h.markdown(c, fence(textOf(n)), align)
	case atom.Hr:
		h.markdown(c, "---", align)
	case atom.Table:
		h.markdown(c, tableMarkdown(n), align)
	case atom.Blockquote:
		ui.Row(c).AlignSelf(ui.Stretch).AlignItems(ui.Stretch).Children(func() {
			ui.Box(c).Width(h.th.QuoteBarWidth).Shrink(0).Background(h.th.QuoteBar)
			ui.Column(c).Grow(1).MinWidth(0).Padding(0, 0, 0, h.em(1)).TextColor(h.th.QuoteText).Children(func() {
				h.blocks(c, children(n), align)
			})
		})
	case atom.Details:
		h.detailsBlock(c, n, align)
	default:
		h.column(c, align).Children(func() { h.blocks(c, children(n), align) })
	}
}

// detailsBlock draws <details> with its summary as a line that opens and
// closes the rest. Content that follows in Markdown blocks of its own
// shows, as the summary then holds nothing.
func (h *htmlView) detailsBlock(c *ui.Context, n *html.Node, align ui.Align) {
	var summary *html.Node
	var rest []*html.Node
	for _, k := range children(n) {
		if k.DataAtom == atom.Summary && summary == nil {
			summary = k
		} else {
			rest = append(rest, k)
		}
	}
	h.details++
	key := h.key + "#" + strconv.Itoa(h.details)
	folds := slices.ContainsFunc(rest, func(k *html.Node) bool { return k.Type == html.ElementNode || strings.TrimSpace(k.Data) != "" })
	open := !folds || h.v.opened[key] || attr(n, "open") != "" && !h.v.closed[key]
	label := "Details"
	if summary != nil {
		label = strings.TrimSpace(textOf(summary))
	}
	h.column(c, align).Children(func() {
		row := ui.ButtonBase(c.Key(key)).AlignSelf(ui.Start).Gap(h.em(0.35)).AlignItems(ui.Center).Label(label)
		if folds {
			row.Cursor(ui.CursorPointer)
		}
		row.Children(func() {
			icon := icons.ChevronRight
			if open {
				icon = icons.ChevronDown
			}
			icons.Icon(c, icon, h.em(1)).TextColor(h.th.Muted)
			text := label
			if summary != nil {
				text = inlineMarkdown(children(summary))
			}
			ui.Column(c).MinWidth(0).Children(func() { md.View(c, text, h.o) })
		})
		if row.Clicked() && folds {
			h.v.toggleDetails(key, open)
		}
		if open && folds {
			h.blocks(c, rest, align)
		}
	})
}

// toggleDetails opens or closes the <details> of key.
func (v *Viewer) toggleDetails(key string, open bool) {
	if v.opened == nil {
		v.opened, v.closed = map[string]bool{}, map[string]bool{}
	}
	v.opened[key], v.closed[key] = !open, open
}

// inline draws a run of text and inline elements: images alone in a row
// at the sizes their attributes give, else a paragraph.
func (h *htmlView) inline(c *ui.Context, run []*html.Node, align ui.Align) {
	if imgs := images(run); imgs != nil {
		h.images(c, imgs, align)
		return
	}
	h.markdown(c, inlineMarkdown(run), align)
}

// linkedImage is an <img>, and the link around it.
type linkedImage struct {
	img  *html.Node
	href string
}

// images returns the images of a run of images alone, with the links,
// <picture> elements and line breaks around them, or nil.
func images(run []*html.Node) []linkedImage {
	var out []linkedImage
	var walk func(n *html.Node, href string) bool
	walk = func(n *html.Node, href string) bool {
		switch {
		case n.Type == html.TextNode:
			return strings.TrimSpace(n.Data) == ""
		case n.Type != html.ElementNode:
			return true
		case n.DataAtom == atom.Img:
			out = append(out, linkedImage{n, href})
			return true
		case n.DataAtom == atom.Br, n.DataAtom == atom.Source:
			return true
		case n.DataAtom == atom.A:
			href = attr(n, "href")
		case n.DataAtom != atom.Picture:
			return false
		}
		for k := n.FirstChild; k != nil; k = k.NextSibling {
			if !walk(k, href) {
				return false
			}
		}
		return true
	}
	for _, n := range run {
		if !walk(n, "") {
			return nil
		}
	}
	return out
}

// images draws images in a row that wraps, each at its width and height
// attributes, or as large as it is, at most as wide as the view.
func (h *htmlView) images(c *ui.Context, imgs []linkedImage, align ui.Align) {
	row := ui.Row(c).Wrap().Gap(h.em(0.25)).AlignSelf(ui.Stretch).AlignItems(ui.Center).Justify(align)
	row.Children(func() {
		for k, li := range imgs {
			if li.href == "" {
				h.image(c, li.img)
				continue
			}
			href := li.href
			link := ui.ButtonBase(c.Key(k)).Cursor(ui.CursorPointer).Label(href).Tooltip(href)
			link.Children(func() { h.image(c, li.img) })
			if link.Clicked() && h.o.OnLink != nil {
				h.o.OnLink(href)
			}
		}
	})
}

func (h *htmlView) image(c *ui.Context, n *html.Node) {
	alt, url := attr(n, "alt"), attr(n, "src")
	var src ui.ImageSource
	if h.o.LoadImage != nil && url != "" {
		src, _ = h.v.htmlImages.get(c, h.o.LoadImage, url)
	}
	if src == nil {
		label := alt
		if label == "" {
			label = "Image"
		}
		ph := ui.Row(c).Padding(h.em(0.5), h.em(0.75)).Radius(h.em(0.3)).Background(h.th.CodeBackground)
		ph.Role(ui.RoleImage).Label(alt)
		ph.Children(func() { ui.Text(c, label).TextColor(h.th.Muted).FontSize(h.em(0.875)) })
		return
	}
	var iw, ih float32
	switch s := src.(type) {
	case *ui.Bitmap:
		w, hh := s.Size()
		iw, ih = float32(w), float32(hh)
	case *ui.SVG:
		iw, ih = s.Size()
	}
	w, hh := length(attr(n, "width")), length(attr(n, "height"))
	switch {
	case w > 0 && hh == 0 && iw > 0:
		hh = w * ih / iw
	case hh > 0 && w == 0 && ih > 0:
		w = hh * iw / ih
	case w == 0 && hh == 0:
		w, hh = iw, ih
	}
	img := ui.Image(c, src).MaxWidthPercent(100).Label(alt)
	if w > 0 {
		img.Width(h.px(w))
	}
	if w > 0 && hh > 0 {
		img.AspectRatio(w / hh)
	}
	if title := attr(n, "title"); title != "" {
		img.Tooltip(title)
	}
}

// length reads a length attribute in CSS pixels, as "96" or "96px": 0 for
// none or a percentage.
func length(v string) float32 {
	f, err := strconv.ParseFloat(strings.TrimSuffix(strings.TrimSpace(v), "px"), 32)
	if err != nil || f < 0 {
		return 0
	}
	return float32(f)
}

// textOf is the text of n and its descendants, as written.
func textOf(n *html.Node) string {
	var b strings.Builder
	var walk func(n *html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.TextNode {
			b.WriteString(n.Data)
		}
		if n.Type == html.ElementNode && n.DataAtom == atom.Br {
			b.WriteByte('\n')
		}
		for k := n.FirstChild; k != nil; k = k.NextSibling {
			walk(k)
		}
	}
	walk(n)
	return b.String()
}

// fence writes code as a fenced code block, its fence longer than any run
// of backticks in it.
func fence(code string) string {
	code = strings.TrimPrefix(code, "\n")
	n, run := 3, 0
	for _, r := range code {
		if r == '`' {
			run++
			n = max(n, run+1)
		} else {
			run = 0
		}
	}
	f := strings.Repeat("`", n)
	return f + "\n" + strings.TrimRight(code, "\n") + "\n" + f
}

// inlineMarkdown writes text and inline elements as one line of Markdown:
// the text escaped and its white space collapsed, links and images in
// Markdown, the formatting tags as they are.
func inlineMarkdown(nodes []*html.Node) string {
	var b strings.Builder
	for _, n := range nodes {
		writeInline(&b, n)
	}
	return breaks.Replace(strings.TrimSpace(b.String()))
}

// breaks removes the white space around line breaks.
var breaks = strings.NewReplacer(" <br> ", "<br>", " <br>", "<br>", "<br> ", "<br>")

func writeInline(b *strings.Builder, n *html.Node) {
	if n.Type == html.TextNode {
		t := n.Data
		words := strings.Join(strings.Fields(t), " ")
		if t != strings.TrimLeft(t, " \t\r\n") {
			b.WriteByte(' ')
		}
		if words != "" {
			b.WriteString(mdEscape(words))
			if t != strings.TrimRight(t, " \t\r\n") {
				b.WriteByte(' ')
			}
		}
		return
	}
	if n.Type != html.ElementNode || hiddenTags[n.DataAtom] {
		return
	}
	inner := func() {
		for k := n.FirstChild; k != nil; k = k.NextSibling {
			writeInline(b, k)
		}
	}
	switch tag := n.Data; {
	case n.DataAtom == atom.A && attr(n, "href") != "":
		b.WriteByte('[')
		inner()
		b.WriteString("](" + mdDest(attr(n, "href")) + ")")
	case n.DataAtom == atom.Img:
		if src := attr(n, "src"); src != "" {
			b.WriteString("![" + mdEscape(attr(n, "alt")) + "](" + mdDest(src) + ")")
		}
	case n.DataAtom == atom.Br:
		b.WriteString("<br>")
	case n.DataAtom == atom.Tt:
		b.WriteString("<code>")
		inner()
		b.WriteString("</code>")
	case formatTags[tag]:
		b.WriteString("<" + tag + ">")
		inner()
		b.WriteString("</" + tag + ">")
	default:
		inner()
	}
}

// listMarkdown writes a <ul> or <ol> as a Markdown list, its nested lists
// indented under their items.
func listMarkdown(b *strings.Builder, list *html.Node, indent string) {
	num := 1
	if s, err := strconv.Atoi(attr(list, "start")); err == nil {
		num = s
	}
	for li := list.FirstChild; li != nil; li = li.NextSibling {
		if li.DataAtom != atom.Li {
			continue
		}
		marker := "- "
		if list.DataAtom == atom.Ol {
			marker = strconv.Itoa(num) + ". "
			num++
		}
		var text []*html.Node
		var nested []*html.Node
		for k := li.FirstChild; k != nil; k = k.NextSibling {
			if k.DataAtom == atom.Ul || k.DataAtom == atom.Ol {
				nested = append(nested, k)
			} else {
				text = append(text, k)
			}
		}
		b.WriteString(indent + marker + inlineMarkdown(text) + "\n")
		for _, sub := range nested {
			listMarkdown(b, sub, indent+strings.Repeat(" ", len(marker)))
		}
	}
}

// tableMarkdown writes a <table> as a Markdown table, its first row the
// header.
func tableMarkdown(table *html.Node) string {
	var rows [][]string
	var walk func(n *html.Node)
	walk = func(n *html.Node) {
		for k := n.FirstChild; k != nil; k = k.NextSibling {
			switch k.DataAtom {
			case atom.Tr:
				var row []string
				for cell := k.FirstChild; cell != nil; cell = cell.NextSibling {
					if cell.DataAtom == atom.Td || cell.DataAtom == atom.Th {
						row = append(row, strings.ReplaceAll(inlineMarkdown(children(cell)), "|", "\\|"))
					}
				}
				rows = append(rows, row)
			case atom.Thead, atom.Tbody, atom.Tfoot:
				walk(k)
			}
		}
	}
	walk(table)
	cols := 0
	for _, r := range rows {
		cols = max(cols, len(r))
	}
	if cols == 0 {
		return ""
	}
	var b strings.Builder
	line := func(cells []string) {
		b.WriteByte('|')
		for i := range cols {
			cell := " "
			if i < len(cells) {
				cell = " " + cells[i] + " "
			}
			b.WriteString(cell + "|")
		}
		b.WriteByte('\n')
	}
	line(rows[0])
	b.WriteString("|" + strings.Repeat(" --- |", cols) + "\n")
	for _, r := range rows[1:] {
		line(r)
	}
	return b.String()
}
