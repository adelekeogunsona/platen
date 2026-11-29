package kit

import (
	"github.com/egoist/mygo/ui"

	"platen/internal/ui/theme"
)

// Option is one choice of a Select.
type Option struct {
	Value, Label string
	Disabled     bool
}

// OptionGroup is a labeled group of options.
type OptionGroup struct {
	Label   string
	Options []Option
}

var caret = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="10" height="6" viewBox="0 0 10 6"><path d="M0 0h10L5 6z" fill="currentColor"/></svg>`))

// field styles the box of a select or a text input.
func field(e ui.Element, focused bool) ui.Element {
	t := theme.T()
	e.Height(28).Radius(theme.RadiusSM).Border(1, pick(focused, t.Accent, t.Line)).Background(t.Surface).
		PaddingX(8).FontSize(theme.TextSM).TextColor(t.Ink).
		Transition(ui.ElementTransition{Duration: quick, Colors: true, Shadows: true})
	if focused {
		e.Shadow(0, 0, 0, 3, t.Selection)
	}
	return e
}

// Select chooses one value of groups of options from a drop-down list.
// It reports whether the user chose another value.
func Select(c *ui.Context, value *string, groups []OptionGroup) bool {
	t := theme.T()
	before := *value
	label := *value
	for _, g := range groups {
		for _, o := range g.Options {
			if o.Value == *value {
				label = o.Label
			}
		}
	}
	s := ui.SelectBase(c, value)
	field(s.Trigger.Row().AlignItems(ui.Center).Gap(8).Grow(1).MinWidth(0), s.Trigger.Focused()).Children(func() {
		ui.Text(c, label).SingleLine().Grow(1).MinWidth(0)
		ui.Icon(c, caret).Size(10, 6).TextColor(t.Ink)
	})
	s.Popup(func(panel ui.Element) {
		MenuPanel(panel).AttachTo(s.Trigger, ui.AnchorBottomLeft, ui.AnchorTopLeft).Margin(4, 0, 0, 0).MaxHeight(320)
		w := s.Trigger.Bounds().W
		panel.MinWidth(w)
		ui.Scroll(c).Shrink(1).Children(func() {
			for _, g := range groups {
				if g.Label != "" {
					ui.Text(c, g.Label).Padding(6, 8, 4, 8).FontSize(theme.TextXS).FontWeight(500).TextColor(t.InkMuted)
				}
				for _, o := range g.Options {
					item := s.Item(o.Value).Row().AlignItems(ui.Center).Height(28).PaddingX(8).Radius(theme.RadiusXS).
						FontSize(theme.TextSM).Disabled(o.Disabled)
					if item.Highlighted() {
						item.Background(t.SurfaceHover)
					}
					if o.Value == *value {
						item.TextColor(t.Accent)
					}
					item.Children(func() { ui.Text(c, o.Label).SingleLine() })
				}
			}
		})
	})
	return *value != before
}

// Input is a one-line text input in the look of the fields. Check its
// Submitted and FocusLeft to see an edit committed.
func Input(c *ui.Context, value *string, placeholder string) ui.Element {
	t := theme.T()
	in := ui.TextInputBase(c, value).Placeholder(placeholder).PlaceholderColor(t.InkFaint).Grow(1).MinWidth(0)
	return field(in, in.Focused())
}

// TextField is a one-line text input. It reports whether the user
// committed an edit, with Enter or as the field lost the focus.
func TextField(c *ui.Context, value *string, placeholder, font string, size float32) bool {
	in := Input(c, value, placeholder)
	if font != "" {
		in.Font(font)
	}
	if size > 0 {
		in.FontSize(size)
	}
	return in.Submitted() || in.FocusLeft()
}
