package shell

import (
	"github.com/egoist/mygo/ui"

	"platen/internal/viewers/view"
)

// shortcuts runs the window's keyboard shortcuts. Dialogs, Preferences and
// the print dialog take the keys while they show.
func (a *App) shortcuts(c *ui.Context) {
	if a.question != nil || a.prefsOpen || a.printing != nil {
		return
	}
	tab := a.active
	cmd, shift := ui.Cmd, ui.Shift
	zoom := func(step int) {
		if tab != nil {
			if z, ok := tab.viewer.(view.Zoomer); ok {
				z.Zoom(step)
			}
		}
	}
	switch {
	case c.Shortcut(0, ui.KeyF5) && tab != nil:
		a.confirmReload(tab)
	case c.Shortcut(cmd, ui.KeyTab), c.Shortcut(cmd, ui.KeyPageDown):
		a.cycleTab(1)
	case c.Shortcut(cmd|shift, ui.KeyTab), c.Shortcut(cmd, ui.KeyPageUp):
		a.cycleTab(-1)
	case c.Shortcut(cmd, ui.KeyEqual), c.Shortcut(cmd|shift, ui.KeyEqual):
		zoom(1)
	case c.Shortcut(cmd, ui.KeyMinus), c.Shortcut(cmd|shift, ui.KeyMinus):
		zoom(-1)
	case c.Shortcut(cmd, ui.Key0):
		zoom(0)
	case c.Shortcut(cmd|shift, ui.KeyS) && tab != nil && tab.editor() != nil:
		a.saveAs(tab, nil)
	case c.Shortcut(cmd|shift, ui.KeyR) && tab != nil:
		a.confirmReload(tab)
	case c.Shortcut(cmd, ui.KeyN):
		a.createUntitled("", "")
	case c.Shortcut(cmd, ui.KeyO):
		a.pickFiles()
	case c.Shortcut(cmd, ui.KeyComma):
		a.openPreferences()
	case c.Shortcut(cmd, ui.KeyQ):
		a.win.Close()
	case tab == nil:
	case c.Shortcut(cmd, ui.KeyS):
		if tab.editor() != nil {
			a.save(tab, nil)
		}
	case c.Shortcut(cmd, ui.KeyW):
		a.closeTab(tab, nil)
	case c.Shortcut(cmd, ui.KeyR):
		a.confirmReload(tab)
	case c.Shortcut(cmd, ui.KeyF):
		if f, ok := tab.viewer.(view.Finder); ok {
			f.Find()
		}
	case c.Shortcut(cmd, ui.KeyP):
		if a.canPrint(tab) {
			a.print(tab)
		}
	}
	for i, k := range []ui.Key{ui.Key1, ui.Key2, ui.Key3, ui.Key4, ui.Key5, ui.Key6, ui.Key7, ui.Key8, ui.Key9} {
		if !c.Shortcut(cmd, k) || len(a.tabs) == 0 {
			continue
		}
		switch {
		case i == 8:
			a.activate(a.tabs[len(a.tabs)-1])
		case i < len(a.tabs):
			a.activate(a.tabs[i])
		}
	}
}
