package pdf

import (
	"math"
	"strings"
	"unicode"

	"github.com/egoist/mygo/ui"
)

// textPos is a place between two runes of a page's text.
type textPos struct{ page, index int }

func (a textPos) before(b textPos) bool {
	return a.page < b.page || a.page == b.page && a.index < b.index
}

// selection is the text selected from anchor, where the press started, to
// focus, where the pointer is.
type selection struct {
	anchor, focus textPos
}

func (s selection) empty() bool { return s.anchor == s.focus }

// ordered returns the start and the end of the selection.
func (s selection) ordered() (textPos, textPos) {
	if s.focus.before(s.anchor) {
		return s.focus, s.anchor
	}
	return s.anchor, s.focus
}

// at returns the place nearest the point (x, y), in points from the top
// left, and whether the point is over a rune.
func (t *pageText) at(x, y float64) (int, bool) {
	best, dist := 0, math.Inf(1)
	for k, b := range t.boxes {
		after := x > (b.x1+b.x2)/2
		if x >= b.x1 && x <= b.x2 && y >= b.y1 && y <= b.y2 {
			if after {
				return k + 1, true
			}
			return k, true
		}
		// A point beside a line goes to that line before one above or below.
		dx, dy := max(b.x1-x, 0, x-b.x2), max(b.y1-y, 0, y-b.y2)
		if d := dy*1000 + dx; d < dist {
			best, dist = k, d
			if after {
				best = k + 1
			}
		}
	}
	return best, false
}

// word returns the run of letters and digits, or of other non-space
// runes, around index.
func (t *pageText) word(index int) (int, int) {
	n := len(t.runes)
	if n == 0 {
		return 0, 0
	}
	index = min(index, n-1)
	kind := func(r rune) int {
		switch {
		case unicode.IsSpace(r):
			return 0
		case unicode.IsLetter(r), unicode.IsDigit(r), r == '_':
			return 1
		}
		return 2
	}
	want := kind(t.runes[index])
	start, end := index, index+1
	for start > 0 && kind(t.runes[start-1]) == want {
		start--
	}
	for end < n && kind(t.runes[end]) == want {
		end++
	}
	return start, end
}

// line returns the line of text around index.
func (t *pageText) line(index int) (int, int) {
	n := len(t.runes)
	start, end := min(index, n), min(index, n)
	for start > 0 && t.runes[start-1] != '\n' {
		start--
	}
	for end < n && t.runes[end] != '\n' {
		end++
	}
	return start, end
}

// highlights merges the boxes of runes start to end into one box for
// each run of runes on a line.
func (t *pageText) highlights(start, end int) []popplerRect {
	var out []popplerRect
	end = min(end, len(t.boxes))
	for k := max(start, 0); k < end; k++ {
		b := t.boxes[k]
		if b.x2 <= b.x1 || b.y2 <= b.y1 || t.runes[k] == '\n' {
			continue
		}
		if n := len(out); n > 0 {
			last := &out[n-1]
			if math.Abs(b.y1-last.y1) < 1 && math.Abs(b.y2-last.y2) < 1 && b.x1 >= last.x1-1 {
				last.x2 = max(last.x2, b.x2)
				continue
			}
		}
		out = append(out, b)
	}
	return out
}

// posAt returns the place in the text nearest the point (x, y) of page i,
// in DIPs from the page's top left: a point below or above the page goes
// to the pages there. It is false while that page's text is still read.
func (p *Pages) posAt(i int, x, y, s float32) (textPos, bool) {
	docY := p.top[i] + y
	j := 0
	for k, top := range p.top {
		if top <= docY {
			j = k
		}
	}
	t := p.texts[j]
	if t == nil || len(p.left) != len(p.sizes) {
		return textPos{}, false
	}
	px, py := float64((x+p.left[i]-p.left[j])/s), float64((docY-p.top[j])/s)
	if docY < p.top[0] {
		return textPos{0, 0}, true
	}
	index, _ := t.at(px, py)
	return textPos{j, index}, true
}

// selectInput selects text with presses and drags of the primary button
// on page i: a drag selects from where it starts, a double click a word,
// a triple click a line, and Shift extends the selection.
func (p *Pages) selectInput(i int, s float32) func(ev ui.InputEvent) bool {
	return func(ev ui.InputEvent) bool {
		switch {
		case ev.Kind == ui.InputPointerDown && ev.Button == 0:
			if p.linkAt(i, ev.X, ev.Y, s) {
				// The link's button takes the press.
				return false
			}
			p.wantFocus = true
			if ev.Clicks == 2 && p.OnDoubleClick != nil {
				p.OnDoubleClick(i, float64(ev.X/s), float64(ev.Y/s))
				return true
			}
			pos, ok := p.posAt(i, ev.X, ev.Y, s)
			if !ok {
				return true
			}
			t := p.texts[pos.page]
			switch {
			case ev.Clicks == 2:
				a, b := t.word(pos.index)
				p.sel = selection{textPos{pos.page, a}, textPos{pos.page, b}}
			case ev.Clicks >= 3:
				a, b := t.line(pos.index)
				p.sel = selection{textPos{pos.page, a}, textPos{pos.page, b}}
			case ev.Mods&ui.Shift != 0:
				p.sel.focus = pos
			default:
				p.sel = selection{pos, pos}
			}
			p.dragging = ev.Clicks < 2
			return true
		case ev.Kind == ui.InputPointerMove && p.dragging:
			if pos, ok := p.posAt(i, ev.X, ev.Y, s); ok {
				p.sel.focus = pos
			}
			return true
		case ev.Kind == ui.InputPointerUp && ev.Button == 0:
			p.dragging = false
			return true
		}
		return false
	}
}

// linkAt reports whether the point (x, y) of page i, in DIPs from its top
// left, is on a link.
func (p *Pages) linkAt(i int, x, y, s float32) bool {
	for _, l := range p.links[i] {
		lx, ly := float32(l.X)*s, float32(l.Y)*s
		if x >= lx && x < lx+float32(l.W)*s && y >= ly && y < ly+float32(l.H)*s {
			return true
		}
	}
	return false
}

// overText reports whether the point (x, y) of page i, in DIPs from its
// top left, is over a rune of its text.
func (p *Pages) overText(i int, x, y, s float32) bool {
	t := p.texts[i]
	if t == nil {
		return false
	}
	_, over := t.at(float64(x/s), float64(y/s))
	return over
}

// selectAll selects the text of every page, reading the pages whose text
// is still to read.
func (p *Pages) selectAll() {
	n := len(p.sizes)
	if n == 0 {
		return
	}
	p.sel = selection{textPos{0, 0}, textPos{n - 1, math.MaxInt}}
	p.readTexts(0, n-1, nil)
}

// copySelection puts the selected text on the clipboard, once the text of
// every page in it is read.
func (p *Pages) copySelection() {
	if p.sel.empty() {
		return
	}
	start, end := p.sel.ordered()
	p.readTexts(start.page, end.page, func() { p.copyPending = true })
}

// readTexts reads the text of pages first to last that are still to read
// on the worker, then runs done, if any, on the main loop.
func (p *Pages) readTexts(first, last int, done func()) {
	// The worker runs jobs in order, so a page asked for by an earlier
	// job is read before done runs.
	var want []int
	for k := first; k <= last; k++ {
		if !p.asked[k] {
			p.asked[k] = true
			want = append(want, k)
		}
	}
	if len(want) == 0 {
		if done != nil {
			done()
		}
		return
	}
	p.do(func(d *document) {
		got := make([]*pageText, len(want))
		for k, page := range want {
			got[k] = d.text(page)
		}
		p.win.Update(func() {
			for k, page := range want {
				p.texts[page] = got[k]
			}
			if done != nil {
				done()
			}
		})
	})
}

// dropTexts lets the texts of the pages out of first to last go. They are
// read again when they show, or when a copy needs them.
func (p *Pages) dropTexts(first, last int) {
	for i := range p.asked {
		if (i < first || i > last) && p.asked[i] {
			p.texts[i], p.asked[i] = nil, false
		}
	}
}

// selectedText is the text selected, with a line break between pages.
func (p *Pages) selectedText() string {
	start, end := p.sel.ordered()
	var b strings.Builder
	for k := start.page; k <= end.page; k++ {
		t := p.texts[k]
		if t == nil {
			continue
		}
		from, to := 0, len(t.runes)
		if k == start.page {
			from = min(start.index, to)
		}
		if k == end.page {
			to = min(end.index, to)
		}
		if k > start.page {
			b.WriteByte('\n')
		}
		b.WriteString(string(t.runes[from:to]))
	}
	return b.String()
}

// selected returns the runes of page i in the selection.
func (p *Pages) selected(i int) (int, int, bool) {
	if p.sel.empty() {
		return 0, 0, false
	}
	start, end := p.sel.ordered()
	if i < start.page || i > end.page {
		return 0, 0, false
	}
	from, to := 0, math.MaxInt
	if i == start.page {
		from = start.index
	}
	if i == end.page {
		to = end.index
	}
	return from, to, true
}
