package kit

import (
	"time"

	"github.com/egoist/mygo/ui"

	"platen/internal/ui/icons"
	"platen/internal/ui/theme"
)

// pop is how menus and panels come in.
var pop = ui.ElementTransition{
	Duration:     140 * time.Millisecond,
	ExitDuration: 80 * time.Millisecond,
	Enter:        &ui.Motion{Opacity: 0, Y: -4, Scale: 0.98, Flip: true},
	Exit:         &ui.Motion{Opacity: 0},
}

// MenuPanel styles the panel of a menu.
func MenuPanel(panel ui.Element) ui.Element {
	t := theme.T()
	panel.MinWidth(220).Radius(theme.RadiusMD).Border(1, t.Line).Background(t.Surface).Padding(4).Gap(1).
		AttachedOrigin().Transition(pop)
	return theme.Apply(panel, theme.ShadowMenu)
}

// Item is one row of a menu.
type Item struct {
	Icon     icons.Name
	Label    string
	Shortcut string
	Checked  bool
	Disabled bool
	Danger   bool
}

// MenuItem builds an item of the menu m and reports whether it was chosen.
func MenuItem(c *ui.Context, m ui.MenuParts, it Item) bool {
	t := theme.T()
	row := m.Item().Row().AlignItems(ui.Center).Gap(8).Height(28).PaddingX(8).Radius(theme.RadiusXS).
		FontSize(theme.TextSM).Disabled(it.Disabled).Label(it.Label)
	on := row.Highlighted()
	switch {
	case it.Danger:
		row.TextColor(t.Danger).Background(pick(on, t.DangerSoft, ui.Transparent))
	default:
		row.TextColor(t.Ink).Background(pick(on, t.SurfaceHover, ui.Transparent))
	}
	row.Children(func() {
		if it.Icon != "" {
			ic := icons.Icon(c, it.Icon, 14)
			if !it.Danger {
				ic.TextColor(t.InkMuted)
			}
		}
		ui.Text(c, it.Label).Grow(1).NoWrap()
		if it.Shortcut != "" {
			ui.Text(c, it.Shortcut).Margin(0, 0, 0, 24).FontSize(theme.TextXS).TextColor(t.InkMuted).NoWrap()
		}
		if it.Checked {
			icons.IconStroke(c, icons.Check, 14, 2).TextColor(t.Accent)
		}
	})
	return row.Clicked()
}

// MenuSeparator is a line between groups of items.
func MenuSeparator(c *ui.Context) {
	ui.Box(c).Height(1).Margin(4, 8).Background(theme.T().LineSoft).Shrink(0)
}

// Action is a button of a Dialog.
type Action struct {
	Label string
	Tone  Tone
}

// Dialog asks a question over the dimmed window. It returns the index of
// the action chosen, or -1 while it waits and when Escape or a press
// outside cancels it, which sets open to false. Enter takes the last action.
func Dialog(c *ui.Context, open *bool, title, text string, actions []Action) int {
	t := theme.T()
	chosen := -1
	ui.DialogBase(c, open, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGB(16, 22, 22).Alpha(0.32)).Padding(24).
			Transition(ui.ElementTransition{Duration: quick, Enter: &ui.Motion{Opacity: 0}, Exit: &ui.Motion{Opacity: 0}})
		panel.Width(400).MaxWidthPercent(100).Radius(theme.RadiusLG).Border(1, t.Line).Background(t.Surface).
			Padding(24).TextColor(t.Ink).Role(ui.RoleAlertDialog).Label(title).Transition(pop)
		theme.Apply(panel, theme.ShadowDialog)
		ui.Text(c, title).FontSize(theme.TextMD).FontWeight(600).LineHeight(theme.LeadingSnug)
		ui.Text(c, text).Margin(8, 0, 0, 0).FontSize(theme.TextBase).LineHeight(theme.LeadingNormal).TextColor(t.InkMuted)
		ui.Row(c).Margin(24, 0, 0, 0).Justify(ui.End).Gap(8).Children(func() {
			for i, a := range actions {
				b := Button(c.Key(a.Label), ButtonOptions{Label: a.Label, Tone: a.Tone})
				if i == len(actions)-1 {
					b.AutoFocus()
				}
				if b.Clicked() {
					chosen = i
				}
			}
		})
		if c.Shortcut(0, ui.KeyEnter) && len(actions) > 0 {
			chosen = len(actions) - 1
		}
	})
	if chosen >= 0 {
		*open = false
	}
	return chosen
}

// Toast shows a short confirmation at the bottom center of the window.
func Toast(c *ui.Context, key any, text string) {
	t := theme.T()
	ui.Overlay(c, func() {
		ui.Row(c).Absolute().Left(0).Right(0).Bottom(40).Justify(ui.Center).PassThrough().Children(func() {
			toast := ui.Row(c.Key(key)).AlignItems(ui.Center).Gap(8).Height(36).PaddingX(12).Radius(theme.RadiusMD).
				Background(t.Ink).TextColor(t.Paper).FontSize(theme.TextSM).FontWeight(500).Role(ui.RoleStatus).
				Transition(ui.ElementTransition{
					Duration: 180 * time.Millisecond, ExitDuration: quick,
					Enter: &ui.Motion{Opacity: 0, Y: 8}, Exit: &ui.Motion{Opacity: 0},
				})
			theme.Apply(toast, theme.ShadowToast)
			toast.Children(func() {
				icons.IconStroke(c, icons.Check, 14, 2)
				ui.Text(c, text).NoWrap()
			})
		})
	})
}
