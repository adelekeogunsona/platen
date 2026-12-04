// Package latex edits LaTeX: completion, closing environments, an
// outline, checks of environments, braces, labels, citations and files,
// and a preview. With a TeX distribution on the system the preview is the
// PDF that TeX compiles; Platen's own renderer draws it otherwise.
package latex

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"platen/internal/files"
	"platen/internal/prefs"
	"platen/internal/tex"
	"platen/internal/ui/icons"
	"platen/internal/ui/kit"
	"platen/internal/ui/theme"
	"platen/internal/viewers/code"
	"platen/internal/viewers/pdf"
	"platen/internal/viewers/text"
	"platen/internal/viewers/view"
)

const (
	// pause is how long typing rests before the document compiles.
	pause = time.Second
	// recheck is how long typing rests before the editor's checks run.
	recheck = 400 * time.Millisecond
)

var modes = []kit.Segment{{Label: "Source", Icon: icons.Code}, {Label: "Preview", Icon: icons.Eye}}

// build is the state of the compiles.
type build struct {
	running  bool
	engine   string
	millis   int64
	failure  string
	problems []tex.Problem
	// compiled is one more than the buffer version of the last compile, 0
	// for none.
	compiled uint64
	run      int
}

// Viewer is a TeX file's editor and preview.
type Viewer struct {
	doc  view.Doc
	ed   *code.Editor
	key  string
	proj *project

	status  *tex.Status
	checked string // the engine and folder status was found for

	build  build
	pages  *pdf.Pages
	pdf    string
	edited time.Time

	checks   uint64 // the buffer version the last checks ran on
	linted   bool   // set once the checks ran
	checking bool
	lints    []problem
	editedAt time.Time
	// problems counts the problems the editor marks.
	problems int

	words   int
	counted uint64 // the buffer version words counts, plus 1

	outlineOpen bool
	preview     *Preview
}

// Open reads a TeX file, and shows a large one in the line list.
func Open(doc view.Doc) (view.Viewer, error) {
	if !doc.Untitled && doc.Info.Size > text.LargeBytes {
		return text.OpenLarge(doc, "LaTeX")
	}
	src, encoding := doc.InitialText, "UTF-8"
	if !doc.Untitled {
		var err error
		if src, encoding, err = code.Load(doc.Info.Path); err != nil {
			return nil, err
		}
	}
	v := &Viewer{doc: doc, ed: code.New(doc, src, encoding), proj: loadProject("", "")}
	v.key = doc.Info.Path
	if doc.Untitled {
		v.key = fmt.Sprintf("untitled-%p", v)
	}
	st := v.ed.St
	st.OnCompletion = v.complete
	st.OnInput = func(ev ui.InputEvent) bool {
		switch {
		case ev.Kind != ui.InputKeyDown:
		case ev.Key == ui.KeyEnter && ev.Mods == 0:
			return v.closeEnvironment(st)
		case ev.Key == ui.KeyEnter && ev.Mods == ui.Cmd:
			v.compile()
			return true
		case ev.Key == ui.KeyJ && ev.Mods == ui.Cmd|ui.Alt:
			v.reveal()
			return true
		}
		return false
	}
	v.preview = newPreview(v)
	v.findStatus()
	return v, nil
}

func (v *Viewer) dir() string {
	if v.doc.Untitled {
		return ""
	}
	return filepath.Dir(v.doc.Info.Path)
}

// findStatus looks for the system's TeX in the background, again when the
// TeX preferences change.
func (v *Viewer) findStatus() {
	p := v.doc.Host.View()
	want := p.TeXEngine + "\x00" + p.TeXFolder
	if want == v.checked {
		return
	}
	v.checked = want
	folder := p.TeXFolder
	go func() {
		s := v.doc.Host.TeX().Status(folder)
		v.doc.Host.Window().Update(func() {
			v.status = &s
			v.build.compiled = 0
		})
	}()
}

// system reports whether TeX is installed; false until the search ends.
func (v *Viewer) system() bool { return v.status != nil && v.status.Found }

func (v *Viewer) mode() string { return v.doc.Host.View().TeXMode }

// shown reports whether the preview shows: in its own mode, or beside the
// source.
func (v *Viewer) shown() bool {
	p := v.doc.Host.View()
	return p.TeXMode == "preview" || p.TeXSplit
}

// compile compiles the editor's text with the system's TeX.
func (v *Viewer) compile() {
	if !v.system() {
		return
	}
	b := &v.build
	b.run++
	run, ver := b.run, v.ed.St.Buffer.Version()
	b.running, b.compiled = true, ver+1
	p := v.doc.Host.View()
	req := tex.CompileRequest{Key: v.key, Path: v.doc.Info.Path, Text: v.ed.St.Buffer.String(), Engine: p.TeXEngine, Folder: p.TeXFolder}
	if v.doc.Untitled {
		req.Path = ""
	}
	go func() {
		res, err := v.doc.Host.TeX().Compile(req)
		v.doc.Host.Window().Update(func() { v.compiled(run, res, err) })
	}()
}

func (v *Viewer) compiled(run int, res tex.CompileResult, err error) {
	b := &v.build
	if run != b.run || res.Canceled {
		return
	}
	b.running = false
	if err != nil {
		b.failure, b.problems = err.Error(), nil
		v.showProblems()
		return
	}
	b.failure, b.engine, b.millis, b.problems = "", res.Engine, res.Millis, res.Problems
	v.showProblems()
	if res.PDF == "" || res.PDF == v.pdf {
		return
	}
	pages, err := pdf.OpenPages(v.doc.Host.Window(), res.PDF)
	if err != nil {
		b.failure = err.Error()
		return
	}
	pages.OnURI = v.doc.Host.OpenExternal
	pages.OnDoubleClick = v.locate
	if old := v.pages; old != nil {
		pages.Follow(old)
		old.Close()
	}
	v.pages, v.pdf = pages, res.PDF
}

// locate shows the source line of a point double-clicked in the PDF.
func (v *Viewer) locate(page int, x, y float64) {
	key := v.key
	go func() {
		line, err := v.doc.Host.TeX().Inverse(key, page+1, x, y)
		if err != nil || line == nil {
			return
		}
		v.doc.Host.Window().Update(func() {
			if line.File != "" {
				v.doc.Host.OpenPaths([]string{line.File})
				return
			}
			v.goToLine(line.Line - 1)
		})
	}()
}

// goToLine puts the caret on a line, from 0, in the source.
func (v *Viewer) goToLine(line int) {
	if v.mode() == "preview" {
		v.doc.Host.SetView(func(p *prefs.ViewPrefs) { p.TeXMode = "source" })
	}
	st := v.ed.St
	st.GoTo(editor.Pos{Line: min(max(line, 0), st.Buffer.LineCount()-1)})
	st.ScrollTo(line)
}

// reveal marks the caret's line in the compiled PDF.
func (v *Viewer) reveal() {
	if !v.system() {
		v.preview.reveal(v.ed.St.CursorPos().Line)
		return
	}
	if v.mode() == "source" && !v.doc.Host.View().TeXSplit {
		v.doc.Host.SetView(func(p *prefs.ViewPrefs) { p.TeXSplit = true })
	}
	line, key := v.ed.St.CursorPos().Line+1, v.key
	go func() {
		pt, err := v.doc.Host.TeX().Forward(key, "", line)
		if err != nil || pt == nil {
			return
		}
		v.doc.Host.Window().Update(func() {
			if v.pages != nil {
				v.pages.Show(pdf.Match{Page: pt.Page - 1, X: pt.X, Y: pt.Y, W: pt.Width, H: pt.Height})
			}
		})
	}()
}

var includeCommand = regexp.MustCompile(`\\(?:input|include|subfile|import\s*\{[^}]*\})\s*\{([^}]+)\}`)

// knownToChecks are TeX's warnings the editor's own checks also mark.
var knownToChecks = regexp.MustCompile(`^(?:Reference|Citation) .* undefined|^There were undefined (?:references|citations)`)

// compileProblems are the problems of the last compile as diagnostics. A
// problem in another file marks the line that includes it, or the first.
func (v *Viewer) compileProblems() []problem {
	buf := v.ed.St.Buffer
	var out []problem
	for _, p := range v.build.problems {
		if p.Severity == "warning" && knownToChecks.MatchString(p.Message) {
			continue
		}
		n, msg := p.Line, p.Message
		if p.File != "" {
			n = v.includeLine(p.File)
			msg = fmt.Sprintf("%s, line %d: %s", filepath.Base(p.File), p.Line, p.Message)
		}
		line := min(max(n, 1), buf.LineCount()) - 1
		text := buf.Line(line)
		start := buf.Offset(editor.Pos{Line: line, Col: len(text) - len(strings.TrimLeft(text, " \t"))})
		sev := editor.SeverityWarning
		if p.Severity == "error" {
			sev = editor.SeverityError
		}
		out = append(out, problem{Start: start, End: buf.Offset(editor.Pos{Line: line}) + len(text), Severity: sev, Message: msg, Source: "TeX"})
	}
	return out
}

// includeLine is the line, from 1, that includes the file at path, or 1.
func (v *Viewer) includeLine(path string) int {
	buf := v.ed.St.Buffer
	for i := range buf.LineCount() {
		text := buf.Line(i)
		if !strings.Contains(text, `\`) {
			continue
		}
		for _, m := range includeCommand.FindAllStringSubmatch(text, -1) {
			if t := resolve(v.dir(), m[1]); t == path || t+".tex" == path {
				return i + 1
			}
		}
	}
	return 1
}

func (v *Viewer) showProblems() {
	all := append(append([]problem(nil), v.lints...), v.compileProblems()...)
	v.problems = len(all)
	v.ed.St.SetDiagnostics(v.checks, all)
}

// check runs the editor's checks in the background once typing rests.
func (v *Viewer) check(c *ui.Context) {
	buf := v.ed.St.Buffer
	ver := buf.Version()
	if v.linted && ver == v.checks || v.checking {
		return
	}
	if v.editedAt.IsZero() {
		v.editedAt = c.Now()
	}
	if wait := recheck - c.Now().Sub(v.editedAt); wait > 0 && v.linted {
		c.After(wait)
		return
	}
	v.editedAt, v.checking = time.Time{}, true
	src, dir := buf.String(), v.dir()
	go func() {
		proj := loadProject(src, dir)
		lints := lint(src, proj, dir)
		v.doc.Host.Window().Update(func() {
			v.checking = false
			v.proj, v.lints, v.checks, v.linted = proj, lints, ver, true
			v.showProblems()
		})
	}()
}

// autoCompile compiles when the preview shows and the text changed, after
// typing rests.
func (v *Viewer) autoCompile(c *ui.Context) {
	if !v.system() || !v.shown() {
		return
	}
	ver := v.ed.St.Buffer.Version() + 1
	if ver == v.build.compiled {
		return
	}
	if v.build.compiled == 0 {
		v.compile()
		return
	}
	if v.edited.IsZero() {
		v.edited = c.Now()
	}
	if wait := pause - c.Now().Sub(v.edited); wait > 0 {
		c.After(wait)
		return
	}
	v.edited = time.Time{}
	v.compile()
}

func (v *Viewer) Toolbar(c *ui.Context) {
	if v.ed.ReadOnly {
		kit.ReadOnlyBadge(c)
	}
	sel := 0
	if v.mode() == "preview" {
		sel = 1
	}
	kit.Segmented(c, &sel, modes)
	if mode := []string{"source", "preview"}[sel]; mode != v.mode() {
		v.doc.Host.SetView(func(p *prefs.ViewPrefs) { p.TeXMode = mode })
	}
	v.outlineMenu(c)
	if v.system() {
		if kit.IconButton(c.Key("compile"), kit.IconButtonOptions{Icon: icons.Play, Label: "Compile", Shortcut: "Ctrl+Enter", Disabled: v.build.running}).Clicked() {
			v.compile()
		}
		if kit.IconButton(c.Key("reveal"), kit.IconButtonOptions{Icon: icons.LocateFixed, Label: "Show in PDF", Shortcut: "Ctrl+Alt+J", Disabled: v.pages == nil && v.shown()}).Clicked() {
			v.reveal()
		}
	}
	if step := kit.ZoomControl(c, kit.ZoomOptions{Scale: v.ed.Scale(), Shortcuts: true}); step != 2 {
		v.Zoom(step)
	}
	if v.mode() != "source" {
		return
	}
	p := v.doc.Host.View()
	wrap, split, minimap := p.WrapText, p.TeXSplit, p.Minimap
	if code.Toolbar(c, code.ToolbarOptions{Wrap: &wrap, Split: &split, Minimap: &minimap, FindOpen: v.ed.FindOpen(), ToggleFind: v.ed.ToggleFind}) {
		v.doc.Host.SetView(func(p *prefs.ViewPrefs) { p.WrapText, p.TeXSplit, p.Minimap = wrap, split, minimap })
	}
}

// outlineMenu lists the headings; choosing one shows its line.
func (v *Viewer) outlineMenu(c *ui.Context) {
	t := theme.T()
	m := ui.MenuBase(c.Key("outline"), &v.outlineOpen)
	m.Trigger.Children(func() {
		kit.IconButton(c, kit.IconButtonOptions{Icon: icons.ListTree, Label: "Outline", Active: v.outlineOpen, Open: v.outlineOpen})
	})
	m.Popup(func(panel ui.Element) {
		kit.MenuPanel(panel).AttachTo(m.Trigger, ui.AnchorBottomRight, ui.AnchorTopRight).Margin(6, 0, 0, 0).MaxHeight(480).MaxWidth(360)
		entries := outline(v.ed.St.Buffer)
		if len(entries) == 0 {
			ui.Text(c, "This document has no headings.").FontSize(theme.TextSM).TextColor(t.InkMuted).Padding(6, 8)
			return
		}
		for _, e := range entries {
			it := m.Item().Row().MinHeight(28).AlignItems(ui.Center).Padding(0, 8, 0, 8+float32(e.depth)*14).
				Radius(theme.RadiusXS).FontSize(theme.TextSM).Label(e.title)
			ink, weight := t.Ink, 500
			if e.depth > 0 {
				ink, weight = t.InkMuted, 400
			}
			if it.Highlighted() {
				it.Background(t.SurfaceHover)
			}
			it.Children(func() { ui.Text(c, e.title).TextColor(ink).FontWeight(weight).SingleLine().Ellipsis("…") })
			if it.Clicked() {
				v.goToLine(e.line)
			}
		}
	})
}

// Banner tells that no TeX is installed while the preview shows.
func (v *Viewer) Banner(c *ui.Context) {
	if v.status == nil || v.system() || !v.shown() {
		return
	}
	kit.Banner(c, kit.BannerInfo, "Platen found no TeX.", "Install TeX Live, MiKTeX, TinyTeX or Tectonic to see this document as a PDF.", func() {
		if kit.Button(c, kit.ButtonOptions{Label: "TeX preferences", Size: kit.SM}).Clicked() {
			v.doc.Host.OpenPreferences()
		}
	})
}

func (v *Viewer) Content(c *ui.Context) {
	defer v.doc.Host.Ready()
	v.findStatus()
	v.check(c)
	v.autoCompile(c)
	p := v.doc.Host.View()
	t := theme.T()
	source := func() {
		v.ed.View(c, code.Options{Wrap: p.WrapText, Minimap: p.Minimap, Gutter: true}).AutoFocus()
	}
	switch {
	case p.TeXMode == "preview":
		v.previewPane(c)
	case p.TeXSplit:
		ui.Row(c).Fill().AlignItems(ui.Stretch).Children(func() {
			ui.Column(c).Grow(1).Basis(0).MinWidth(0).Children(source)
			ui.Box(c).Width(1).Shrink(0).Background(t.LineSoft)
			ui.Column(c).Grow(1).Basis(0).MinWidth(0).Children(func() { v.previewPane(c) })
		})
	default:
		source()
	}
}

// previewPane is the compiled PDF, what shows before TeX writes one, or
// Platen's own rendering when no TeX is installed.
func (v *Viewer) previewPane(c *ui.Context) {
	t := theme.T()
	switch {
	case v.status == nil:
		ui.Box(c).Fill().Background(t.Bed)
	case !v.system():
		v.preview.view(c)
	case v.pages != nil:
		v.pages.View(c)
	default:
		b := &v.build
		ui.Column(c).Fill().Center().Padding(24).Gap(12).Background(t.Bed).Children(func() {
			if b.running || (b.engine == "" && b.failure == "") {
				ui.Row(c).AlignItems(ui.Center).Gap(8).TextColor(t.InkMuted).FontSize(theme.TextSM).Children(func() {
					spin := icons.IconStroke(c, icons.LoaderCircle, 14, 2)
					spin.Rotate(float32(c.Now().UnixMilli()%1000) / 1000 * 360)
					c.After(time.Second / 30)
					ui.Text(c, "Compiling")
				})
				return
			}
			msg := b.failure
			if msg == "" {
				msg = "TeX wrote no PDF. The problems show in the source."
			}
			ui.Text(c, msg).FontSize(theme.TextSM).TextColor(t.InkMuted).TextAlign(ui.Center).MaxWidth(384)
			if b.failure != "" && kit.Button(c, kit.ButtonOptions{Label: "TeX preferences", Size: kit.SM}).Clicked() {
				v.doc.Host.OpenPreferences()
			}
		})
	}
}

func (v *Viewer) buildStatus() string {
	b := &v.build
	switch {
	case !v.system():
		return ""
	case b.running:
		return "Compiling…"
	case b.failure != "":
		return "Compile failed"
	case b.engine == "":
		return ""
	}
	return fmt.Sprintf("%s · %.1f s", b.engine, float64(b.millis)/1000)
}

func (v *Viewer) Status() view.Status {
	source := v.mode() == "source"
	s := view.Status{Start: []string{"TeX", v.buildStatus(), v.ed.Encoding}}
	if v.build.failure != "" {
		s.Danger = "Compile failed"
	}
	if source {
		s.Start = append(s.Start, v.ed.Format.Labels()[0])
		n := v.problems
		problems := "No problems"
		switch {
		case n == 1:
			problems = "1 problem"
		case n > 1:
			problems = strconv.Itoa(n) + " problems"
		}
		if n > 0 {
			s.Warning = problems
		}
		s.End = append(append([]string{problems}, v.ed.CursorStatus()...), v.ed.MatchStatus())
	}
	if ver := v.ed.St.Buffer.Version(); ver+1 != v.counted {
		v.counted, v.words = ver+1, countWords(v.ed.St.Buffer.String())
	}
	words := view.GroupDigits(v.words) + " words"
	if v.words == 1 {
		words = "1 word"
	}
	s.End = append(s.End, words, v.ed.SaveStatus())
	return s
}

func (v *Viewer) Dirty() bool  { return v.ed.Dirty() }
func (v *Viewer) Text() []byte { return v.ed.Text() }

func (v *Viewer) Saved(info files.FileInfo) {
	v.doc.Info = info
	v.ed.Saved(info)
	if v.doc.Untitled {
		v.doc.Untitled = false
		v.closeBuilds()
		v.key, v.build.compiled = info.Path, 0
	}
}

// Zoom zooms the PDF in preview mode, and the source's text otherwise.
func (v *Viewer) Zoom(step int) {
	if v.mode() == "preview" && v.pages != nil {
		v.pages.SetZoom(step)
		return
	}
	v.ed.Zoom(step)
}

// Find opens the find bar of the source.
func (v *Viewer) Find() {
	if v.mode() == "preview" {
		v.doc.Host.SetView(func(p *prefs.ViewPrefs) { p.TeXMode = "source" })
	}
	v.ed.Find()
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

// PrintJob prints the compiled PDF, compiling unsaved edits first, or
// Platen's own rendering when no TeX is installed.
func (v *Viewer) PrintJob() *view.PrintJob {
	if !v.system() {
		return v.preview.printJob()
	}
	job := &view.PrintJob{}
	p := v.doc.Host.View()
	// Print compiles in a build folder of its own, so the compiles of the
	// editor and of print never cancel each other.
	req := tex.CompileRequest{Key: v.printKey(), Path: v.doc.Info.Path, Text: v.ed.St.Buffer.String(), Engine: p.TeXEngine, Folder: p.TeXFolder}
	if v.doc.Untitled {
		req.Path = ""
	}
	current := v.build.compiled == v.ed.St.Buffer.Version()+1 && v.pdf != ""
	last := v.pdf
	job.Prepare = func() error {
		if current {
			job.PDF = last
			return nil
		}
		res, err := v.doc.Host.TeX().Compile(req)
		if err != nil {
			return err
		}
		if res.Canceled {
			return fmt.Errorf("A later print of this document replaced this one.")
		}
		if res.PDF == "" {
			return fmt.Errorf("TeX wrote no PDF. The problems show in the source.")
		}
		job.PDF = res.PDF
		return nil
	}
	return job
}

func (v *Viewer) printKey() string { return "print:" + v.key }

func (v *Viewer) Close() {
	v.build.run++
	if v.pages != nil {
		v.pages.Close()
	}
	v.preview.close()
	v.closeBuilds()
}

// closeBuilds deletes the build folders of the editor and of print.
func (v *Viewer) closeBuilds() {
	v.doc.Host.TeX().Close(v.key)
	v.doc.Host.TeX().Close(v.printKey())
}
