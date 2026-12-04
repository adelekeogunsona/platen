package markdown

import (
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	md "github.com/egoist/mygo/ui/markdown"

	"platen/internal/ui/icons"
	"platen/internal/ui/kit"
	"platen/internal/ui/theme"
	"platen/internal/viewers/code"
)

// proseTheme is rendered Markdown on the design tokens: prose at 17 px
// and 1.7 leading, the heading sizes of the type scale, code on the code
// ground.
func proseTheme(t *theme.Tokens, zoom float64) *md.Theme {
	size := float32(theme.TextProse * zoom)
	em := func(px float32) float32 { return px / theme.TextProse }
	heading := func(px, top, bottom float32) md.HeadingStyle {
		return md.HeadingStyle{Size: em(px), Weight: 600, Color: t.Ink, Top: em(top), Bottom: em(bottom)}
	}
	return &md.Theme{
		FontSize:            size,
		Font:                t.Prose,
		CodeFont:            t.Mono,
		LineHeight:          theme.LeadingProse,
		CodeLineHeight:      1.5,
		Text:                t.Ink,
		Muted:               t.InkMuted,
		Link:                t.Accent,
		Strong:              t.Ink,
		StrongWeight:        600,
		Code:                t.Ink,
		CodeBackground:      t.Code,
		CodeSize:            0.88,
		BlockSpacing:        em(16),
		ItemSpacing:         em(4),
		ListIndent:          1.5,
		QuoteBar:            t.Line,
		QuoteText:           t.InkMuted,
		QuoteBarWidth:       3,
		Rule:                t.Line,
		CodeBlockBackground: t.Code,
		CodeBlockBorder:     t.Code,
		CodeBlockRadius:     theme.RadiusMD,
		CodeBlockPadding:    em(16),
		CodeColors:          code.Theme(t),
		TableBorder:         t.Line,
		TableHeader:         t.Paper,
		TableCellPadding:    [2]float32{12 / theme.TextProse, 8 / theme.TextProse},
		TableMaxColumn:      24,
		Mark:                t.MarkPaper,
		Checkbox:            t.Accent,
		Headings: [6]md.HeadingStyle{
			heading(theme.Text2XL, 0, 16), heading(theme.TextXL, 32, 12), heading(theme.TextLG, 28, 8),
			heading(theme.TextProse, 24, 8), heading(theme.TextProse, 24, 8), heading(theme.TextProse, 24, 8),
		},
	}
}

// options are the rendered view's hooks: links open through the shell,
// images load from the document's folder, check boxes edit the source.
func (v *Viewer) options(zoom float64) *md.Options {
	t := theme.T()
	o := &v.md
	o.Theme = proseTheme(t, zoom)
	if o.LoadImage == nil {
		dir := filepath.Dir(v.doc.Info.Path)
		if v.doc.Untitled {
			dir, _ = os.UserHomeDir()
		}
		o.LoadImage = md.FileImages(dir)
		o.OnLink = v.openLink
		o.OnTask = v.setTask
		o.CodeBlock = v.codeBlock
		o.HTML = v.htmlHook(o)
	}
	return o
}

// proseText is the text with its inline HTML written as Markdown, for the
// rendered preview.
func (v *Viewer) proseText(text string) string {
	if text != v.prose || v.proseMD == "" && text != "" {
		v.prose, v.proseMD = text, inlineHTML(text)
	}
	return v.proseMD
}

// openLink opens web and mail links in the browser and Markdown files
// beside the document in a tab.
func (v *Viewer) openLink(dest string) {
	switch {
	case strings.HasPrefix(dest, "http://"), strings.HasPrefix(dest, "https://"), strings.HasPrefix(dest, "mailto:"):
		v.doc.Host.OpenExternal(dest)
	case strings.HasPrefix(dest, "#"), strings.Contains(dest, ":"), v.doc.Untitled:
	default:
		path, _, _ := strings.Cut(dest, "#")
		if !filepath.IsAbs(path) {
			path = filepath.Join(filepath.Dir(v.doc.Info.Path), filepath.FromSlash(path))
		}
		v.doc.Host.OpenPaths([]string{path})
	}
}

// setTask writes a check box's state into the source line, from 1.
func (v *Viewer) setTask(line int, checked bool) {
	buf := v.ed.St.Buffer
	if v.ed.ReadOnly || line < 1 || line > buf.LineCount() {
		return
	}
	text := buf.Line(line - 1)
	at := strings.Index(text, "[")
	if at < 0 || at+2 >= len(text) || text[at+2] != ']' {
		return
	}
	mark := " "
	if checked {
		mark = "x"
	}
	start := buf.Offset(editor.Pos{Line: line - 1, Col: at + 1})
	buf.Edit(editor.Edit{Start: start, End: start + 1, Text: mark})
}

// codeBlock is a code block of the design: the code ground, rounded,
// with a copy button in its top right corner.
func (v *Viewer) codeBlock(c *ui.Context, b *md.CodeBlockView) {
	t := theme.T()
	th := v.md.Theme
	// The body pads its top by a quarter em, for the header row of
	// MyGo's own block. This block has no header, so its top pads as much
	// as its bottom.
	top := th.FontSize * (th.CodeBlockPadding - 0.25)
	box := ui.Column(c).Background(t.Code).Radius(theme.RadiusMD).Padding(top, 0, 0, 0)
	box.Children(func() {
		b.Body(c)
		copyButton(c, b.Code(), &v.copied, b.Index)
	})
}

// copyButton copies text, and shows a check for two seconds after.
func copyButton(c *ui.Context, text string, copied *map[int]time.Time, key int) {
	if *copied == nil {
		*copied = map[int]time.Time{}
	}
	at, ok := (*copied)[key]
	done := ok && c.Now().Sub(at) < 2*time.Second
	icon, label := icons.Copy, "Copy code"
	if done {
		icon, label = icons.Check, "Copied"
	}
	wrap := ui.Box(c.Key(key)).Absolute().Top(8).Right(8)
	wrap.Children(func() {
		if kit.IconButton(c, kit.IconButtonOptions{Icon: icon, Label: label, Small: true, IconSize: 14}).KeepFocus().Clicked() {
			c.WriteClipboard(text)
			(*copied)[key] = c.Now()
			c.After(2 * time.Second)
		}
	})
}

// preview builds the rendered document in a scrolling column of prose
// width.
func (v *Viewer) preview(c *ui.Context, key string) ui.Element {
	t := theme.T()
	text := v.proseText(v.ed.St.Buffer.String())
	o := v.options(v.ed.Scale())
	scroll := &v.previewScroll
	if key == "side" {
		scroll = &v.sideScroll
	}
	return ui.Scroll(c.Key(key)).TrackScroll(scroll).Fill().Background(t.Paper).Children(func() {
		ui.Row(c).Justify(ui.Center).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).MaxWidth(theme.ContainerProse+48).Padding(40, 24, 64, 24).
				Children(func() { md.View(c, text, o) })
		})
	})
}
