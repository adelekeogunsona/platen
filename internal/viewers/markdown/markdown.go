// Package markdown edits Markdown in three modes: a live preview that
// hides the marks and draws the blocks as they read, the raw source with
// an optional rendered preview beside it, and the rendered document.
package markdown

import (
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	md "github.com/egoist/mygo/ui/markdown"

	"platen/internal/files"
	"platen/internal/prefs"
	"platen/internal/ui/icons"
	"platen/internal/ui/kit"
	"platen/internal/ui/theme"
	"platen/internal/viewers/code"
	"platen/internal/viewers/text"
	"platen/internal/viewers/view"
	"platen/internal/web"
)

// liveLimit is the size from which Markdown opens in its source, as the
// live preview lays out every block.
const liveLimit = 1 << 20

var modes = []kit.Segment{
	{Label: "Live", Icon: icons.Pencil},
	{Label: "Source", Icon: icons.Code},
	{Label: "Preview", Icon: icons.Eye},
}

var modeIDs = []string{"live", "source", "preview"}

// Viewer is a Markdown file's editor and preview.
type Viewer struct {
	doc  view.Doc
	ed   *code.Editor
	big  bool
	live live
	md   md.Options
	// shown is the mode of the last frame.
	shown  string
	copied map[int]time.Time
	words  int
	// counted is the buffer version words counts, plus 1.
	counted uint64
	// prose is the text the rendered preview drew last, and its inline
	// HTML written as Markdown.
	prose, proseMD string
	htmlImages     htmlImages
	// opened and closed are the <details> opened and closed by a click,
	// by their keys.
	opened, closed map[string]bool
	// previewScroll and sideScroll keep the scroll of the rendered preview
	// and of the side preview while their tab or mode is away.
	previewScroll, sideScroll ui.ScrollState
}

// Open reads a Markdown file, and shows a large one in the line list.
func Open(doc view.Doc) (view.Viewer, error) {
	if !doc.Untitled && doc.Info.Size > text.LargeBytes {
		return text.OpenLarge(doc, "Markdown")
	}
	src, encoding := doc.InitialText, "UTF-8"
	if !doc.Untitled {
		var err error
		if src, encoding, err = code.Load(doc.Info.Path); err != nil {
			return nil, err
		}
	}
	v := &Viewer{doc: doc, ed: code.New(doc, src, encoding), big: len(src) > liveLimit}
	v.ed.St.OnDefinition = v.followLink
	v.ed.St.OnInput = func(ev ui.InputEvent) bool {
		switch ev.Kind {
		case ui.InputPointerDown, ui.InputKeyDown, ui.InputText:
			v.live.placed = true
		}
		return isPaste(ev) && v.pasteImage()
	}
	return v, nil
}

// mode is "live", "source" or "preview": source for a file too large for
// the live preview.
func (v *Viewer) mode() string {
	m := v.doc.Host.View().MarkdownMode
	if m == "live" && v.big {
		return "source"
	}
	return m
}

func (v *Viewer) setMode(m string) {
	v.doc.Host.SetView(func(p *prefs.ViewPrefs) { p.MarkdownMode = m })
}

func (v *Viewer) Toolbar(c *ui.Context) {
	if v.ed.ReadOnly {
		kit.ReadOnlyBadge(c)
	}
	mode := v.mode()
	sel := 0
	for i, id := range modeIDs {
		if id == mode {
			sel = i
		}
	}
	kit.Segmented(c, &sel, modes)
	if modeIDs[sel] != mode {
		mode = modeIDs[sel]
		v.setMode(mode)
	}
	p := v.doc.Host.View()
	o := code.ToolbarOptions{Scale: v.ed.Scale(), Zoom: v.ed.Zoom, FindOpen: v.ed.FindOpen(), ToggleFind: v.ToggleFind}
	wrap, split, minimap := p.WrapMarkdown, p.MarkdownSplit, p.Minimap
	if mode == "source" {
		o.Wrap, o.Split = &wrap, &split
	}
	if mode != "preview" {
		o.Minimap = &minimap
	}
	if code.Toolbar(c, o) {
		v.doc.Host.SetView(func(p *prefs.ViewPrefs) { p.WrapMarkdown, p.MarkdownSplit, p.Minimap = wrap, split, minimap })
	}
}

func (v *Viewer) Content(c *ui.Context) {
	defer v.doc.Host.Ready()
	mode := v.mode()
	if mode != "live" && v.shown == "live" {
		v.clearLive()
	}
	v.shown = mode
	p := v.doc.Host.View()
	switch mode {
	case "preview":
		v.preview(c, "preview")
	case "live":
		v.applyLive(c)
		el := v.ed.View(c, code.Options{Wrap: true, Minimap: p.Minimap, Prose: true}).AutoFocus()
		w := el.Bounds().W
		if p.Minimap {
			w -= 96
		}
		if w = min(w, theme.ContainerProse+48) - 48; w > 0 && w != v.live.width {
			v.live.width = w
			c.Invalidate()
		}
	default:
		if !p.MarkdownSplit {
			v.ed.View(c, code.Options{Wrap: p.WrapMarkdown, Minimap: p.Minimap, Gutter: true}).AutoFocus()
			return
		}
		t := theme.T()
		ui.Row(c).Fill().AlignItems(ui.Stretch).Children(func() {
			ui.Column(c).Grow(1).Basis(0).MinWidth(0).Children(func() {
				v.ed.View(c, code.Options{Wrap: p.WrapMarkdown, Minimap: p.Minimap, Gutter: true}).AutoFocus()
			})
			ui.Box(c).Width(1).Shrink(0).Background(t.Line)
			ui.Column(c).Grow(1).Basis(0).MinWidth(0).Children(func() { v.preview(c, "side") })
		})
	}
}

// clearLive shows the text as it is again.
func (v *Viewer) clearLive() {
	st := v.ed.St
	st.SetReplacements(nil)
	st.SetLineStyles(nil)
	st.LineBackgrounds, st.TextBackgrounds = nil, nil
	v.live.key = liveKey{}
}

// followLink opens the link under a Ctrl+click in the live preview.
func (v *Viewer) followLink(offset int) {
	if v.shown != "live" {
		return
	}
	if dest, ok := v.live.linkAt(offset); ok {
		v.openLink(dest)
	}
}

// wordCount counts the words once the text changes, and lets the images
// of blocks of HTML go whose URLs are missing from the text.
func (v *Viewer) wordCount() int {
	if ver := v.ed.St.Buffer.Version(); ver+1 != v.counted {
		v.counted = ver + 1
		text := v.ed.St.Buffer.String()
		v.words = len(strings.Fields(text))
		v.htmlImages.prune(text)
	}
	return v.words
}

func (v *Viewer) Status() view.Status {
	mode := v.mode()
	start := []string{"Markdown", v.ed.Encoding}
	if mode == "source" {
		start = append(start, v.ed.Format.Labels()[0])
	}
	var end []string
	if mode != "preview" {
		end = append(end, v.ed.CursorStatus()...)
		end = append(end, v.ed.MatchStatus())
	}
	words := v.wordCount()
	label := view.GroupDigits(words) + " words"
	if words == 1 {
		label = "1 word"
	}
	end = append(end, label, v.ed.SaveStatus())
	return view.Status{Start: start, End: end}
}

func (v *Viewer) Close() {}

// PrintJob prints the text as rendered prose, with the images of the
// document's folder.
func (v *Viewer) PrintJob() *view.PrintJob {
	text, dir := v.ed.St.Buffer.String(), ""
	if !v.doc.Untitled {
		dir = filepath.Dir(v.doc.Info.Path)
	}
	host := v.doc.Host
	return &view.PrintJob{Layout: web.PrintLayout(host.Window(), host.View().Palette, func(p *web.Page) any {
		return web.MarkdownLayout(p, text, dir)
	})}
}

func (v *Viewer) Dirty() bool  { return v.ed.Dirty() }
func (v *Viewer) Text() []byte { return v.ed.Text() }

func (v *Viewer) Saved(info files.FileInfo) {
	v.doc.Info, v.doc.Untitled = info, false
	v.ed.Saved(info)
	v.md.LoadImage = nil
	v.htmlImages.reset()
}

func (v *Viewer) Zoom(step int) { v.ed.Zoom(step) }

// Find opens the find bar of the text, leaving the rendered preview for
// the text it searches.
func (v *Viewer) Find() {
	if v.mode() == "preview" {
		v.setMode(modeIDs[0])
	}
	v.ed.Find()
}

// ToggleFind opens or closes the find bar.
func (v *Viewer) ToggleFind() {
	if v.mode() == "preview" {
		v.Find()
		return
	}
	v.ed.ToggleFind()
}

// Reload reads the file again after it changed on disk.
func (v *Viewer) Reload(info files.FileInfo) {
	src, encoding, err := code.Load(info.Path)
	if err != nil {
		v.doc.Host.Toast(err.Error())
		return
	}
	v.doc.Info = info
	v.ed.Reload(src, encoding)
}
