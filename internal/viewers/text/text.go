// Package text shows plain text and code: syntax highlighting, line
// numbers, find, line wrap, the minimap and zoom. Files above 8 MB open
// read-only in an indexed list of their lines.
package text

import (
	"github.com/egoist/mygo/ui"

	"platen/internal/files"
	"platen/internal/prefs"
	"platen/internal/viewers/code"
	"platen/internal/viewers/view"
)

// LargeBytes is the size from which text opens read-only in the line list.
const LargeBytes = 8 << 20

// Open shows a text file, or the line list of a large one.
func Open(doc view.Doc) (view.Viewer, error) {
	if !doc.Untitled && doc.Info.Size > LargeBytes {
		return OpenLarge(doc, "Plain text")
	}
	text, encoding := doc.InitialText, "UTF-8"
	if !doc.Untitled {
		var err error
		if text, encoding, err = code.Load(doc.Info.Path); err != nil {
			return nil, err
		}
	}
	return &Viewer{doc: doc, ed: code.New(doc, text, encoding)}, nil
}

// Viewer is the editor of a plain text or code file.
type Viewer struct {
	doc view.Doc
	ed  *code.Editor
}

func (v *Viewer) Toolbar(c *ui.Context) {
	p := v.doc.Host.View()
	wrap, minimap := p.WrapText, p.Minimap
	if code.Toolbar(c, code.ToolbarOptions{
		ReadOnly: v.ed.ReadOnly, Scale: v.ed.Scale(), Zoom: v.ed.Zoom,
		Wrap: &wrap, Minimap: &minimap, FindOpen: v.ed.FindOpen(), ToggleFind: v.ed.ToggleFind,
	}) {
		v.doc.Host.SetView(func(p *prefs.ViewPrefs) { p.WrapText, p.Minimap = wrap, minimap })
	}
}

func (v *Viewer) Content(c *ui.Context) {
	p := v.doc.Host.View()
	v.ed.View(c, code.Options{Wrap: p.WrapText, Minimap: p.Minimap, Gutter: true}).AutoFocus()
	v.doc.Host.Ready()
}

func (v *Viewer) Status() view.Status {
	end := append(v.ed.CursorStatus(), v.ed.MatchStatus(), v.ed.SaveStatus())
	return view.Status{Start: v.ed.FileStatus(), End: end}
}

func (v *Viewer) Close() {}

func (v *Viewer) Dirty() bool               { return v.ed.Dirty() }
func (v *Viewer) Text() []byte              { return v.ed.Text() }
func (v *Viewer) Saved(info files.FileInfo) { v.doc.Info = info; v.ed.Saved(info) }
func (v *Viewer) Zoom(step int)             { v.ed.Zoom(step) }
func (v *Viewer) Find()                     { v.ed.Find() }
func (v *Viewer) PrintJob() *view.PrintJob  { return v.ed.PrintJob(v.doc.Info.Name) }

// Reload reads the file again after it changed on disk.
func (v *Viewer) Reload(info files.FileInfo) {
	text, encoding, err := code.Load(info.Path)
	if err != nil {
		v.doc.Host.Toast(err.Error())
		return
	}
	v.doc.Info = info
	v.ed.Reload(text, encoding)
}
