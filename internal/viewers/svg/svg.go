// Package svg shows an SVG as a picture or as source. The picture draws
// the editor's text, unsaved edits included, with MyGo's SVG renderer,
// which runs no scripts.
package svg

import (
	"fmt"
	"math"
	"time"

	"github.com/egoist/mygo/ui"

	"platen/internal/files"
	"platen/internal/prefs"
	"platen/internal/ui/icons"
	"platen/internal/ui/kit"
	"platen/internal/ui/theme"
	"platen/internal/viewers/code"
	"platen/internal/viewers/stage"
	"platen/internal/viewers/view"
	"platen/internal/web"
)

const redraw = 250 * time.Millisecond

var modes = []kit.Segment{{Label: "Visual", Icon: icons.Eye}, {Label: "Source", Icon: icons.Code}}

// Viewer is an SVG file's picture and source.
type Viewer struct {
	doc  view.Doc
	ed   *code.Editor
	zoom *stage.Zoom

	picture *ui.SVG
	bytes   int
	broken  bool
	drawn   uint64 // the buffer version the picture shows
	edited  time.Time
}

// Open reads the SVG's text and draws it.
func Open(doc view.Doc) (view.Viewer, error) {
	text, encoding := doc.InitialText, "UTF-8"
	if !doc.Untitled {
		var err error
		if text, encoding, err = code.Load(doc.Info.Path); err != nil {
			return nil, err
		}
	}
	v := &Viewer{doc: doc, ed: code.New(doc, text, encoding), zoom: stage.New()}
	v.draw()
	return v, nil
}

func (v *Viewer) visual() bool { return v.doc.Host.View().SVGMode != "source" }

func (v *Viewer) setMode(visual bool) {
	mode := "source"
	if visual {
		mode = "visual"
	}
	v.doc.Host.SetView(func(p *prefs.ViewPrefs) { p.SVGMode = mode })
}

// draw parses the editor's text into the picture.
func (v *Viewer) draw() {
	buf := v.ed.St.Buffer
	text := buf.String()
	v.drawn, v.bytes = buf.Version(), len(text)
	pic, err := ui.ParseSVG([]byte(text))
	v.broken = err != nil
	if err == nil {
		v.picture = pic
	}
}

func (v *Viewer) Toolbar(c *ui.Context) {
	if v.ed.ReadOnly {
		kit.ReadOnlyBadge(c)
	}
	sel := 1
	if v.visual() {
		sel = 0
	}
	kit.Segmented(c, &sel, modes)
	if (sel == 0) != v.visual() {
		v.setMode(sel == 0)
	}
	if sel == 0 {
		if step := kit.ZoomControl(c, kit.ZoomOptions{Scale: v.zoom.Scale(), Fit: true, Shortcuts: true}); step != 2 {
			v.zoom.Step(step)
		}
		return
	}
	p := v.doc.Host.View()
	wrap, minimap := p.WrapText, p.Minimap
	if code.Toolbar(c, code.ToolbarOptions{
		Scale: v.ed.Scale(), Zoom: v.ed.Zoom,
		Wrap: &wrap, Minimap: &minimap, FindOpen: v.ed.FindOpen(), ToggleFind: v.ed.ToggleFind,
	}) {
		v.doc.Host.SetView(func(p *prefs.ViewPrefs) { p.WrapText, p.Minimap = wrap, minimap })
	}
}

func (v *Viewer) Content(c *ui.Context) {
	defer v.doc.Host.Ready()
	if !v.visual() {
		p := v.doc.Host.View()
		v.ed.View(c, code.Options{Wrap: p.WrapText, Minimap: p.Minimap, Gutter: true}).AutoFocus()
		return
	}
	if ver := v.ed.St.Buffer.Version(); ver != v.drawn {
		if v.edited.IsZero() {
			v.edited = c.Now()
		}
		if wait := redraw - c.Now().Sub(v.edited); wait > 0 {
			c.After(wait)
		} else {
			v.edited = time.Time{}
			v.draw()
		}
	}
	if v.broken {
		t := theme.T()
		ui.Box(c).Fill().Center().Padding(24).Background(t.Bed).Children(func() {
			ui.Text(c, "This SVG has a syntax error. Switch to Source to fix it.").FontSize(theme.TextSM).
				TextColor(t.InkMuted).TextAlign(ui.Center)
		})
		return
	}
	w, h := v.size()
	v.zoom.View(c, w, h, func(w, h float32) {
		ui.Image(c, v.picture).Size(w, h).Label(v.doc.Info.Name)
	})
}

// size is the picture's own size: 300×150 when the SVG gives none.
func (v *Viewer) size() (float32, float32) {
	w, h := ui.ImageSize(v.picture)
	if w <= 0 || h <= 0 {
		return 300, 150
	}
	return w, h
}

func (v *Viewer) Status() view.Status {
	start := []string{"SVG", v.ed.Encoding}
	if v.visual() {
		end := []string{view.FormatBytes(int64(v.bytes))}
		if !v.broken {
			w, h := v.size()
			end = append([]string{fmt.Sprintf("%d × %d", int(math.Round(float64(w))), int(math.Round(float64(h))))}, end...)
		}
		return view.Status{Start: start, End: end}
	}
	return view.Status{Start: start, End: append(v.ed.CursorStatus(), v.ed.MatchStatus(), v.ed.SaveStatus())}
}

func (v *Viewer) Close() {}

// PrintJob prints the picture on a page of its own, or the source as
// highlighted code when it shows or does not parse.
func (v *Viewer) PrintJob() *view.PrintJob {
	if !v.visual() || v.broken || v.picture == nil {
		return v.ed.PrintJob(v.doc.Info.Name)
	}
	data := []byte(v.ed.St.Buffer.String())
	w, h := v.picture.Size()
	host := v.doc.Host
	return &view.PrintJob{Layout: web.PrintLayout(host.Window(), host.View().Palette, func(p *web.Page) any {
		return web.ImageLayout(p.ServeBytes(data, "picture.svg"), w, h)
	})}
}

func (v *Viewer) Dirty() bool  { return v.ed.Dirty() }
func (v *Viewer) Text() []byte { return v.ed.Text() }

func (v *Viewer) Saved(info files.FileInfo) {
	v.doc.Info = info
	v.ed.Saved(info)
}

// Zoom zooms the picture, or the source's text.
func (v *Viewer) Zoom(step int) {
	if v.visual() {
		v.zoom.Step(step)
		return
	}
	v.ed.Zoom(step)
}

// Find opens the find bar of the source.
func (v *Viewer) Find() {
	if v.visual() {
		v.setMode(false)
	}
	v.ed.Find()
}

// Reload reads the file again after it changed on disk.
func (v *Viewer) Reload(info files.FileInfo) {
	text, encoding, err := code.Load(info.Path)
	if err != nil {
		v.doc.Host.Toast(err.Error())
		return
	}
	v.doc.Info = info
	v.ed.Reload(text, encoding)
	v.draw()
}
