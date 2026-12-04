// Package stage shows a picture of a known size on a checkerboard: it fits
// the window until the user zooms, scrolls when the picture is larger than
// the window, pans as the user drags it, and keeps the point under the
// pointer in place as Ctrl and the wheel zoom.
package stage

import (
	"math"

	"github.com/egoist/mygo/ui"

	"platen/internal/ui/kit"
	"platen/internal/ui/theme"
)

const (
	padding  = 24
	minScale = 0.05
	maxScale = 8
	square   = 8
)

// Zoom is the zoom and the scroll of one picture.
type Zoom struct {
	scale  float64
	fitted bool
	scroll ui.ScrollState
	view   ui.Rect
	// anchor is where to scroll once the zoomed layout is in place.
	anchor *[2]float32
	// content is the size of the scrolled content in the last frame.
	content [2]float32
	// grab is where a drag started, and the scroll then, while one pans.
	grab *[4]float32
}

// New returns the zoom of a picture that fits the window.
func New() *Zoom { return &Zoom{scale: 1, fitted: true} }

// Scale is the zoom, 1 at the picture's own size.
func (z *Zoom) Scale() float64 { return z.scale }

// Fitted reports whether the picture fits the window.
func (z *Zoom) Fitted() bool { return z.fitted }

// Step zooms in (1) or out (-1), or fits the window again (0).
func (z *Zoom) Step(step int) {
	if step == 0 {
		z.fitted = true
		return
	}
	z.To(kit.StepZoom(z.scale, step, kit.ZoomSteps), z.view.W/2, z.view.H/2)
}

// To zooms to next, keeping the point (x, y) of the stage still.
func (z *Zoom) To(next float64, x, y float32) {
	next = min(maxScale, max(minScale, next))
	ratio := float32(next / z.scale)
	z.anchor = &[2]float32{
		(z.scroll.X+x-padding)*ratio + padding - x,
		(z.scroll.Y+y-padding)*ratio + padding - y,
	}
	z.fitted = false
	z.scale = next
}

// fit scales the picture to the window while it is fitted, and reports
// whether the scale changed.
func (z *Zoom) fit(w, h float32) bool {
	if !z.fitted || w <= 0 || h <= 0 || z.view.W <= 0 || z.view.H <= 0 {
		return false
	}
	s := max(0.01, float64(min(1, (z.view.W-padding*2)/w, (z.view.H-padding*2)/h)))
	changed := s != z.scale
	z.scale = s
	return changed
}

// View builds the stage around a picture of w×h, which picture draws at
// the size it is given.
func (z *Zoom) View(c *ui.Context, w, h float32, picture func(w, h float32)) ui.Element {
	t := theme.T()
	if z.fit(w, h) {
		// The toolbar shows the scale, and it builds before the stage.
		c.Invalidate()
	}
	if z.anchor != nil {
		z.scroll.X, z.scroll.Y = max(0, z.anchor[0]), max(0, z.anchor[1])
		z.anchor = nil
	}
	s := float32(z.scale)
	el := ui.ScrollBoth(c.Key("stage")).Fill().TrackScroll(&z.scroll).Background(t.Paper)
	// The stage centers and fits the picture in the size the last frame
	// gave it, so a new size needs another frame. Bounds are empty in the
	// first frame after the tab or the mode shows again, when the stage
	// keeps its last size.
	switch b := el.Bounds(); {
	case b.W == 0:
		c.Invalidate()
	case b.W != z.view.W || b.H != z.view.H:
		z.view = b
		c.Invalidate()
	}
	pw, ph := w*s, h*s
	z.content = [2]float32{max(z.view.W, pw+padding*2), max(z.view.H, ph+padding*2)}
	switch {
	case z.grab != nil:
		el.Cursor(ui.CursorGrabbing)
	case z.pans():
		el.Cursor(ui.CursorGrab)
	}
	el.HandleInput(func(ev ui.InputEvent) bool {
		switch {
		case ev.Kind == ui.InputPointerDown && (ev.Button == 0 || ev.Button == 2) && z.pans():
			z.grab = &[4]float32{ev.X, ev.Y, z.scroll.X, z.scroll.Y}
		case ev.Kind == ui.InputPointerMove && z.grab != nil:
			g := z.grab
			z.scroll.X = min(max(0, g[2]-(ev.X-g[0])), z.content[0]-z.view.W)
			z.scroll.Y = min(max(0, g[3]-(ev.Y-g[1])), z.content[1]-z.view.H)
		case ev.Kind == ui.InputPointerUp && z.grab != nil:
			z.grab = nil
		case ev.Kind == ui.InputZoom:
			z.To(z.scale*float64(ev.Scale), ev.X, ev.Y)
		case ev.Kind == ui.InputScroll && ev.Mods&ui.Cmd != 0:
			z.To(z.scale*math.Exp(float64(-ev.DY)*0.005), ev.X, ev.Y)
		default:
			return false
		}
		c.Invalidate()
		return true
	})
	el.Draw(func(p *ui.Painter, r ui.Rect) { checkerboard(p, p.Visible(), t.Bed) })
	el.Children(func() {
		ui.Row(c).Size(z.content[0], z.content[1]).Shrink(0).
			AlignItems(ui.Center).Justify(ui.Center).Children(func() { picture(pw, ph) })
	})
	return el
}

// pans reports whether the picture is larger than the stage, so a drag
// moves it.
func (z *Zoom) pans() bool {
	return z.content[0] > z.view.W+0.5 || z.content[1] > z.view.H+0.5
}

// checkerboard paints the squares of the backdrop that r shows.
func checkerboard(p *ui.Painter, r ui.Rect, c ui.Color) {
	x0 := float32(math.Floor(float64(r.X/square))) * square
	y0 := float32(math.Floor(float64(r.Y/square))) * square
	for y := y0; y < r.Y+r.H; y += square {
		row := int(y / square)
		for x := x0; x < r.X+r.W; x += square {
			if (int(x/square)+row)%2 == 0 {
				p.Fill(ui.Rect{X: x, Y: y, W: square, H: square}, c, 0)
			}
		}
	}
}
