// Package shell is Platen's window: the tab strip, the document frame,
// menus, dialogs, preferences, and the keyboard shortcuts around the
// viewers.
package shell

import (
	"fmt"
	"log"
	"path/filepath"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"platen/internal/desktop"
	"platen/internal/files"
	"platen/internal/prefs"
	"platen/internal/tex"
	"platen/internal/ui/kit"
	"platen/internal/ui/theme"
)

// App is the state of Platen's window.
type App struct {
	win   *mygo.Window
	files *files.Files
	prefs *prefs.Prefs
	desk  *desktop.Desktop
	state prefs.State

	tabs   []*Tab
	active *Tab
	nextID int

	dark   bool
	tokens *theme.Tokens
	key    string // palette and appearance of tokens

	question  *question
	asking    bool
	toast     string
	toastID   int
	prefsOpen bool
	prefsData prefsData
	dropping  bool

	recentOpen, appMenuOpen, themeOpen, barMenuOpen bool
	printing                                        *printState
	tex                                             *tex.Tex

	ready   bool
	closing bool
	// recentRun counts the checks of the recent files, so an older check
	// never replaces a later list.
	recentRun int
}

// New returns the app for the files Platen was started with.
func New(desk *desktop.Desktop, settings *prefs.Prefs) *App {
	a := &App{desk: desk, prefs: settings, state: settings.Get(), tex: tex.New()}
	a.files = files.New(func(change files.FileChange) {
		if a.win != nil {
			a.win.Update(func() { a.fileChanged(change) })
		}
	})
	return a
}

// Start opens the window. Call it once the app is ready.
func (a *App) Start() {
	theme.RegisterFonts()
	a.dark = mygo.Theme.IsDark()
	mygo.Theme.OnUpdated(func() {
		mygo.RunOnMain(func() {
			if d := mygo.Theme.IsDark(); d != a.dark {
				a.dark = d
				a.win.Invalidate()
			}
		})
	})
	a.applyTokens()
	a.win = mygo.NewWindow(mygo.WindowOptions{
		Title:           "Platen",
		Width:           1280,
		Height:          800,
		MinWidth:        560,
		MinHeight:       400,
		Frameless:       true,
		BackgroundColor: "light-dark(#E8EBE9, #0F1212)",
		StateKey:        "main",
		Content:         ui.View(a.view),
	})
	a.win.OnShow(func() { desktop.WatchWindowMenu(a.win) })
	a.win.OnClose(func(e *mygo.CloseEvent) {
		if !a.closing && a.anyDirty() {
			e.PreventDefault()
			a.closeWindow()
			return
		}
		a.endPrint()
	})
	mygo.App.OnSecondInstance(func(args []string, wd string) {
		if a.win.IsMinimized() {
			a.win.Restore()
		}
		a.win.Focus()
		if paths := desktop.PathArgs(args, wd); len(paths) > 0 {
			a.OpenPaths(paths)
		}
	})
	a.refreshRecent()
	a.OpenPaths(a.desk.LaunchPaths())
}

func (a *App) applyTokens() {
	key := fmt.Sprint(a.state.View.Palette, a.dark, a.state.View.FontUI, a.state.View.FontProse, a.state.View.FontMono)
	if key == a.key {
		return
	}
	a.key = key
	t := theme.Resolve(a.state.View.Palette, a.dark)
	if f := a.state.View.FontUI; f != "" {
		t.UI = f
	}
	if f := a.state.View.FontProse; f != "" {
		t.Prose = f
	}
	if f := a.state.View.FontMono; f != "" {
		t.Mono = f
	}
	t.UI, t.Prose, t.Mono = theme.WithEmoji(t.UI), theme.WithEmoji(t.Prose), theme.WithEmoji(t.Mono)
	a.tokens = t
	theme.Use(t)
}

// Window returns the window.
func (a *App) Window() *mygo.Window { return a.win }

// Files returns the file service.
func (a *App) Files() *files.Files { return a.files }

// TeX compiles TeX documents.
func (a *App) TeX() *tex.Tex { return a.tex }

// OpenPreferences shows the preferences dialog.
func (a *App) OpenPreferences() { a.openPreferences() }

// View returns the view preferences.
func (a *App) View() prefs.ViewPrefs { return a.state.View }

// SetView changes and stores the view preferences.
func (a *App) SetView(change func(v *prefs.ViewPrefs)) {
	v := a.state.View
	change(&v)
	if err := a.prefs.SetView(v); err != nil {
		log.Printf("platen: store preferences: %v", err)
	}
	a.state.View = a.prefs.Get().View
	if a.win != nil {
		a.win.Invalidate()
	}
}

func (a *App) setTheme(th prefs.Theme) {
	if err := a.prefs.SetTheme(th); err != nil {
		log.Printf("platen: store theme: %v", err)
	}
	a.state.Theme = th
	a.dark = mygo.Theme.IsDark()
}

// Toast shows a short confirmation.
func (a *App) Toast(text string) {
	a.toast = text
	a.toastID++
	id := a.toastID
	time.AfterFunc(2400*time.Millisecond, func() {
		a.win.Update(func() {
			if a.toastID == id {
				a.toast = ""
			}
		})
	})
	a.win.Invalidate()
}

// OpenExternal opens a web link in the browser.
func (a *App) OpenExternal(url string) {
	go func() {
		if err := a.desk.OpenExternal(url); err != nil {
			log.Printf("platen: open %s: %v", url, err)
		}
	}()
}

// Ready prints the line the benchmarks wait for, once the first content
// shows.
func (a *App) Ready() {
	if a.ready {
		return
	}
	a.ready = true
	a.desk.Ready()
}

// pickFiles asks for files to open, in the folder of the files picked
// last.
func (a *App) pickFiles() {
	folder := a.state.OpenFolder
	go func() {
		paths, err := a.files.Pick(a.win, folder)
		if err != nil {
			log.Printf("platen: open dialog: %v", err)
			return
		}
		if len(paths) == 0 {
			return
		}
		dir := filepath.Dir(paths[0])
		if err := a.prefs.SetOpenFolder(dir); err != nil {
			log.Printf("platen: store open folder: %v", err)
		}
		a.win.Update(func() {
			a.state.OpenFolder = dir
			a.OpenPaths(paths)
		})
	}()
}

func (a *App) title() string {
	if a.active == nil {
		return "Platen"
	}
	dot := ""
	if a.active.dirty() {
		dot = "• "
	}
	return dot + a.active.name + " - Platen"
}

func (a *App) view(c *ui.Context) {
	a.applyTokens()
	t := a.tokens
	c.SetTheme(t.UITheme())
	c.SetZoom(float32(a.state.View.InterfaceZoom))
	c.SetMenuPresentation(ui.PopoverMenus)
	if title := a.title(); a.win.Title() != title {
		a.win.SetTitle(title)
	}
	a.shortcuts(c)

	root := ui.Column(c).Fill().AlignItems(ui.Stretch).Background(t.Bed).Font(t.UI).FontSize(theme.TextSM).
		LineHeight(theme.LeadingSnug).TextColor(t.Ink)
	if files := root.DroppedFiles(); files != nil {
		a.dropping = false
		a.OpenPaths(files)
	}
	a.dropping = root.FileDragOver()
	root.Children(func() {
		a.tabStrip(c)
		ui.Column(c).Grow(1).MinHeight(0).AlignItems(ui.Stretch).Background(t.Paper).Children(func() {
			if a.active == nil {
				a.emptyState(c)
				a.Ready()
				return
			}
			a.tabView(c, a.active)
		})
	})
	if a.dropping {
		a.dropOverlay(c)
	}
	a.overlays(c)
}

func (a *App) overlays(c *ui.Context) {
	if a.question != nil {
		q := a.question
		if choice := kit.Dialog(c, &a.asking, q.title, q.text, q.actions); choice >= 0 || !a.asking {
			a.question = nil
			if !a.asking && choice < 0 {
				choice = q.cancel
			}
			q.done(choice)
		}
	}
	if a.prefsOpen {
		a.preferences(c)
	}
	if a.printing != nil {
		a.printDialog(c)
	}
	if a.toast != "" {
		kit.Toast(c, a.toastID, a.toast)
	}
}

func (a *App) dropOverlay(c *ui.Context) {
	t := a.tokens
	ui.Overlay(c, func() {
		ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Center().Background(t.AccentSoft.Alpha(0.75)).PassThrough().
			Children(func() {
				box := ui.Box(c).Radius(theme.RadiusLG).Border(2, t.Accent).BorderStyle(ui.BorderDashed).Background(t.Surface).
					Padding(20, 32)
				theme.Apply(box, theme.ShadowDialog)
				box.Children(func() {
					ui.Text(c, "Drop files to open").FontSize(theme.TextBase).FontWeight(500)
				})
			})
	})
}

// question is a decision the shell asks in a dialog.
type question struct {
	title, text string
	actions     []kit.Action
	cancel      int
	done        func(choice int)
}

func (a *App) ask(q *question) {
	a.question = q
	a.asking = true
	a.win.Invalidate()
}

func (a *App) anyDirty() bool {
	for _, t := range a.tabs {
		if t.dirty() {
			return true
		}
	}
	return false
}

// closeWindow asks about each tab with unsaved edits, then closes.
func (a *App) closeWindow() {
	var dirty []*Tab
	for _, t := range a.tabs {
		if t.dirty() {
			dirty = append(dirty, t)
		}
	}
	a.closeTabs(dirty, func(ok bool) {
		if ok {
			a.closing = true
			a.win.Close()
		}
	})
}
