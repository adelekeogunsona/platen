package pdf

import (
	"math"
	"runtime/debug"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"platen/internal/ui/kit"
	"platen/internal/ui/theme"
)

const (
	// pointDIPs is the size of a PDF point at 100% zoom: 1/72 inch on a
	// screen of 96 DIPs an inch.
	pointDIPs = 96.0 / 72.0
	// settle is how long the zoom rests before pages draw again at the
	// new size. Until then the pages scale their last bitmaps.
	settle  = 150 * time.Millisecond
	padY    = 24
	padX    = 24
	gap     = 16
	minZoom = 0.1
	maxZoom = 8
	// autoMax is the largest zoom that fits the width of the window.
	autoMax = 1.25
	// maxPixels caps a page's bitmap, so deep zoom stays within memory.
	maxPixels = 24 << 20
)

type bitmap struct {
	bmp   *ui.Bitmap
	scale float64
}

// Pages shows the pages of a PDF on the bed: each drawn by Poppler on a
// worker goroutine, at least at twice the window's pixels, only those in
// view and one on each side kept.
type Pages struct {
	win   *mygo.Window
	sizes [][2]float64
	bmps  []bitmap

	zoom, drawn float64 // the zoom, and the zoom the bitmaps are drawn at
	fitted      bool
	zoomed      time.Time
	pixels      float32
	scroll      ui.ScrollState
	view        ui.Rect
	anchor      *[2]float32
	// pending is the target of a GoTo that comes before the pages are laid
	// out in the view.
	pending *Target
	// top is the offset of each page from the top of the pages.
	top  []float32
	page int

	links map[int][]Link
	// texts are the pages' texts once read, and asked the pages whose
	// text is read or reading.
	texts []*pageText
	asked []bool
	// left is the offset of each page from the left of the pages.
	left        []float32
	sel         selection
	dragging    bool
	wantFocus   bool
	copyPending bool
	// Outline is the document's outline, once read.
	Outline []Entry

	query   string
	matches []Match
	current int
	// searching is the query whose matches still come in.
	searching string

	// Mark is an area to show on a page, as the line SyncTeX finds; its
	// time fades it.
	Mark   *Match
	marked time.Time

	// OnDoubleClick gets the point double-clicked on a page, from 0, in
	// points from its top left.
	OnDoubleClick func(page int, x, y float64)
	// OnURI opens a web link.
	OnURI func(uri string)
	// OnFirstPage runs once the first page shows.
	OnFirstPage func()

	mu    sync.Mutex
	queue map[int]float64
	focus int
	jobs  []func(d *document)
	// finding is the query the worker searches for; searches of earlier
	// queries end when they come up.
	finding string
	wake    chan struct{}
	stop    chan struct{}
	closed  bool
}

// OpenPages reads the PDF at path.
func OpenPages(win *mygo.Window, path string) (*Pages, error) {
	doc, err := openDocument(path)
	if err != nil {
		return nil, err
	}
	p := &Pages{
		win: win, sizes: doc.sizes, bmps: make([]bitmap, len(doc.sizes)),
		zoom: 1, drawn: 1, fitted: true, pixels: 1,
		links: map[int][]Link{}, queue: map[int]float64{},
		texts: make([]*pageText, len(doc.sizes)), asked: make([]bool, len(doc.sizes)),
		wake: make(chan struct{}, 1), stop: make(chan struct{}),
	}
	go p.work(doc)
	p.do(func(d *document) {
		out := d.outline()
		win.Update(func() { p.Outline = out })
	})
	return p, nil
}

// Count is the number of pages.
func (p *Pages) Count() int { return len(p.sizes) }

// Page is the page in view, from 0.
func (p *Pages) Page() int { return p.page }

// Zoom is the zoom, 1 at the pages' own size.
func (p *Pages) Zoom() float64 { return p.zoom }

// Close stops the worker and closes the document.
func (p *Pages) Close() {
	p.mu.Lock()
	if !p.closed {
		p.closed = true
		close(p.stop)
	}
	p.mu.Unlock()
}

// do runs fn with the document on the worker, before the pages it draws.
func (p *Pages) do(fn func(d *document)) {
	p.mu.Lock()
	p.jobs = append(p.jobs, fn)
	p.mu.Unlock()
	p.poke()
}

func (p *Pages) poke() {
	select {
	case p.wake <- struct{}{}:
	default:
	}
}

func (p *Pages) work(doc *document) {
	defer doc.close()
	for {
		select {
		case <-p.stop:
			return
		case <-p.wake:
		}
		for {
			p.mu.Lock()
			if p.closed {
				p.mu.Unlock()
				return
			}
			if len(p.jobs) > 0 {
				job := p.jobs[0]
				p.jobs = p.jobs[1:]
				p.mu.Unlock()
				job(doc)
				continue
			}
			page, scale, ok := p.next()
			p.mu.Unlock()
			if !ok {
				// Page bitmaps are large and short-lived: give their memory
				// back to the system once the queue drains.
				debug.FreeOSMemory()
				break
			}
			bmp := ui.NewBitmap(doc.render(page, scale))
			p.win.Update(func() {
				if page < len(p.bmps) && scale == p.wantScale(page) {
					p.bmps[page] = bitmap{bmp, scale}
					if p.OnFirstPage != nil {
						p.OnFirstPage()
						p.OnFirstPage = nil
					}
				}
			})
		}
	}
}

// next takes the queued page nearest the focus, the pages below before
// those above. Call it with mu held.
func (p *Pages) next() (int, float64, bool) {
	best, dist := -1, 0
	for i := range p.queue {
		d := i - p.focus
		if d < 0 {
			d = -d*2 + 1
		} else {
			d *= 2
		}
		if best < 0 || d < dist {
			best, dist = i, d
		}
	}
	if best < 0 {
		return 0, 0, false
	}
	scale := p.queue[best]
	delete(p.queue, best)
	return best, scale, true
}

// wantScale is the pixels per point page i draws at.
func (p *Pages) wantScale(i int) float64 {
	s := p.drawn * pointDIPs * float64(max(2, p.pixels))
	w, h := p.sizes[i][0], p.sizes[i][1]
	if px := w * h * s * s; px > maxPixels {
		s = math.Sqrt(maxPixels / (w * h))
	}
	return s
}

// SetZoom zooms in (1), out (-1), or fits the window's width (0).
func (p *Pages) SetZoom(step int) {
	if step == 0 {
		p.fitted = true
		return
	}
	p.zoomTo(kit.StepZoom(p.zoom, step, kit.ZoomSteps), p.view.W/2, p.view.H/2)
}

// zoomTo zooms to next, keeping the point (x, y) of the view still.
func (p *Pages) zoomTo(next float64, x, y float32) {
	next = min(maxZoom, max(minZoom, next))
	if next == p.zoom {
		return
	}
	ratio := float32(next / p.zoom)
	p.anchor = &[2]float32{(p.scroll.X+x)*ratio - x, (p.scroll.Y+y-padY)*ratio + padY - y}
	p.fitted = false
	p.zoom, p.zoomed = next, time.Now()
}

// fit is the zoom at which the widest page fits the window's width.
func (p *Pages) fit() float64 {
	widest := 0.0
	for _, s := range p.sizes {
		widest = max(widest, s[0])
	}
	if widest == 0 || p.view.W <= 0 {
		return 1
	}
	return min(autoMax, float64(p.view.W-padX*2)/(widest*pointDIPs))
}

// GoTo scrolls to a page and a point on it.
func (p *Pages) GoTo(t Target) {
	if t.Page < 0 || t.Page >= len(p.sizes) {
		return
	}
	if len(p.top) != len(p.sizes) || p.view.W <= 0 {
		p.pending = &t
		return
	}
	y := p.top[t.Page] + float32(t.Top*pointDIPs*p.zoom)
	if t.Top > 0 {
		y -= 8
	} else {
		y -= padY / 2
	}
	p.anchor = &[2]float32{p.scroll.X, max(0, y)}
}

// Show scrolls to an area and marks it for a moment.
func (p *Pages) Show(m Match) {
	p.Mark, p.marked = &m, time.Now()
	if len(p.top) != len(p.sizes) {
		return
	}
	s := float32(pointDIPs * p.zoom)
	y := p.top[m.Page] + float32(m.Y)*s - p.view.H/3
	p.anchor = &[2]float32{p.scroll.X, max(0, y)}
}

// View builds the pages.
func (p *Pages) View(c *ui.Context) ui.Element {
	t := theme.T()
	if p.fitted {
		if z := p.fit(); z != p.zoom {
			p.zoom, p.drawn = z, z
			c.Invalidate()
		}
	}
	if p.zoom != p.drawn {
		if rest := time.Since(p.zoomed); rest >= settle {
			p.drawn = p.zoom
		} else {
			c.After(settle - rest)
		}
	}
	p.layout()
	if t := p.pending; t != nil && p.view.W > 0 && (!p.fitted || p.fit() == p.zoom) {
		p.pending = nil
		p.GoTo(*t)
	}
	if p.anchor != nil {
		p.scroll.X, p.scroll.Y = max(0, p.anchor[0]), max(0, p.anchor[1])
		p.anchor = nil
	}
	// The toolbar drew before the pages: it shows a new page in view on
	// the next frame.
	if page := p.inView(); page != p.page {
		p.page = page
		c.Invalidate()
	}
	s := float32(pointDIPs * p.zoom)
	widest := float32(0)
	for _, sz := range p.sizes {
		widest = max(widest, float32(sz[0])*s)
	}
	total := float32(padY * 2)
	if n := len(p.top); n > 0 {
		total = p.top[n-1] + float32(p.sizes[n-1][1])*s + padY
	}
	width := max(p.view.W, widest+padX*2)

	el := ui.ScrollBoth(c.Key("pages")).Fill().TrackScroll(&p.scroll).Background(t.Bed).Focusable().FocusRing(false)
	// Bounds are empty in the first frame after the tab or the mode shows
	// again: the pages keep the last view until the next frame measures it.
	switch b := el.Bounds(); {
	case b.W == 0:
		c.Invalidate()
	case b.W != p.view.W || b.H != p.view.H:
		p.view = b
		c.Invalidate()
	}
	el.HandleInput(func(ev ui.InputEvent) bool {
		switch {
		case ev.Kind == ui.InputZoom:
			p.zoomTo(p.zoom*float64(ev.Scale), ev.X, ev.Y)
		case ev.Kind == ui.InputScroll && ev.Mods&ui.Cmd != 0:
			p.zoomTo(p.zoom*math.Exp(float64(-ev.DY)*0.005), ev.X, ev.Y)
		default:
			return false
		}
		c.Invalidate()
		return true
	})
	el.Draw(func(pa *ui.Painter, _ ui.Rect) {
		if px := pa.Scale(); px != p.pixels {
			p.pixels = px
			p.win.Invalidate()
		}
	})
	p.keys(el, widest+padX*2 > p.view.W)
	switch {
	case el.Shortcut(ui.Cmd, ui.KeyC):
		p.copySelection()
	case el.Shortcut(ui.Cmd, ui.KeyA):
		p.selectAll()
	}
	if p.copyPending {
		p.copyPending = false
		if text := p.selectedText(); text != "" {
			c.WriteClipboard(text)
		}
	}
	if p.wantFocus {
		p.wantFocus = false
		el.Focus(ui.FocusOptions{PreventScroll: true})
	}

	first, last := p.visible(s)
	p.current = min(p.current, len(p.matches)-1)
	if p.view.W > 0 {
		// Before the first layout the zoom and the view are unknown, so the
		// pages wait for the next frame.
		p.request(first, last)
		p.readTexts(first, last, nil)
		p.dropTexts(first, last)
	}
	if len(p.left) != len(p.sizes) {
		p.left = make([]float32, len(p.sizes))
	}
	el.Children(func() {
		ui.Box(c).Size(width, total).Shrink(0).Children(func() {
			for i := first; i <= last; i++ {
				p.pageView(c, i, s, width)
			}
		})
	})
	return el
}

// layout places the pages.
func (p *Pages) layout() {
	s := float32(pointDIPs * p.zoom)
	if len(p.top) != len(p.sizes) {
		p.top = make([]float32, len(p.sizes))
	}
	y := float32(padY)
	for i, sz := range p.sizes {
		p.top[i] = y
		y += float32(sz[1])*s + gap
	}
}

// inView is the page at a third of the view's height, from 0.
func (p *Pages) inView() int {
	at := p.scroll.Y + p.view.H/3
	page := 0
	for i, top := range p.top {
		if top <= at {
			page = i
		}
	}
	return page
}

// visible is the range of pages in view, with one on each side.
func (p *Pages) visible(s float32) (int, int) {
	if len(p.sizes) == 0 {
		return 0, -1
	}
	first, last := 0, len(p.sizes)-1
	for i, top := range p.top {
		if top+float32(p.sizes[i][1])*s < p.scroll.Y {
			first = i + 1
		}
		if top > p.scroll.Y+max(p.view.H, 1) {
			last = i - 1
			break
		}
	}
	first, last = max(0, min(first, len(p.sizes)-1)-1), min(len(p.sizes)-1, max(last, first)+1)
	return first, last
}

// request queues the pages first to last that need a new bitmap, and lets
// the bitmaps of the others go.
func (p *Pages) request(first, last int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.focus = first
	for i := range p.queue {
		if i < first || i > last {
			delete(p.queue, i)
		}
	}
	queued := false
	for i := range p.bmps {
		if i < first || i > last {
			p.bmps[i] = bitmap{}
			continue
		}
		if want := p.wantScale(i); p.bmps[i].scale != want && p.queue[i] != want {
			p.queue[i] = want
			queued = true
		}
		if _, ok := p.links[i]; !ok {
			p.links[i] = nil
			page := i
			p.jobs = append(p.jobs, func(d *document) {
				ls := d.links(page)
				p.win.Update(func() { p.links[page] = ls })
			})
			queued = true
		}
	}
	if queued {
		p.poke()
	}
}

// keys turn pages with Left and Right, when the pages fit the window's
// width, and go to the first and last page with Home and End.
func (p *Pages) keys(el ui.Element, wide bool) {
	n := len(p.sizes)
	switch {
	case !wide && el.Shortcut(0, ui.KeyLeft):
		p.GoTo(Target{Page: max(0, p.page-1)})
	case !wide && el.Shortcut(0, ui.KeyRight):
		p.GoTo(Target{Page: min(n-1, p.page+1)})
	case el.Shortcut(0, ui.KeyHome):
		p.GoTo(Target{Page: 0})
	case el.Shortcut(0, ui.KeyEnd):
		p.GoTo(Target{Page: n - 1})
	}
}

func (p *Pages) pageView(c *ui.Context, i int, s, width float32) {
	t := theme.T()
	w, h := float32(p.sizes[i][0])*s, float32(p.sizes[i][1])*s
	p.left[i] = (width - w) / 2
	page := ui.Box(c.Key(i)).Absolute().Top(p.top[i]).Left(p.left[i]).Size(w, h).
		Background(ui.RGB(255, 255, 255)).Radius(2)
	theme.Sheet(page)
	page.HandleInput(p.selectInput(i, s))
	if x, y, ok := page.PointerPosition(); p.dragging || ok && !p.linkAt(i, x, y, s) && p.overText(i, x, y, s) {
		page.Cursor(ui.CursorText)
	}
	page.Children(func() {
		if b := p.bmps[i].bmp; b != nil {
			ui.Image(c, b).Size(w, h).Fit(ui.FillBox).Radius(2)
		}
		if from, to, ok := p.selected(i); ok && p.texts[i] != nil {
			for _, r := range p.texts[i].highlights(from, to) {
				ui.Box(c).Absolute().Left(float32(r.x1)*s).Top(float32(r.y1)*s).
					Size(float32(r.x2-r.x1)*s, float32(r.y2-r.y1)*s).Background(t.Selection)
			}
		}
		for k, m := range p.matches {
			if m.Page != i {
				continue
			}
			color := t.Selection
			if k == p.current {
				color = t.Accent.Alpha(0.42)
			}
			ui.Box(c).Absolute().Left(float32(m.X)*s).Top(float32(m.Y)*s).Size(float32(m.W)*s, float32(m.H)*s).Background(color)
		}
		if m := p.Mark; m != nil && m.Page == i {
			if age := time.Since(p.marked); age < 2*time.Second {
				ui.Box(c).Absolute().Left(float32(m.X)*s).Top(float32(m.Y)*s).Size(float32(m.W)*s, float32(m.H)*s).
					Background(t.Accent.Alpha(0.24 * float32(1-age.Seconds()/2))).Radius(2)
				c.After(time.Second / 30)
			} else {
				p.Mark = nil
			}
		}
		for k, l := range p.links[i] {
			link := ui.ButtonBase(c.Key(k)).Absolute().Left(float32(l.X)*s).Top(float32(l.Y)*s).
				Size(float32(l.W)*s, float32(l.H)*s).Cursor(ui.CursorPointer).KeepFocus()
			if l.Target.URI != "" {
				link.Label(l.Target.URI)
			} else {
				link.Label("Page " + itoa(l.Target.Page+1))
			}
			if link.Clicked() {
				if l.Target.URI != "" {
					if p.OnURI != nil {
						p.OnURI(l.Target.URI)
					}
				} else {
					p.GoTo(l.Target)
				}
			}
		}
	})
}

// Find searches every page for query, case-insensitively, the matches
// coming in page by page.
func (p *Pages) Find(query string) {
	if strings.EqualFold(query, p.query) {
		return
	}
	p.query, p.matches, p.current, p.searching = query, nil, 0, query
	p.mu.Lock()
	p.finding = query
	p.mu.Unlock()
	if query == "" {
		return
	}
	n := len(p.sizes)
	from := p.page
	for k := range n {
		page := (from + k) % n
		p.do(func(d *document) {
			p.mu.Lock()
			stale := p.finding != query
			p.mu.Unlock()
			if stale {
				return
			}
			ms := d.find(page, query)
			p.win.Update(func() {
				if p.searching != query {
					return
				}
				p.matches = insertMatches(p.matches, ms)
				if k == n-1 {
					p.searching = ""
				}
				if len(ms) > 0 && len(p.matches) == len(ms) {
					p.current = 0
					p.Show(ms[0])
				}
			})
		})
	}
}

// insertMatches keeps the matches in page order.
func insertMatches(all, more []Match) []Match {
	if len(more) == 0 {
		return all
	}
	at := len(all)
	for i, m := range all {
		if m.Page > more[0].Page {
			at = i
			break
		}
	}
	return append(all[:at], append(append([]Match(nil), more...), all[at:]...)...)
}

// Matches is the number of matches and the current one, -1 for none.
func (p *Pages) Matches() (int, int) {
	if len(p.matches) == 0 {
		return 0, -1
	}
	return len(p.matches), p.current
}

// Step moves to the next (1) or the previous (-1) match.
func (p *Pages) Step(d int) {
	n := len(p.matches)
	if n == 0 {
		return
	}
	p.current = ((p.current+d)%n + n) % n
	m := p.matches[p.current]
	p.Show(m)
	p.Mark = nil
}

// ClearFind drops the matches.
func (p *Pages) ClearFind() {
	p.query, p.matches, p.searching = "", nil, ""
	p.mu.Lock()
	p.finding = ""
	p.mu.Unlock()
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}

// Follow takes the zoom and the scroll of old, the pages of the last
// compile of the same document.
func (p *Pages) Follow(old *Pages) {
	p.zoom, p.drawn, p.fitted = old.zoom, old.zoom, old.fitted
	p.anchor = &[2]float32{old.scroll.X, old.scroll.Y}
	p.view = old.view
}
