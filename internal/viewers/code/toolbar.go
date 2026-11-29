package code

import (
	"github.com/egoist/mygo/ui"

	"platen/internal/ui/icons"
	"platen/internal/ui/kit"
)

// ToolbarOptions describe the actions of a text document's toolbar.
type ToolbarOptions struct {
	ReadOnly bool
	Scale    float64
	Zoom     func(step int)
	// Wrap, Split and Minimap are toggled by their buttons; nil hides a
	// button. Split shows the rendered preview beside the source.
	Wrap, Split, Minimap *bool
	FindOpen             bool
	ToggleFind           func()
}

// Toolbar builds the read-only badge, the zoom, line wrap, minimap and
// find buttons. It reports whether Wrap or Minimap changed.
func Toolbar(c *ui.Context, o ToolbarOptions) bool {
	changed := false
	if o.ReadOnly {
		kit.ReadOnlyBadge(c)
	}
	if o.Zoom != nil {
		if step := kit.ZoomControl(c, kit.ZoomOptions{Scale: o.Scale, Shortcuts: true}); step != 2 {
			o.Zoom(step)
		}
	}
	toggle := func(on *bool, icon icons.Name, label, key string) {
		if on == nil {
			return
		}
		if kit.IconButton(c.Key(label), kit.IconButtonOptions{Icon: icon, Label: label, Shortcut: key, Active: *on}).Clicked() {
			*on = !*on
			changed = true
		}
	}
	toggle(o.Wrap, icons.TextWrap, "Wrap lines", "")
	toggle(o.Split, icons.Columns2, "Side preview", "")
	toggle(o.Minimap, icons.PanelRight, "Minimap", "")
	if o.ToggleFind != nil &&
		kit.IconButton(c.Key("find"), kit.IconButtonOptions{Icon: icons.Search, Label: "Find", Shortcut: "Ctrl+F", Active: o.FindOpen}).Clicked() {
		o.ToggleFind()
	}
	return changed
}
