package code

import (
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"platen/internal/ui/theme"
)

// Map geometry in DIPs: per line, per character, the side padding, and the
// shortest slider.
const (
	mapWidth     = 96
	rowPx        = 2
	charPx       = 1
	padPx        = 8
	minSliderPx  = 16
	rehighlight  = 250 * time.Millisecond
	highlightFor = 4 * time.Millisecond
)

// minimap is a picture of the whole document beside the editor: each line
// a row of colored bars, with a slider over the lines on screen. Clicking
// a line centers it, and dragging the slider scrolls. It paints only the
// rows in view.
type minimap struct {
	hl      editor.Highlighter
	lang    *editor.Language
	version uint64
	lines   int // of the text hl highlights
	changed time.Time
	tokens  []editor.Token

	grab    float32 // where the slider is held, or -1
	metrics mapMetrics
}

type mapMetrics struct {
	top, sliderTop, sliderH, panel, content float32
	lineH, docH, viewH                      float64
}

func (m *minimap) highlighter(st *editor.State, now time.Time) editor.Highlighter {
	buf := st.Buffer
	lang := buf.Language()
	if lang == nil || (lang.Highlighter == nil && lang.Tokenizer == nil) {
		m.hl, m.lang = nil, lang
		return nil
	}
	v := buf.Version()
	if m.hl != nil && m.lang == lang && m.version == v {
		return m.hl
	}
	if m.hl != nil && m.lang == lang {
		if m.version != v && m.changed.IsZero() {
			m.changed = now
		}
		if now.Sub(m.changed) < rehighlight {
			return m.hl
		}
	}
	snap := buf.Snapshot()
	if lang.Highlighter != nil {
		m.hl = lang.Highlighter(snap, func() {})
	} else {
		m.hl = editor.NewTokenHighlighter(lang.Tokenizer, snap)
	}
	m.lang, m.version, m.lines, m.changed = lang, v, snap.LineCount(), time.Time{}
	return m.hl
}

// measure places the map and the slider for the editor's scroll.
func (m *minimap) measure(st *editor.State, panel float32) mapMetrics {
	lines := st.Buffer.LineCount()
	docH := st.LineTop(lines)
	lineH := docH / float64(max(lines, 1))
	viewH := st.ViewportHeight()
	scroll := st.ScrollY()
	first := float32(lineAt(st, lines, scroll))
	last := float32(lineAt(st, lines, scroll+viewH))
	mm := mapMetrics{panel: panel, content: float32(lines * rowPx), lineH: lineH, docH: docH, viewH: viewH}
	mm.sliderH = min(panel, max(minSliderPx, (last-first)*rowPx))
	if mm.content <= panel {
		mm.sliderTop = first * rowPx
		return mm
	}
	// A map taller than the pane scrolls with the editor, and the slider
	// moves with the scroll ratio.
	ratio := float32(0)
	if r := docH - viewH; r > 0 {
		ratio = float32(min(1, scroll/r))
	}
	mm.sliderTop = ratio * (panel - mm.sliderH)
	mm.top = min(mm.content-panel, max(0, first*rowPx-mm.sliderTop))
	return mm
}

// lineAt is the line at a height of the document, as a fraction.
func lineAt(st *editor.State, lines int, y float64) float64 {
	lo, hi := 0, lines
	for lo < hi {
		mid := (lo + hi) / 2
		if st.LineTop(mid+1) <= y {
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	if lo >= lines {
		return float64(lines)
	}
	top, next := st.LineTop(lo), st.LineTop(lo+1)
	frac := 0.0
	if next > top {
		frac = min(1, max(0, (y-top)/(next-top)))
	}
	return float64(lo) + frac
}

// heightOf is the height in the document where a fractional line starts.
func heightOf(st *editor.State, line float64) float64 {
	lines := st.Buffer.LineCount()
	i := min(lines-1, max(0, int(line)))
	top, next := st.LineTop(i), st.LineTop(i+1)
	return top + (line-float64(i))*(next-top)
}

func (m *minimap) scrollToSlider(st *editor.State, sliderTop float32) {
	mm := m.metrics
	if mm.content <= mm.panel {
		st.SetScrollY(heightOf(st, float64(sliderTop/rowPx)))
		return
	}
	ratio := min(1, max(0, sliderTop/max(1, mm.panel-mm.sliderH)))
	st.SetScrollY(float64(ratio) * max(0, mm.docH-mm.viewH))
}

func (m *minimap) view(c *ui.Context, st *editor.State, tabSize int) ui.Element {
	t := theme.T()
	el := ui.Box(c.Key("minimap")).Width(mapWidth).FillHeight().Shrink(0).Clip().Background(t.Paper).
		InsetShadow(1, 0, 0, 0, t.LineSoft).Cursor(ui.CursorDefault).AccessHidden(true)
	panel := el.Bounds().H
	if panel == 0 {
		// The map draws for the height the last frame gave it.
		c.Invalidate()
	}
	m.metrics = m.measure(st, panel)
	el.HandleInput(func(ev ui.InputEvent) bool {
		switch ev.Kind {
		case ui.InputScroll:
			if ev.Mods&ui.Cmd != 0 {
				return false
			}
			st.SetScrollY(st.ScrollY() + float64(ev.DY))
			c.Invalidate()
			return true
		case ui.InputPointerDown:
			if ev.Button != 0 {
				return false
			}
			mm := m.metrics
			m.grab = ev.Y - mm.sliderTop
			if m.grab < 0 || m.grab > mm.sliderH {
				line := min(float64(st.Buffer.LineCount()-1), max(0, float64((ev.Y+mm.top)/rowPx)))
				st.SetScrollY(heightOf(st, line) - st.ViewportHeight()/2)
				m.metrics = m.measure(st, panel)
				m.grab = m.metrics.sliderH / 2
			}
			c.Invalidate()
			return true
		case ui.InputPointerMove:
			if m.grab < 0 || ev.Button != 0 {
				return false
			}
			m.scrollToSlider(st, ev.Y-m.grab)
			c.Invalidate()
			return true
		case ui.InputPointerUp:
			if m.grab < 0 {
				return false
			}
			m.grab = -1
			c.Invalidate()
			return true
		}
		return false
	})
	hl := m.highlighter(st, c.Now())
	if !m.changed.IsZero() {
		c.After(rehighlight)
	}
	el.Draw(func(p *ui.Painter, r ui.Rect) {
		m.paint(p, r, st, hl, tabSize)
	})
	slider := t.Ink.Alpha(0.06)
	switch {
	case m.grab >= 0:
		slider = t.Ink.Alpha(0.12)
	case el.Hovered():
		slider = t.Ink.Alpha(0.10)
	}
	el.Children(func() {
		ui.Box(c).Absolute().Left(0).Right(0).Top(m.metrics.sliderTop).Height(m.metrics.sliderH).Background(slider).
			Transition(ui.ElementTransition{Duration: 120e6, Colors: true})
	})
	return el
}

func (m *minimap) paint(p *ui.Painter, r ui.Rect, st *editor.State, hl editor.Highlighter, tabSize int) {
	t := theme.T()
	mm := m.metrics
	snap := st.Buffer.Snapshot()
	lines := snap.LineCount()
	first := int(mm.top / rowPx)
	last := min(lines-1, int((mm.top+mm.panel)/rowPx)+1)
	if hl != nil && !hl.Highlight(min(last, m.lines-1), highlightFor) {
		p.AnimationFrame()
	}
	cols := int((r.W - padPx*2) / charPx)
	bar := float32(rowPx) * 0.7
	for n := first; n <= last; n++ {
		line := snap.Line(n)
		if line == "" {
			continue
		}
		if len(line) > cols*4 {
			line = line[:cols*4]
		}
		m.tokens = m.tokens[:0]
		if hl != nil && n < m.lines {
			m.tokens, _ = hl.Tokens(n, line, m.tokens)
		}
		y := r.Y + float32(n)*rowPx - mm.top
		col, runStart := 0, -1
		runKind := editor.TokenText
		ti := 0
		flush := func() {
			if runStart < 0 {
				return
			}
			c := TokenColor(t, runKind).Color.Alpha(0.6)
			p.Fill(ui.Rect{X: r.X + padPx + float32(runStart)*charPx, Y: y, W: float32(col-runStart) * charPx, H: bar}, c, 0)
			runStart = -1
		}
		for i := 0; i < len(line) && col < cols; i++ {
			ch := line[i]
			if ch&0xC0 == 0x80 {
				continue
			}
			if ch == '\t' || ch == ' ' {
				flush()
				if ch == '\t' {
					col += tabSize - col%tabSize
				} else {
					col++
				}
				continue
			}
			for ti < len(m.tokens) && m.tokens[ti].End <= i {
				ti++
			}
			kind := editor.TokenText
			if ti < len(m.tokens) {
				kind = m.tokens[ti].Kind
			}
			if runStart >= 0 && kind != runKind {
				flush()
			}
			if runStart < 0 {
				runStart, runKind = col, kind
			}
			col++
		}
		flush()
	}
}
