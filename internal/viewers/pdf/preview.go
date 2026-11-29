package pdf

import (
	"strconv"
	"sync"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"platen/internal/ui/theme"
)

// previewWidth is the width of a page of the print preview.
const previewWidth = 300

// previewGap is the room between pages, their numbers included.
const previewGap = 48

// Preview shows the pages of a PDF small, one under another, with their
// numbers, for the print dialog. Pages draw as they scroll near the view.
type Preview struct {
	win   *mygo.Window
	sizes [][2]float64
	tops  []float32
	total float32

	scroll ui.ScrollState
	height float32
	pixels float32

	mu     sync.Mutex
	doc    *document
	bmps   map[int]*ui.Bitmap
	queued map[int]bool
	closed bool
	wake   chan struct{}
}

// OpenPreview opens the PDF at path for the print preview.
func OpenPreview(win *mygo.Window, path string) (*Preview, error) {
	d, err := openDocument(path)
	if err != nil {
		return nil, err
	}
	p := &Preview{win: win, sizes: d.sizes, doc: d, bmps: map[int]*ui.Bitmap{}, queued: map[int]bool{}, wake: make(chan struct{}, 1), pixels: 1}
	y := float32(32)
	for _, sz := range d.sizes {
		p.tops = append(p.tops, y)
		y += float32(sz[1]/sz[0]*previewWidth) + previewGap
	}
	p.total = y - previewGap + 56
	go p.work()
	return p, nil
}

// Count is the number of pages.
func (p *Preview) Count() int { return len(p.sizes) }

// Follow keeps the scroll of an earlier preview, as the next layout of
// the same document replaces it.
func (p *Preview) Follow(old *Preview) { p.scroll.Y = old.scroll.Y }

func (p *Preview) work() {
	for range p.wake {
		for {
			p.mu.Lock()
			if p.closed {
				p.mu.Unlock()
				p.doc.close()
				return
			}
			page := -1
			for i := range p.queued {
				if page < 0 || i < page {
					page = i
				}
			}
			if page < 0 {
				p.mu.Unlock()
				break
			}
			delete(p.queued, page)
			scale := previewWidth * float64(max(2, p.pixels)) / p.sizes[page][0]
			p.mu.Unlock()
			bmp := ui.NewBitmap(p.doc.render(page, scale))
			p.win.Update(func() {
				p.mu.Lock()
				p.bmps[page] = bmp
				p.mu.Unlock()
			})
		}
	}
}

// View shows the pages; those selected rejects show dimmed.
func (p *Preview) View(c *ui.Context, selected func(page int) bool) ui.Element {
	t := theme.T()
	el := ui.Scroll(c.Key("print-preview")).Fill().TrackScroll(&p.scroll).Background(t.Bed)
	if b := el.Bounds(); b.H != p.height {
		p.height = b.H
		c.Invalidate()
	}
	el.Draw(func(pa *ui.Painter, _ ui.Rect) {
		if px := pa.Scale(); px != p.pixels {
			p.pixels = px
		}
	})
	top, bottom := p.scroll.Y-400, p.scroll.Y+p.height+400
	p.mu.Lock()
	queued := false
	for i, y := range p.tops {
		h := float32(p.sizes[i][1] / p.sizes[i][0] * previewWidth)
		in := y+h >= top && y <= bottom
		switch {
		case !in:
			delete(p.bmps, i)
			delete(p.queued, i)
		case p.bmps[i] == nil && !p.queued[i]:
			p.queued[i] = true
			queued = true
		}
	}
	p.mu.Unlock()
	if queued {
		select {
		case p.wake <- struct{}{}:
		default:
		}
	}
	el.Children(func() {
		ui.Box(c).Height(p.total).Shrink(0).Children(func() {
			for i, y := range p.tops {
				h := float32(p.sizes[i][1] / p.sizes[i][0] * previewWidth)
				if y+h < top || y > bottom {
					continue
				}
				p.page(c, i, y, h, selected(i+1))
			}
		})
	})
	return el
}

func (p *Preview) page(c *ui.Context, i int, y, h float32, on bool) {
	t := theme.T()
	opacity := float32(1)
	if !on {
		opacity = 0.35
	}
	ui.Column(c.Key(i)).Absolute().Top(y).Left(0).Right(0).AlignItems(ui.Center).Gap(8).Opacity(opacity).
		Transition(ui.ElementTransition{Duration: 120e6, Colors: true}).Children(func() {
		sheet := ui.Box(c).Size(previewWidth, h).Background(ui.RGB(255, 255, 255)).Clip()
		theme.Sheet(sheet)
		sheet.Children(func() {
			p.mu.Lock()
			b := p.bmps[i]
			p.mu.Unlock()
			if b != nil {
				ui.Image(c, b).Size(previewWidth, h).Fit(ui.FillBox)
			}
		})
		ui.Text(c, strconv.Itoa(i+1)).FontSize(theme.TextXS).TextColor(t.InkMuted).FontFeatures("tnum")
	})
}

// Close stops drawing and closes the document.
func (p *Preview) Close() {
	p.mu.Lock()
	if !p.closed {
		p.closed = true
		select {
		case p.wake <- struct{}{}:
		default:
		}
	}
	p.mu.Unlock()
}
