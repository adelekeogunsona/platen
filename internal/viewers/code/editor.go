package code

import (
	"fmt"
	"os"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"platen/internal/files"
	"platen/internal/ui/kit"
	"platen/internal/ui/theme"
	"platen/internal/viewers/view"
)

// Load reads a file's text and names its encoding: UTF-8, or Latin-1 for
// bytes that are not UTF-8.
func Load(path string) (text, encoding string, err error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", "", err
	}
	text, encoding = view.DecodeText(data)
	return text, encoding, nil
}

// Editor is a text editor of one document, as every editable viewer
// shows it.
type Editor struct {
	St       *editor.State
	Format   Format
	Encoding string
	// ReadOnly is set for files that are not writable or not UTF-8, so a
	// save cannot damage them.
	ReadOnly bool
	Untitled bool
	// Language names the highlighting, "Plain text" when none.
	Language string

	host      view.Host
	zoom      float64
	findOpen  bool
	closeFind bool
	focusText bool
	query     string
	wheel     float32
	mm        minimap
}

// New makes the editor of doc's text. A file that is not UTF-8 opens
// read-only.
func New(doc view.Doc, text, encoding string) *Editor {
	e := &Editor{
		Format:   DetectFormat(text),
		Encoding: encoding,
		ReadOnly: !doc.Untitled && (!doc.Info.Writable || encoding != "UTF-8"),
		Untitled: doc.Untitled,
		host:     doc.Host,
		zoom:     doc.Host.View().TextZoom,
		mm:       minimap{grab: -1},
	}
	buf := editor.NewBuffer(text)
	lang := editor.LanguageForText(doc.Info.Name, text)
	buf.SetLanguage(lang)
	e.Language = "Plain text"
	if lang != nil {
		e.Language = lang.Name
	}
	indent := editor.IndentSpaces
	if e.Format.Tabs {
		indent = editor.IndentTabs
	}
	e.St = &editor.State{
		Buffer:        buf,
		ReadOnly:      e.ReadOnly,
		TabSize:       e.Format.Indent,
		Indent:        indent,
		LineHeight:    1.5,
		Label:         doc.Info.Name,
		RenderFindBar: e.renderFind,
	}
	return e
}

// Options choose how View shows the editor.
type Options struct {
	Wrap, Minimap, Gutter bool
	// Prose sets the text in the prose font at the prose size and
	// leading, in a centered column of rendered prose's width.
	Prose bool
}

// View builds the editor, with the minimap at its end when o.Minimap.
func (e *Editor) View(c *ui.Context, o Options) ui.Element {
	t := theme.T()
	st := e.St
	st.Theme = Theme(t)
	st.Font = ui.Font{Family: t.Mono, Size: float32(theme.TextBase * e.zoom)}
	st.LineHeight = 1.5
	if o.Prose {
		st.Font = ui.Font{Family: t.Prose, Size: float32(theme.TextProse * e.zoom)}
		st.LineHeight = theme.LeadingProse
		st.Theme = ProseTheme(t)
	}
	st.NoIndentGuides, st.NoActiveLine, st.NoFolding = o.Prose, o.Prose, o.Prose
	st.SoftWrap = o.Wrap
	st.LineNumbers = editor.LineNumbersOff
	if o.Gutter {
		st.LineNumbers = editor.LineNumbersOn
	}
	e.findOpen = false
	row := ui.Row(c.Key("code")).Grow(1).MinHeight(0).AlignItems(ui.Stretch).Background(t.Paper)
	row.HandleInput(func(ev ui.InputEvent) bool { return e.wheelZoom(c, ev) })
	row.Children(func() {
		var ed ui.Element
		if o.Prose {
			ui.Row(c).Grow(1).MinWidth(0).Justify(ui.Center).AlignItems(ui.Stretch).Children(func() {
				col := ui.Column(c).Grow(1).MinWidth(0).MaxWidth(theme.ContainerProse+48).Padding(40, 24, 0, 24)
				col.Children(func() { ed = editor.View(c, st).Grow(1).MinHeight(0) })
			})
		} else {
			ed = editor.View(c, st).Grow(1).MinWidth(0)
		}
		if e.focusText {
			e.focusText = false
			ed.Focus()
		}
		if o.Minimap {
			e.mm.view(c, st, max(e.Format.Indent, 1))
		}
	})
	return row
}

// wheelZoom zooms with Ctrl and the wheel, a step for each notch.
func (e *Editor) wheelZoom(c *ui.Context, ev ui.InputEvent) bool {
	switch {
	case ev.Kind == ui.InputZoom:
		e.wheel += float32(ev.Scale-1) * 400
	case ev.Kind == ui.InputScroll && ev.Mods&ui.Cmd != 0:
		e.wheel -= ev.DY
	default:
		return false
	}
	for e.wheel >= 40 {
		e.wheel -= 40
		e.Zoom(1)
	}
	for e.wheel <= -40 {
		e.wheel += 40
		e.Zoom(-1)
	}
	c.Invalidate()
	return true
}

// Zoom steps the text size in (1) or out (-1), or back to 100% (0).
func (e *Editor) Zoom(step int) {
	if step == 0 {
		e.zoom = 1
		return
	}
	e.zoom = kit.StepZoom(e.zoom, step, kit.TextZoomSteps)
}

// Scale is the text zoom.
func (e *Editor) Scale() float64 { return e.zoom }

// Find opens the find bar with the query focused.
func (e *Editor) Find() { e.St.Run(editor.Find) }

// FindOpen reports whether the find bar showed in the last frame.
func (e *Editor) FindOpen() bool { return e.findOpen }

// ToggleFind opens the find bar, or closes it and focuses the text.
func (e *Editor) ToggleFind() {
	if e.findOpen {
		e.closeFind = true
		return
	}
	e.Find()
}

// Dirty reports unsaved edits: any text in an untitled file.
func (e *Editor) Dirty() bool {
	if e.Untitled {
		return e.St.Buffer.Len() > 0
	}
	return e.St.Buffer.Modified()
}

// Text is the text to save.
func (e *Editor) Text() []byte { return []byte(e.St.Buffer.String()) }

// Saved marks the text as on disk at info.
func (e *Editor) Saved(info files.FileInfo) {
	e.St.Buffer.MarkSaved()
	e.Untitled = false
	e.Encoding = "UTF-8"
	e.ReadOnly = !info.Writable
	e.St.ReadOnly = e.ReadOnly
}

// Reload puts the text read from disk in the editor. It replaces only the
// changed middle, so the scroll and the carets stay put.
func (e *Editor) Reload(text, encoding string) {
	buf := e.St.Buffer
	cur := buf.String()
	if cur != text {
		start, n := 0, min(len(cur), len(text))
		for start < n && cur[start] == text[start] {
			start++
		}
		for start > 0 && !utf8.RuneStart(cur[start]) {
			start--
		}
		end := 0
		for end < n-start && cur[len(cur)-1-end] == text[len(text)-1-end] {
			end++
		}
		for end > 0 && !utf8.RuneStart(cur[len(cur)-end]) {
			end--
		}
		buf.EditRemote(editor.Edit{Start: start, End: len(cur) - end, Text: text[start : len(text)-end]})
	}
	buf.MarkSaved()
	e.Encoding = encoding
}

// CursorStatus is "Ln 25, Col 39", then how many characters the
// selections hold.
func (e *Editor) CursorStatus() []string {
	st := e.St
	head := st.Cursor()
	pos := st.Buffer.Pos(head)
	line := st.Buffer.Line(pos.Line)
	col := utf8.RuneCountInString(line[:min(pos.Col, len(line))]) + 1
	out := []string{fmt.Sprintf("Ln %s, Col %d", view.GroupDigits(pos.Line+1), col)}
	selected := 0
	for _, s := range st.Selections() {
		a, b := min(s.Anchor, s.Head), max(s.Anchor, s.Head)
		selected += utf8.RuneCountInString(st.Buffer.Slice(a, b))
	}
	if selected > 0 {
		out = append(out, view.GroupDigits(selected)+" selected")
	}
	return out
}

// MatchStatus is "1 match" or "4 matches" while the find bar holds a query.
func (e *Editor) MatchStatus() string {
	if !e.findOpen || e.query == "" {
		return ""
	}
	count, _ := e.St.FindMatches()
	if count == 1 {
		return "1 match"
	}
	return view.GroupDigits(count) + " matches"
}

// SaveStatus is "Read-only", "Unsaved" or "Saved".
func (e *Editor) SaveStatus() string {
	switch {
	case e.ReadOnly:
		return "Read-only"
	case e.Dirty():
		return "Unsaved"
	}
	return "Saved"
}

// FileStatus is the language, the encoding, the line ending and the
// indentation.
func (e *Editor) FileStatus() []string {
	return append([]string{e.Language, e.Encoding}, e.Format.Labels()...)
}
