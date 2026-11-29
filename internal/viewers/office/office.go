// Package office shows DOCX documents and PPTX slides read-only. The
// toolbar and status bar are native; the pages are drawn by docx-preview
// and @aiden0z/pptx-renderer in a web page that lives while the tab is
// open.
package office

import (
	"fmt"
	"log"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"platen/internal/files"
	"platen/internal/ui/icons"
	"platen/internal/ui/kit"
	"platen/internal/ui/theme"
	"platen/internal/viewers/view"
	"platen/internal/web"
)

// Viewer shows one DOCX or PPTX file.
type Viewer struct {
	doc  view.Doc
	page *web.Page
	// slides is set for a PPTX file.
	slides bool

	scale        float64
	fitted, rail bool
	// at is the page or slide in view, from 0, of count.
	at, count int
	ready     bool
}

// OpenDOCX shows a DOCX document.
func OpenDOCX(doc view.Doc) (view.Viewer, error) { return open(doc, false) }

// OpenPPTX shows a PPTX presentation.
func OpenPPTX(doc view.Doc) (view.Viewer, error) { return open(doc, true) }

func open(doc view.Doc, slides bool) (view.Viewer, error) {
	name := "docx"
	if slides {
		name = "pptx"
	}
	page, err := web.Open(doc.Host.Window(), name, theme.T().Bed)
	if err != nil {
		return nil, err
	}
	v := &Viewer{doc: doc, page: page, slides: slides, scale: 1, fitted: slides, rail: true}
	page.OnLink = doc.Host.OpenExternal
	page.OnMessage = v.message
	v.load(doc.Info)
	return v, nil
}

func (v *Viewer) load(info files.FileInfo) {
	v.page.Release()
	url := v.page.Serve(info.Path)
	go func() {
		if _, err := v.page.Invoke("open", url); err != nil {
			log.Printf("platen: open %s: %v", info.Path, err)
		}
	}()
}

func (v *Viewer) message(m web.Message) {
	switch m.Kind {
	case "ready":
		v.ready = true
		v.doc.Host.Ready()
	case "failed":
		v.doc.Fail(fmt.Errorf("%s", m.Message))
	case "state":
		num := func(k string) float64 {
			f, _ := m.State[k].(float64)
			return f
		}
		v.scale = num("scale")
		if v.slides {
			v.at, v.count = int(num("slide")), int(num("slides"))
			v.fitted, _ = m.State["fitted"].(bool)
		} else {
			v.at, v.count = int(num("page")), int(num("pages"))
		}
	}
}

func (v *Viewer) call(name string, args ...any) {
	go v.page.Invoke(name, args...)
}

func (v *Viewer) Toolbar(c *ui.Context) {
	if v.slides && kit.IconButton(c.Key("slides"), kit.IconButtonOptions{Icon: icons.PanelLeft, Label: "Slides", Active: v.rail}).Clicked() {
		v.rail = !v.rail
		v.call("rail", v.rail)
	}
	kit.ReadOnlyBadge(c)
	if step := kit.ZoomControl(c, kit.ZoomOptions{Scale: v.scale, Fit: true, Shortcuts: true}); step != 2 {
		v.Zoom(step)
	}
}

func (v *Viewer) Content(c *ui.Context) {
	v.page.Theme(v.doc.Host.View().Palette, theme.T())
	ui.WebView(c, v.page.View()).Fill()
}

func (v *Viewer) Status() view.Status {
	if v.slides {
		s := view.Status{Start: []string{"PPTX"}}
		if v.count > 0 {
			s.End = []string{fmt.Sprintf("Slide %d of %d", v.at+1, v.count)}
		}
		return s
	}
	s := view.Status{Start: []string{"DOCX"}}
	if v.count > 0 {
		s.End = []string{fmt.Sprintf("Page %d of %d", v.at+1, v.count)}
	}
	return s
}

// Zoom zooms in (1), out (-1), or fits the window (0).
func (v *Viewer) Zoom(step int) {
	if step == 0 {
		v.call("fit")
		return
	}
	lo, hi := 0.25, 4.0
	if v.slides {
		lo = 0.1
	}
	v.call("zoom", min(hi, max(lo, kit.StepZoom(v.scale, step, kit.ZoomSteps))))
}

// PrintJob prints the pages or slides as they show, one to a sheet.
func (v *Viewer) PrintJob() *view.PrintJob {
	if !v.ready {
		return nil
	}
	return &view.PrintJob{Layout: func(scale int, opts mygo.PDFOptions) ([]byte, error) {
		return v.page.PrintToPDF(scale, opts)
	}}
}

// Reload reads the file again after it changed on disk.
func (v *Viewer) Reload(info files.FileInfo) {
	v.doc.Info = info
	v.ready = false
	v.load(info)
}

func (v *Viewer) Close() { v.page.Close() }
