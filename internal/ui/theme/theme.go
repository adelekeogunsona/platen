// Package theme holds Platen's design tokens: the colors of each palette in
// light and dark, the bundled fonts, the type scale, radii and shadows.
package theme

import (
	"embed"
	"log"
	"slices"
	"sync"
	"sync/atomic"

	"github.com/egoist/mygo/ui"
)

// WithEmoji follows family with fontconfig's emoji family, so emoji that
// family lacks draw from the system's color emoji font. Later in the list,
// fontconfig would pick a font of plain glyphs for them first.
func WithEmoji(family string) string { return family + ", emoji" }

// Font families of the interface, of prose and of code.
const (
	FontUI    = "Geist"
	FontProse = "Source Serif 4"
	FontMono  = "Geist Mono"
)

// Type scale in DIPs.
const (
	Text2XS   = 11
	TextXS    = 12
	TextSM    = 13
	TextBase  = 14
	TextMD    = 16
	TextProse = 17
	TextLG    = 20
	TextXL    = 28
	Text2XL   = 40
)

// Line heights, as multiples of the font size.
const (
	LeadingTight  = 1.15
	LeadingSnug   = 1.35
	LeadingNormal = 1.5
	LeadingProse  = 1.7
)

// Corner radii in DIPs.
const (
	RadiusXS = 4
	RadiusSM = 6
	RadiusMD = 10
	RadiusLG = 14
)

// ContainerProse is the width of rendered prose.
const ContainerProse = 680

// Tokens is the resolved palette of one appearance.
type Tokens struct {
	Dark bool

	Bed, BedHover, Paper, Surface, SurfaceHover, Code   ui.Color
	Ink, InkMuted, InkFaint, Line, LineSoft             ui.Color
	Accent, AccentHover, AccentSoft, AccentInk          ui.Color
	Selection, Danger, DangerSoft, Warning, WarningSoft ui.Color
	Success, SuccessSoft                                ui.Color
	SynKeyword, SynString, SynNumber, SynComment        ui.Color
	SynFunction, SynType, SynProperty                   ui.Color
	MarkInk, MarkPaper, MarkBlue                        ui.Color

	// Fonts the user picked, or the bundled defaults.
	UI, Prose, Mono string
}

// Shadow is one box shadow.
type Shadow struct {
	X, Y, Blur, Spread float32
	Color              ui.Color
}

var shadeColor = ui.RGB(16, 22, 22)

// Shadows of pills, menus, dialogs and toasts.
var (
	ShadowXS     = []Shadow{{0, 1, 2, 0, ui.RGB(0, 0, 0).Alpha(0.05)}}
	ShadowMenu   = []Shadow{{0, 12, 32, 0, shadeColor.Alpha(0.16)}, {0, 2, 6, 0, shadeColor.Alpha(0.08)}}
	ShadowDialog = []Shadow{{0, 24, 64, 0, shadeColor.Alpha(0.24)}, {0, 2, 8, 0, shadeColor.Alpha(0.08)}}
	ShadowToast  = []Shadow{{0, 8, 24, 0, shadeColor.Alpha(0.22)}}
)

// Sheet casts the shadow of a sheet of paper on the bed: a soft drop and
// a hairline of LineSoft.
func Sheet(e ui.Element) ui.Element {
	return e.Shadow(0, 1, 2, 0, shadeColor.Alpha(0.06)).Shadow(0, 0, 0, 1, T().LineSoft)
}

// Apply casts the shadows on e.
func Apply(e ui.Element, shadows []Shadow) ui.Element {
	for _, s := range shadows {
		e.Shadow(s.X, s.Y, s.Blur, s.Spread, s.Color)
	}
	return e
}

// Resolve returns the tokens of a palette in light or dark. An unknown
// palette resolves to paper.
func Resolve(palette string, dark bool) *Tokens {
	i := 0
	if dark {
		i = 1
	}
	c := base[i]
	if o, ok := overrides[palette]; ok {
		merge(&c, o[i])
	}
	h := ui.Hex
	return &Tokens{
		Dark: dark,
		Bed:  h(c.Bed), BedHover: h(c.BedHover), Paper: h(c.Paper), Surface: h(c.Surface),
		SurfaceHover: h(c.SurfaceHover), Code: h(c.Code),
		Ink: h(c.Ink), InkMuted: h(c.InkMuted), InkFaint: h(c.InkFaint), Line: h(c.Line), LineSoft: h(c.LineSoft),
		Accent: h(c.Accent), AccentHover: h(c.AccentHover), AccentSoft: h(c.AccentSoft), AccentInk: h(c.AccentInk),
		Selection: h(c.Selection), Danger: h(c.Danger), DangerSoft: h(c.DangerSoft),
		Warning: h(c.Warning), WarningSoft: h(c.WarningSoft), Success: h(c.Success), SuccessSoft: h(c.SuccessSoft),
		SynKeyword: h(c.SynKeyword), SynString: h(c.SynString), SynNumber: h(c.SynNumber),
		SynComment: h(c.SynComment), SynFunction: h(c.SynFunction), SynType: h(c.SynType), SynProperty: h(c.SynProperty),
		MarkInk: h("#171a1b"), MarkPaper: h("#fcfdfc"), MarkBlue: h("#3b7fea"),
		UI: FontUI, Prose: FontProse, Mono: FontMono,
	}
}

// merge copies the tokens o sets over c.
func merge(c *Colors, o Colors) {
	set := func(dst *string, v string) {
		if v != "" {
			*dst = v
		}
	}
	set(&c.Bed, o.Bed)
	set(&c.BedHover, o.BedHover)
	set(&c.Paper, o.Paper)
	set(&c.Surface, o.Surface)
	set(&c.SurfaceHover, o.SurfaceHover)
	set(&c.Code, o.Code)
	set(&c.Ink, o.Ink)
	set(&c.InkMuted, o.InkMuted)
	set(&c.InkFaint, o.InkFaint)
	set(&c.Line, o.Line)
	set(&c.LineSoft, o.LineSoft)
	set(&c.Accent, o.Accent)
	set(&c.AccentHover, o.AccentHover)
	set(&c.AccentSoft, o.AccentSoft)
	set(&c.AccentInk, o.AccentInk)
	set(&c.Selection, o.Selection)
	set(&c.Danger, o.Danger)
	set(&c.DangerSoft, o.DangerSoft)
	set(&c.Warning, o.Warning)
	set(&c.WarningSoft, o.WarningSoft)
	set(&c.Success, o.Success)
	set(&c.SuccessSoft, o.SuccessSoft)
	set(&c.SynKeyword, o.SynKeyword)
	set(&c.SynString, o.SynString)
	set(&c.SynNumber, o.SynNumber)
	set(&c.SynComment, o.SynComment)
	set(&c.SynFunction, o.SynFunction)
	set(&c.SynType, o.SynType)
	set(&c.SynProperty, o.SynProperty)
}

// Known reports whether id names a palette.
func Known(id string) bool { return slices.Contains(Palettes, id) }

// UITheme is the ui.Theme the widgets of a window take from the tokens.
func (t *Tokens) UITheme() *ui.Theme {
	base := ui.LightTheme()
	if t.Dark {
		base = ui.DarkTheme()
	}
	th := *base
	th.Dark = t.Dark
	th.Background = t.Bed
	th.Surface = t.Surface
	th.SurfaceHover = t.SurfaceHover
	th.SurfacePressed = t.SurfaceHover
	th.Border = t.Line
	th.Text = t.Ink
	th.TextMuted = t.InkMuted
	th.Accent = t.Accent
	th.AccentHover = t.AccentHover
	th.AccentPressed = t.AccentHover
	th.AccentText = t.AccentInk
	th.InactiveAccent = t.Accent
	th.Danger = t.Danger
	th.Warning = t.Warning
	th.Success = t.Success
	th.Selection = t.Selection
	th.Focus = t.Accent
	th.FocusRingWidth = 2
	th.FocusRingOffset = 1
	th.Inverse = t.Ink
	th.InverseText = t.Paper
	th.Radius = RadiusSM
	th.FontSize = TextSM
	th.Font = t.UI
	th.TooltipDelay = 550e6
	th.ScrollbarStyle = ui.ScrollbarStyle{
		TrackWidth: 12, ThumbWidth: 6,
		Thumb:  t.Ink.Alpha(0.22),
		Hover:  t.Ink.Alpha(0.34),
		Active: t.Ink.Alpha(0.34),
	}
	return &th
}

//go:embed fonts/*.ttf
var fontFiles embed.FS

var registerOnce sync.Once

// RegisterFonts adds the bundled fonts. Call it before the first window.
func RegisterFonts() {
	registerOnce.Do(func() {
		for _, f := range []struct{ file, family string }{
			{"Geist.ttf", FontUI},
			{"Geist-Italic.ttf", FontUI},
			{"GeistMono.ttf", FontMono},
			{"SourceSerif4.ttf", FontProse},
			{"SourceSerif4-Italic.ttf", FontProse},
		} {
			data, err := fontFiles.ReadFile("fonts/" + f.file)
			if err == nil {
				err = ui.RegisterFont(data, f.family)
			}
			if err != nil {
				log.Printf("platen: font %s: %v", f.file, err)
			}
		}
	})
}

// current holds the tokens of the window's appearance. Print jobs read it
// on goroutines of their own while the shell sets it on the main thread.
var current atomic.Pointer[Tokens]

func init() { current.Store(Resolve("paper", false)) }

// T returns the tokens of the window's appearance. Treat them as read-only.
func T() *Tokens { return current.Load() }

// Use sets the tokens T returns. The shell calls it as the appearance
// changes, with tokens that nothing changes afterwards.
func Use(t *Tokens) { current.Store(t) }
