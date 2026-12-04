// Package pdf shows PDF files read-only: pages drawn by the system's
// Poppler on a worker goroutine, the outline in a rail, internal and web
// links, find, and zoom that fits the window's width until the user zooms.
package pdf

import (
	"strconv"

	"github.com/egoist/mygo/ui"

	"platen/internal/files"
	"platen/internal/ui/icons"
	"platen/internal/ui/kit"
	"platen/internal/ui/theme"
	"platen/internal/viewers/code"
	"platen/internal/viewers/view"
)

// Viewer is a PDF file's pages.
type Viewer struct {
	doc   view.Doc
	pages *Pages
	rail  bool

	// railScroll keeps the outline's scroll while the tab is away.
	railScroll ui.ScrollState

	pageInput string
	editing   bool
	shownPage int

	findOpen, findFocus bool
	query               string
}

// Open reads the PDF.
func Open(doc view.Doc) (view.Viewer, error) {
	v := &Viewer{doc: doc, rail: true, shownPage: -1}
	if err := v.open(doc.Info.Path); err != nil {
		return nil, err
	}
	return v, nil
}

func (v *Viewer) open(path string) error {
	pages, err := OpenPages(v.doc.Host.Window(), path)
	if err != nil {
		return err
	}
	pages.OnURI = v.doc.Host.OpenExternal
	pages.OnFirstPage = v.doc.Host.Ready
	v.pages = pages
	return nil
}

func (v *Viewer) Toolbar(c *ui.Context) {
	p := v.pages
	if len(p.Outline) > 0 &&
		kit.IconButton(c.Key("outline"), kit.IconButtonOptions{Icon: icons.PanelLeft, Label: "Outline", Active: v.rail}).Clicked() {
		v.rail = !v.rail
	}
	n := p.Count()
	if kit.IconButton(c.Key("prev"), kit.IconButtonOptions{Icon: icons.ChevronUp, Label: "Previous page", Disabled: p.Page() <= 0}).Clicked() {
		p.GoTo(Target{Page: p.Page() - 1})
	}
	v.pageField(c, n)
	if kit.IconButton(c.Key("next"), kit.IconButtonOptions{Icon: icons.ChevronDown, Label: "Next page", Disabled: p.Page() >= n-1}).Clicked() {
		p.GoTo(Target{Page: p.Page() + 1})
	}
	if step := kit.ZoomControl(c, kit.ZoomOptions{Scale: p.Zoom(), Fit: true, Shortcuts: true}); step != 2 {
		p.SetZoom(step)
	}
	if kit.IconButton(c.Key("find"), kit.IconButtonOptions{Icon: icons.Search, Label: "Find", Shortcut: "Ctrl+F", Active: v.findOpen}).Clicked() {
		if v.findOpen {
			v.closeFind()
		} else {
			v.Find()
		}
	}
}

// pageField is the page number to type, with the count after it.
func (v *Viewer) pageField(c *ui.Context, n int) {
	t := theme.T()
	p := v.pages
	if !v.editing && p.Page() != v.shownPage {
		v.shownPage = p.Page()
		v.pageInput = strconv.Itoa(p.Page() + 1)
	}
	digits := len(strconv.Itoa(max(n, 10)))
	box := ui.Row(c.Key("page")).Height(28).AlignItems(ui.Center).Gap(6).Padding(0, 10, 0, 8).Radius(theme.RadiusSM).
		Background(t.Surface).FontSize(theme.TextSM).FontFeatures("tnum").TextColor(t.InkMuted).Shrink(0)
	var in ui.Element
	box.Children(func() {
		in = ui.TextInputBase(c, &v.pageInput).Width(float32(digits+1) * 8).TextAlign(ui.End).TextColor(t.Ink).
			FocusRing(false).Label("Page")
		ui.Text(c, "/ "+strconv.Itoa(n)).SingleLine()
	})
	v.editing = in.Focused()
	if in.Focused() {
		box.Border(1, t.Accent).Shadow(0, 0, 0, 3, t.Selection)
	} else {
		box.Border(1, t.Line)
	}
	switch {
	case in.Submitted():
		if k, err := strconv.Atoi(v.pageInput); err == nil {
			p.GoTo(Target{Page: min(max(k, 1), n) - 1})
		}
		v.shownPage = -1
		v.editing = false
	case in.Shortcut(0, ui.KeyEscape), in.FocusLeft():
		v.shownPage = -1
	}
}

func (v *Viewer) Content(c *ui.Context) {
	t := theme.T()
	p := v.pages
	ui.Row(c).Fill().AlignItems(ui.Stretch).Background(t.Bed).Children(func() {
		if v.rail && len(p.Outline) > 0 {
			outlineRail(c, p, &v.railScroll)
		}
		ui.Column(c).Grow(1).MinWidth(0).Children(func() {
			p.View(c)
			if v.findOpen {
				v.findBar(c)
			}
		})
	})
}

// outlineRail lists the outline, the heading of the page in view marked.
func outlineRail(c *ui.Context, p *Pages, scroll *ui.ScrollState) {
	t := theme.T()
	current := -1
	for i, e := range p.Outline {
		if e.Target.Page >= 0 && e.Target.Page <= p.Page() && (current < 0 || e.Target.Page >= p.Outline[current].Target.Page) {
			current = i
		}
	}
	rail := ui.Scroll(c.Key("rail")).TrackScroll(scroll).Width(232).Shrink(0).Background(t.Paper).Padding(8).Gap(2).
		Border(1, t.LineSoft).BorderWidth(0, 1, 0, 0).Label("Outline")
	rail.Children(func() {
		for i, e := range p.Outline {
			active := i == current
			b := ui.ButtonBase(c.Key(i)).Row().Height(28).AlignItems(ui.Center).Gap(8).
				Padding(0, 10, 0, 10+float32(e.Depth)*16).Radius(theme.RadiusSM).FontSize(theme.TextSM).Label(e.Title)
			weight := 500
			ink := t.Ink
			if e.Depth > 0 {
				weight, ink = 400, t.InkMuted
			}
			switch {
			case active:
				b.Background(t.AccentSoft)
				ink = t.Accent
			case b.Hovered():
				b.Background(t.Ink.Alpha(0.06))
			}
			b.TextColor(ink)
			b.Children(func() {
				ui.Text(c, e.Title).FontWeight(weight).SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
				if e.Target.Page >= 0 {
					num := t.InkMuted
					if active {
						num = t.Accent
					}
					ui.Text(c, strconv.Itoa(e.Target.Page+1)).FontSize(theme.TextXS).FontFeatures("tnum").TextColor(num).Shrink(0)
				}
			})
			if b.Clicked() {
				p.GoTo(e.Target)
			}
		}
	})
}

func (v *Viewer) findBar(c *ui.Context) {
	p := v.pages
	count, current := p.Matches()
	bar := ui.Box(c.Key("find")).Absolute()
	code.FindBar(c, bar, &v.query, code.MatchCount(v.query, count, current), func(in ui.Element) ui.Element {
		if v.findFocus {
			v.findFocus = false
			in.Focus()
		}
		switch {
		case in.Shortcut(ui.Shift, ui.KeyEnter):
			p.Step(-1)
		case in.Submitted():
			p.Step(1)
		case in.Shortcut(0, ui.KeyEscape):
			v.closeFind()
		}
		return in
	}, func() { p.Step(-1) }, func() { p.Step(1) }, v.closeFind)
	p.Find(v.query)
}

// Find opens the find bar with the query focused.
func (v *Viewer) Find() { v.findOpen, v.findFocus = true, true }

func (v *Viewer) closeFind() {
	v.findOpen = false
	v.pages.ClearFind()
}

func (v *Viewer) Status() view.Status {
	end := []string{view.FormatBytes(v.doc.Info.Size)}
	if count, _ := v.pages.Matches(); v.findOpen && v.query != "" {
		label := view.GroupDigits(count) + " matches"
		if count == 1 {
			label = "1 match"
		}
		end = append([]string{label}, end...)
	}
	return view.Status{Start: []string{"PDF"}, End: end}
}

// Zoom zooms in (1), out (-1), or fits the window's width (0).
func (v *Viewer) Zoom(step int) { v.pages.SetZoom(step) }

// PrintJob prints the file as it is.
func (v *Viewer) PrintJob() *view.PrintJob { return &view.PrintJob{PDF: v.doc.Info.Path} }

// Reload opens the file again after it changed on disk, at the same zoom
// and scroll.
func (v *Viewer) Reload(info files.FileInfo) {
	old := v.pages
	v.doc.Info = info
	if err := v.open(info.Path); err != nil {
		v.doc.Host.Toast(err.Error())
		return
	}
	v.pages.Follow(old)
	old.Close()
}

func (v *Viewer) Close() { v.pages.Close() }
