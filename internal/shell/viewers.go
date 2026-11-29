package shell

import (
	"github.com/egoist/mygo/ui"

	"platen/internal/files"
	"platen/internal/viewers/view"
)

// Opener makes the viewer of a file kind.
type Opener func(doc view.Doc) (view.Viewer, error)

var openers = map[files.Kind]Opener{}

// Register makes open show the files of kind.
func Register(kind files.Kind, open Opener) { openers[kind] = open }

// tabView shows the active tab: its viewer, or why it shows none.
func (a *App) tabView(c *ui.Context, tab *Tab) {
	if tab.err != "" {
		a.Ready()
		a.unreadable(c, tab)
		return
	}
	if tab.viewer == nil {
		open, ok := openers[tab.info.Kind]
		if !ok {
			a.Ready()
			a.unsupported(c, tab)
			return
		}
		v, err := open(view.Doc{Host: a, Info: tab.info, Untitled: tab.untitled, InitialText: tab.initialText,
			Fail: func(err error) { a.failTab(tab, err) }})
		if err != nil {
			tab.err = err.Error()
			a.Ready()
			a.unreadable(c, tab)
			return
		}
		tab.viewer = v
	}
	v := tab.viewer
	a.frame(c, tab, func() { v.Toolbar(c) }, func() { v.Content(c) }, v.Status())
}

// failTab shows why a tab's viewer cannot show its file.
func (a *App) failTab(tab *Tab, err error) {
	tab.err = err.Error()
	a.dropViewer(tab)
	a.win.Invalidate()
}
