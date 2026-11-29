// Package kit is Platen's design system: the buttons, menus, dialogs,
// banners and other parts every screen is built from, drawn from the
// tokens of package theme.
package kit

import (
	"fmt"
	"math"
	"time"

	"github.com/egoist/mygo/ui"

	"platen/internal/ui/icons"
	"platen/internal/ui/theme"
)

const quick = 120 * time.Millisecond

// fade animates the colors of an element as its state changes.
func fade(e ui.Element) ui.Element {
	return e.Transition(ui.ElementTransition{Duration: quick, Colors: true})
}

// press scales an element while the pointer holds it.
func press(e ui.Element, scale float32) {
	s := float32(1)
	if e.Pressed() {
		s = scale
	}
	s = e.AnimateWith("press", s, quick, ui.EaseOut)
	e.Scale(s, s)
}

// Tone is the look of a Button.
type Tone int

const (
	Secondary Tone = iota
	Primary
	Ghost
	Danger
)

// Size is the height of a Button.
type Size int

const (
	MD Size = iota
	SM
	LG
)

// ButtonOptions describe a Button.
type ButtonOptions struct {
	Label    string
	Tone     Tone
	Size     Size
	Icon     icons.Name
	IconSize float32
	// Spin turns the icon, as LoaderCircle while the button's work runs.
	Spin     bool
	Disabled bool
}

// Button is a push button with a label and an optional icon before it.
func Button(c *ui.Context, o ButtonOptions) ui.Element {
	t := theme.T()
	b := ui.ButtonBase(c).Row().AlignItems(ui.Center).Justify(ui.Center).Gap(6).
		Radius(theme.RadiusSM).Border(1, ui.Transparent).Shrink(0).Disabled(o.Disabled)
	fade(b)
	height, padding, size := float32(28), float32(12), float32(theme.TextSM)
	switch o.Size {
	case SM:
		height, padding, size = 24, 8, theme.TextXS
	case LG:
		height, padding = 32, 16
	}
	b.Height(height).PaddingX(padding).FontSize(size).FontWeight(500)
	hover := b.Hovered()
	switch o.Tone {
	case Primary:
		b.Background(pick(hover, t.AccentHover, t.Accent)).TextColor(t.AccentInk)
	case Secondary:
		b.BorderColor(t.Line).Background(pick(hover, t.SurfaceHover, t.Surface)).TextColor(t.Ink)
	case Ghost:
		b.Background(pick(hover, t.Ink.Alpha(0.07), ui.Transparent)).TextColor(pick(hover, t.Ink, t.InkMuted))
	case Danger:
		b.BorderColor(pick(hover, t.Danger, t.Line)).Background(pick(hover, t.DangerSoft, t.Surface)).TextColor(t.Danger)
	}
	press(b, 0.97)
	b.Children(func() {
		if o.Icon != "" {
			s := o.IconSize
			if s == 0 {
				s = 14
			}
			icon := icons.Icon(c, o.Icon, s)
			if o.Spin {
				icon.Rotate(float32(c.Now().UnixMilli()%1000) / 1000 * 360)
				c.After(time.Second / 30)
			}
		}
		ui.Text(c, o.Label).SingleLine()
	})
	return b
}

func pick[T any](on bool, yes, no T) T {
	if on {
		return yes
	}
	return no
}

// IconButtonOptions describe an IconButton.
type IconButtonOptions struct {
	Icon     icons.Name
	IconSize float32
	Stroke   float32
	// Label names the button and shows in its tooltip, with Shortcut.
	Label    string
	Shortcut string
	Small    bool
	Active   bool
	// Open keeps the hover look while the button's menu shows.
	Open     bool
	Disabled bool
}

// IconButton is a square button showing only an icon, whose label shows
// in a tooltip.
func IconButton(c *ui.Context, o IconButtonOptions) ui.Element {
	t := theme.T()
	size := float32(28)
	if o.Small {
		size = 24
	}
	b := ui.ButtonBase(c).Size(size, size).Center().Radius(theme.RadiusSM).Shrink(0).
		Label(o.Label).Disabled(o.Disabled)
	fade(b)
	hover := b.Hovered() || o.Open
	switch {
	case o.Active:
		b.Background(t.AccentSoft).TextColor(t.Accent)
	case hover:
		b.Background(t.Ink.Alpha(0.07)).TextColor(t.Ink)
	default:
		b.TextColor(t.InkMuted)
	}
	press(b, 0.95)
	iconSize := o.IconSize
	if iconSize == 0 {
		iconSize = 16
	}
	stroke := o.Stroke
	if stroke == 0 {
		stroke = 1.75
	}
	b.Children(func() { icons.IconStroke(c, o.Icon, iconSize, stroke) })
	if !o.Open {
		Tooltip(c, b, o.Label, o.Shortcut)
	}
	return b
}

// Tooltip shows label and its shortcut below an element as the pointer
// rests on it, or above it where the window has no room below.
func Tooltip(c *ui.Context, anchor ui.Element, label, shortcut string) {
	if label == "" {
		return
	}
	t := theme.T()
	ui.TooltipBase(c, anchor, func(tip ui.Element) {
		tip.AttachTo(anchor, ui.AnchorBottom, ui.AnchorTop).Margin(6, 0, 0, 0).AttachEdgeMargin(6).
			Row().AlignItems(ui.Center).Gap(12).Height(24).PaddingX(8).Radius(theme.RadiusSM).
			Background(t.Ink).TextColor(t.Paper).FontSize(theme.TextXS).FontWeight(500).
			Transition(ui.ElementTransition{Duration: quick, Enter: &ui.Motion{Opacity: 0}})
		tip.Children(func() {
			ui.Text(c, label).SingleLine()
			if shortcut != "" {
				ui.Text(c, shortcut).FontWeight(400).Opacity(0.6).SingleLine()
			}
		})
	})
}

// Kbd shows a key, as Ctrl+O.
func Kbd(c *ui.Context, keys string) ui.Element {
	t := theme.T()
	return ui.Box(c).Radius(theme.RadiusXS).BorderWidth(1, 1, 2, 1).BorderColor(t.Line).Background(t.Surface).
		Padding(2, 6).Children(func() {
		ui.Text(c, keys).FontSize(theme.Text2XS).FontWeight(500).TextColor(t.InkMuted).LineHeight(1.2).SingleLine()
	})
}

// BadgeTone colors a Badge.
type BadgeTone int

const (
	BadgeNeutral BadgeTone = iota
	BadgeAccent
	BadgeSuccess
	BadgeWarning
	BadgeDanger
)

// Badge is a short label in a pill.
func Badge(c *ui.Context, label string, tone BadgeTone, icon icons.Name) ui.Element {
	t := theme.T()
	bg, fg := t.Bed, t.InkMuted
	switch tone {
	case BadgeAccent:
		bg, fg = t.AccentSoft, t.Accent
	case BadgeSuccess:
		bg, fg = t.SuccessSoft, t.Success
	case BadgeWarning:
		bg, fg = t.WarningSoft, t.Warning
	case BadgeDanger:
		bg, fg = t.DangerSoft, t.Danger
	}
	return ui.Row(c).AlignItems(ui.Center).Gap(4).Height(20).PaddingX(8).Radius(theme.RadiusXS).
		Background(bg).TextColor(fg).FontSize(theme.Text2XS).FontWeight(500).Shrink(0).Children(func() {
		if icon != "" {
			icons.Icon(c, icon, 12)
		}
		ui.Text(c, label).SingleLine()
	})
}

// ReadOnlyBadge marks a document that cannot be edited.
func ReadOnlyBadge(c *ui.Context) ui.Element {
	return Badge(c, "Read-only", BadgeNeutral, icons.Lock)
}

// BannerTone colors a Banner.
type BannerTone int

const (
	BannerWarning BannerTone = iota
	BannerDanger
	BannerInfo
)

// Banner is a bar across the top of a document: its title says what
// happened, its detail what is safe to do.
func Banner(c *ui.Context, tone BannerTone, title, detail string, actions func()) ui.Element {
	t := theme.T()
	bg, color, icon := t.WarningSoft, t.Warning, icons.TriangleAlert
	switch tone {
	case BannerDanger:
		bg, color, icon = t.DangerSoft, t.Danger, icons.CircleAlert
	case BannerInfo:
		bg, color, icon = t.AccentSoft, t.Accent, icons.Info
	}
	return ui.Row(c).AlignItems(ui.Center).Gap(12).MinHeight(44).Padding(8, 16).Shrink(0).
		Background(bg).InsetShadow(0, -1, 0, 0, color.Alpha(0.28)).FontSize(theme.TextSM).TextColor(t.Ink).
		Transition(ui.ElementTransition{Duration: quick, Enter: &ui.Motion{Opacity: 0}}).
		Children(func() {
			icons.Icon(c, icon, 16).TextColor(color)
			ui.RichText(c, ui.Span{Text: title, Weight: 500}, ui.Span{Text: " " + detail, Color: t.InkMuted}).Grow(1).MinWidth(0)
			if actions != nil {
				ui.Row(c).Gap(8).Shrink(0).Children(actions)
			}
		})
}

// Segment is one choice of a Segmented control.
type Segment struct {
	Label    string
	Icon     icons.Name
	Shortcut string
}

// Segmented chooses one of a few views, as Live, Source and Preview.
func Segmented(c *ui.Context, selected *int, segments []Segment) ui.Element {
	t := theme.T()
	s := ui.SegmentedBase(c, selected, len(segments))
	s.Track.Row().Gap(2).Padding(2).Radius(theme.RadiusSM).Background(t.Bed).Shrink(0).Children(func() {
		for i, seg := range segments {
			el := s.Segment(i).Row().AlignItems(ui.Center).Justify(ui.Center).Gap(6).Height(24).PaddingX(10).
				Radius(theme.RadiusXS).FontSize(theme.TextXS).FontWeight(500)
			fade(el)
			switch {
			case i == *selected:
				el.Background(t.Surface).TextColor(t.Ink).Shadow(0, 0, 0, 1, t.Line)
			case el.Hovered():
				el.TextColor(t.Ink)
			default:
				el.TextColor(t.InkMuted)
			}
			el.Children(func() {
				if seg.Icon != "" {
					icons.Icon(c, seg.Icon, 14)
				}
				ui.Text(c, seg.Label).SingleLine()
			})
			if seg.Shortcut != "" {
				Tooltip(c, el, seg.Label, seg.Shortcut)
			}
		}
	})
	return s.Track
}

// Zoom steps of documents, of text, and of the interface.
var (
	ZoomSteps          = []float64{0.1, 0.25, 0.33, 0.5, 0.67, 0.75, 0.9, 1, 1.25, 1.5, 2, 3, 4, 6, 8}
	TextZoomSteps      = []float64{0.5, 0.67, 0.75, 0.85, 0.9, 1, 1.1, 1.25, 1.5, 1.75, 2, 2.5, 3}
	InterfaceZoomSteps = []float64{0.75, 0.8, 0.9, 1, 1.1, 1.25, 1.5, 1.75, 2}
)

// StepZoom returns the step above (step 1) or below (step -1) scale.
func StepZoom(scale float64, step int, steps []float64) float64 {
	if step > 0 {
		for _, s := range steps {
			if s > scale+0.001 {
				return s
			}
		}
		return steps[len(steps)-1]
	}
	for i := len(steps) - 1; i >= 0; i-- {
		if steps[i] < scale-0.001 {
			return steps[i]
		}
	}
	return steps[0]
}

// ZoomOptions describe a ZoomControl.
type ZoomOptions struct {
	Scale float64
	// Fit adds a Fit to window button, which the percentage also does.
	Fit bool
	// Shortcuts names the document zoom keys in the tooltips.
	Shortcuts bool
}

// ZoomControl zooms out, shows the zoom, which resets it when clicked,
// and zooms in. It returns 1, -1 or 0 for the step chosen, else 2.
func ZoomControl(c *ui.Context, o ZoomOptions) int {
	t := theme.T()
	step := 2
	key := func(k string) string {
		if o.Shortcuts {
			return k
		}
		return ""
	}
	reset := "Reset zoom"
	if o.Fit {
		reset = "Fit to window"
	}
	ui.Row(c).AlignItems(ui.Center).Gap(2).Shrink(0).Children(func() {
		if IconButton(c, IconButtonOptions{Icon: icons.ZoomOut, IconSize: 14, Small: true, Label: "Zoom out", Shortcut: key("Ctrl+-")}).Clicked() {
			step = -1
		}
		b := ui.ButtonBase(c).Height(24).MinWidth(44).PaddingX(4).Center().Radius(theme.RadiusSM).Label(reset)
		fade(b)
		if b.Hovered() {
			b.Background(t.Ink.Alpha(0.07))
		}
		b.Children(func() {
			ui.Text(c, fmt.Sprintf("%d%%", int(math.Round(o.Scale*100)))).FontSize(theme.TextXS).FontWeight(500).
				TextColor(t.Ink).FontFeatures("tnum").SingleLine()
		})
		Tooltip(c, b, reset, key("Ctrl+0"))
		if b.Clicked() {
			step = 0
		}
		if IconButton(c, IconButtonOptions{Icon: icons.ZoomIn, IconSize: 14, Small: true, Label: "Zoom in", Shortcut: key("Ctrl++")}).Clicked() {
			step = 1
		}
		if o.Fit && IconButton(c, IconButtonOptions{Icon: icons.Scan, IconSize: 14, Small: true, Label: "Fit to window", Shortcut: "Ctrl+0"}).Clicked() {
			step = 0
		}
	})
	return step
}

// Switch is the switch of a ToggleRow.
func Switch(c *ui.Context, on bool) {
	t := theme.T()
	track := ui.Box(c).Size(36, 20).Radius(999).Background(pick(on, t.Accent, t.Line)).Shrink(0)
	fade(track)
	x := track.AnimateWith("knob", pick[float32](on, 18, 3), 150*time.Millisecond, ui.EaseOut)
	track.Children(func() {
		ui.Box(c).Size(14, 14).Radius(999).Background(t.Surface).Absolute().Top(3).Left(x)
	})
}

// ToggleRow is a label with a switch that turns a setting on and off.
func ToggleRow(c *ui.Context, on *bool, label string) bool {
	t := theme.T()
	row := ui.SwitchBase(c, on).Row().AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(16).Height(32).
		PaddingX(4).Radius(theme.RadiusSM).FontSize(theme.TextSM).TextColor(t.Ink)
	fade(row)
	if row.Hovered() {
		row.Background(t.SurfaceHover)
	}
	row.Children(func() {
		ui.Text(c, label)
		Switch(c, *on)
	})
	return row.Changed()
}
