package code

import (
	"fmt"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"platen/internal/ui/icons"
	"platen/internal/ui/kit"
	"platen/internal/ui/theme"
)

// MatchCount is the find bar's count: "2 of 4", "No results", or "" with
// no query.
func MatchCount(query string, count, current int) string {
	switch {
	case query == "":
		return ""
	case count == 0:
		return "No results"
	}
	return fmt.Sprintf("%d of %d", max(current, 0)+1, count)
}

// FindBar is the floating find panel at the top right of a document: the
// query with its match count, previous, next and close.
func FindBar(c *ui.Context, bar ui.Element, query *string, count string, input func(ui.Element) ui.Element, prev, next, close func()) {
	t := theme.T()
	bar.Top(12).Right(20).Margin(0).Row().AlignItems(ui.Center).Gap(4).Padding(6).Radius(theme.RadiusMD).
		Border(1, t.Line).Background(t.Surface).
		Transition(ui.ElementTransition{Duration: 150e6, Enter: &ui.Motion{Opacity: 0, Scale: 0.98}})
	theme.Apply(bar, theme.ShadowMenu)
	bar.Children(func() {
		field := ui.Row(c).AlignItems(ui.Center).Gap(8).Width(240).Height(28).PaddingX(8).Radius(theme.RadiusSM).
			Background(t.Surface).TextColor(t.InkMuted).FontSize(theme.TextSM).
			Transition(ui.ElementTransition{Duration: 120e6, Colors: true, Shadows: true})
		var in ui.Element
		field.Children(func() {
			icons.Icon(c, icons.Search, 14).Shrink(0)
			in = ui.TextInputBase(c, query).Grow(1).MinWidth(0).Placeholder("Find in file").PlaceholderColor(t.InkFaint).
				TextColor(t.Ink).FocusRing(false).Label("Find in file")
			if input != nil {
				in = input(in)
			}
			if count != "" {
				ui.Text(c, count).FontSize(theme.TextXS).FontFeatures("tnum").SingleLine().Shrink(0)
			}
		})
		if in.Focused() {
			field.Border(1, t.Accent).Shadow(0, 0, 0, 3, t.Selection)
		} else {
			field.Border(1, t.Line)
		}
		button := func(icon icons.Name, label, key string, fn func()) {
			if kit.IconButton(c.Key(label), kit.IconButtonOptions{Icon: icon, IconSize: 14, Small: true, Label: label, Shortcut: key}).KeepFocus().Clicked() {
				fn()
			}
		}
		button(icons.ChevronUp, "Previous match", "Shift+Enter", prev)
		button(icons.ChevronDown, "Next match", "Enter", next)
		button(icons.X, "Close", "Esc", close)
	})
}

// renderFind draws the editor's find bar in the design's look.
func (e *Editor) renderFind(c *ui.Context, bar ui.Element, f *editor.FindBar) {
	if e.closeFind {
		e.closeFind, e.focusText = false, true
		f.Close()
		return
	}
	e.findOpen, e.query = true, *f.Query()
	count, current := f.Matches()
	FindBar(c, bar, f.Query(), MatchCount(*f.Query(), count, current), f.QueryInput, f.Previous, f.Next, f.Close)
}
