package shell

import (
	"slices"

	"github.com/egoist/mygo/ui"

	"platen/internal/desktop"
	"platen/internal/files"
	"platen/internal/ui/icons"
	"platen/internal/ui/kit"
	"platen/internal/ui/theme"
	"platen/internal/viewers/view"
)

var (
	proseExt = []string{"md", "markdown", "mdown", "mkd", "txt", "text", "rst", "adoc", "org", "log", "docx", "tex", "ltx", "latex"}
	imageExt = []string{"png", "jpg", "jpeg", "webp", "gif", "avif", "bmp", "ico", "svg"}
)

// fileIcon is the glyph of a file's kind: text, code, image, slides or a
// plain file.
func fileIcon(name string, kind files.Kind) icons.Name {
	ext := view.Extension(name)
	switch {
	case kind == files.KindImage || kind == files.KindSVG || slices.Contains(imageExt, ext):
		return icons.Image
	case kind == files.KindPPTX || ext == "pptx":
		return icons.Presentation
	case kind == files.KindPDF || ext == "pdf" || kind == files.KindBinary:
		return icons.File
	case slices.Contains(proseExt, ext) || kind == files.KindMarkdown || kind == files.KindTeX || kind == files.KindDOCX:
		return icons.FileText
	}
	return icons.FileCode
}

// tabStrip is the title bar, which holds the tabs. Its empty part drags the
// window, and a right click on it opens the window's menu.
func (a *App) tabStrip(c *ui.Context) {
	t := a.tokens
	bar := ui.Row(c.Key("titlebar")).Height(40).Shrink(0).AlignItems(ui.End).Background(t.Bed).PaddingStart(8)
	m := ui.ContextMenuBase(c, bar, &a.barMenuOpen)
	// On Wayland the window manager keeps a window above others only from
	// its own menu, which a right click opens in place of Platen's.
	if a.barMenuOpen && desktop.ShowWindowMenu() {
		a.barMenuOpen = false
	}
	m.Popup(func(panel ui.Element) {
		kit.MenuPanel(panel)
		a.windowMenu(c, m)
	})
	bar.Children(func() {
		strip := ui.Scroll(c.Key("tabs")).Row().AlignItems(ui.End).Gap(2).MinWidth(0).Shrink(1).
			ScrollbarAxes(true, false).Scrollbars(false)
		strip.Children(func() {
			// A tab closes or moves while the strip draws: range over a copy.
			for _, tab := range slices.Clone(a.tabs) {
				a.tabItem(c, tab)
			}
		})
		ui.Row(c).Height(34).Shrink(0).AlignItems(ui.Center).Gap(2).PaddingX(4).Children(func() {
			if kit.IconButton(c, kit.IconButtonOptions{Icon: icons.Plus, Label: "New file", Shortcut: "Ctrl+N"}).Clicked() {
				a.createUntitled("", "")
			}
			a.recentMenu(c)
			if kit.IconButton(c, kit.IconButtonOptions{Icon: icons.FolderOpen, IconSize: 15, Label: "Open file", Shortcut: "Ctrl+O"}).Clicked() {
				a.pickFiles()
			}
		})
		ui.Box(c).Grow(1).MinWidth(24).FillHeight().DragWindow()
		a.windowControls(c)
	})
}

func (a *App) tabItem(c *ui.Context, tab *Tab) {
	t := a.tokens
	active := tab == a.active
	el := ui.Row(c.Key(tab.id)).AlignItems(ui.Center).Gap(8).Height(34).Basis(220).MinWidth(132).MaxWidth(220).
		Shrink(1).Padding(0, 8, 0, 12).Radius(theme.RadiusSM, theme.RadiusSM, 0, 0).FontSize(theme.TextSM).FontWeight(500).
		Role(ui.RoleTab).Selected(active).Label(tab.name).Drag(tab)
	el.Transition(ui.ElementTransition{Duration: 120e6, Colors: true})
	hover := el.Hovered()
	switch {
	case active:
		el.Background(t.Paper).TextColor(t.Ink)
	case hover:
		el.Background(t.Ink.Alpha(0.06)).TextColor(t.Ink)
	default:
		el.TextColor(t.InkMuted)
	}
	if el.Dragging() {
		el.Opacity(0.4)
	}
	if dragged, over := ui.DragOver[*Tab](el); over && dragged != tab {
		r := el.Bounds()
		x, _, _ := el.PointerPosition()
		at := slices.Index(a.tabs, tab)
		if x > r.W/2 {
			at++
		}
		if from := slices.Index(a.tabs, dragged); at > from {
			at--
		}
		a.moveTab(dragged, at)
	}
	if b, ok := el.PressedButton(); ok {
		switch b {
		case 0:
			if !active {
				a.activate(tab)
			}
		case 2:
			tab.middle = true
		}
	} else if tab.middle {
		tab.middle = false
		if hover {
			a.closeTab(tab, nil)
			return
		}
	}
	if active {
		el.ScrollIntoView()
	}
	m := ui.ContextMenuBase(c, el, &tab.menuOpen)
	m.Popup(func(panel ui.Element) {
		kit.MenuPanel(panel)
		a.tabMenu(c, m, tab)
	})
	dirty := tab.dirty()
	el.Children(func() {
		icons.Icon(c, fileIcon(tab.name, tab.info.Kind), 14)
		ui.Text(c, tab.name).SingleLine().Grow(1).MinWidth(0)
		ui.Box(c).Size(18, 18).Shrink(0).Children(func() {
			if dirty && !hover {
				ui.Box(c).Absolute().Top(5).Left(5).Size(8, 8).Radius(999).Background(t.Warning).Label("Unsaved changes")
			}
			close := ui.ButtonBase(c).Absolute().Top(0).Left(0).Size(18, 18).Center().Radius(theme.RadiusXS).
				TextColor(t.InkMuted).Label("Close " + tab.name)
			if close.Hovered() {
				close.Background(t.Ink.Alpha(0.10)).TextColor(t.Ink)
			}
			if !(hover || (active && !dirty) || close.FocusVisible()) {
				close.Opacity(0)
			}
			close.Children(func() { icons.Icon(c, icons.X, 14) })
			kit.Tooltip(c, close, "Close tab", "Ctrl+W")
			if close.Clicked() {
				a.closeTab(tab, nil)
			}
		})
	})
	kit.Tooltip(c, el, "", "")
}

func (a *App) windowControls(c *ui.Context) {
	t := a.tokens
	ui.Row(c).AlignItems(ui.Center).Gap(2).PaddingX(8).FillHeight().Children(func() {
		button := func(label string, icon icons.Name, size float32, danger bool) bool {
			b := ui.ButtonBase(c).Size(32, 28).Center().Radius(theme.RadiusSM).TextColor(t.InkMuted).Label(label)
			b.Transition(ui.ElementTransition{Duration: 120e6, Colors: true})
			if b.Hovered() {
				if danger {
					b.Background(t.Danger).TextColor(t.AccentInk)
				} else {
					b.Background(t.Ink.Alpha(0.08)).TextColor(t.Ink)
				}
			}
			b.Children(func() { icons.Icon(c, icon, size) })
			return b.Clicked()
		}
		if button("Minimize", icons.Minus, 14, false) {
			a.win.Minimize()
		}
		if button("Maximize", icons.Square, 12, false) {
			if a.win.IsMaximized() {
				a.win.Unmaximize()
			} else {
				a.win.Maximize()
			}
		}
		if button("Close window", icons.X, 14, true) {
			a.win.Close()
		}
	})
}

// windowMenu is the menu of the title bar: keep the window above others,
// minimize, maximize, and close it.
func (a *App) windowMenu(c *ui.Context, m ui.MenuParts) {
	above := a.win.IsAlwaysOnTop()
	if kit.MenuItem(c, m, kit.Item{Icon: icons.Pin, Label: "Always on top", Checked: above}) {
		a.win.SetAlwaysOnTop(!above)
	}
	kit.MenuSeparator(c)
	if kit.MenuItem(c, m, kit.Item{Icon: icons.Minus, Label: "Minimize"}) {
		a.win.Minimize()
	}
	label := "Maximize"
	if a.win.IsMaximized() {
		label = "Restore"
	}
	if kit.MenuItem(c, m, kit.Item{Icon: icons.Square, Label: label}) {
		a.win.ToggleMaximize()
	}
	kit.MenuSeparator(c)
	if kit.MenuItem(c, m, kit.Item{Icon: icons.X, Label: "Close window"}) {
		a.win.Close()
	}
}

func (a *App) recentMenu(c *ui.Context) {
	t := a.tokens
	m := ui.MenuBase(c.Key("recent"), &a.recentOpen)
	open := a.recentOpen
	m.Trigger.Size(18, 28).Margin(0, 0, 0, -2).Center().Radius(theme.RadiusSM).Shrink(0).Label("Recent files")
	if open || m.Trigger.Hovered() {
		m.Trigger.Background(t.Ink.Alpha(0.07)).TextColor(t.Ink)
	} else {
		m.Trigger.TextColor(t.InkMuted)
	}
	m.Trigger.Children(func() { icons.IconStroke(c, icons.ChevronDown, 12, 2) })
	if !open {
		kit.Tooltip(c, m.Trigger, "Recent files", "")
	}
	m.Popup(func(panel ui.Element) {
		kit.MenuPanel(panel).AttachTo(m.Trigger, ui.AnchorBottomLeft, ui.AnchorTopLeft).Margin(6, 0, 0, 0).Width(360)
		ui.Text(c, "Recent files").Padding(6, 8, 4, 8).FontSize(theme.TextXS).FontWeight(500).TextColor(t.InkMuted)
		recent := a.state.Recent
		if len(recent) == 0 {
			ui.Text(c, "Files you open show here.").Padding(2, 8, 8, 8).TextColor(t.InkMuted)
		}
		for _, f := range recent {
			row := m.Item().Row().AlignItems(ui.Center).Gap(8).Height(32).PaddingX(8).Radius(theme.RadiusXS).Label(f.Path)
			if row.Highlighted() {
				row.Background(t.SurfaceHover)
			}
			name := filepathBase(f.Path)
			row.Children(func() {
				icons.Icon(c, fileIcon(name, ""), 14).TextColor(t.InkMuted)
				ui.Text(c, name).FontWeight(500).SingleLine().MaxWidthPercent(60).Shrink(0)
				ui.Text(c, f.Dir).Font(t.Mono).FontSize(theme.TextXS).TextColor(t.InkMuted).SingleLine().
					TextAlign(ui.End).Grow(1).MinWidth(0)
			})
			kit.Tooltip(c, row, f.Path, "")
			if row.Clicked() {
				a.OpenPaths([]string{f.Path})
			}
		}
		if len(recent) > 0 {
			kit.MenuSeparator(c)
			if kit.MenuItem(c, m, kit.Item{Icon: icons.Trash2, Label: "Clear recent files"}) {
				a.clearRecent()
			}
		}
	})
}

func (a *App) tabMenu(c *ui.Context, m ui.MenuParts, tab *Tab) {
	i := slices.Index(a.tabs, tab)
	others := slices.DeleteFunc(slices.Clone(a.tabs), func(o *Tab) bool { return o == tab })
	right := slices.Clone(a.tabs[i+1:])
	canSave := (tab.dirty() || tab.untitled) && tab.editor() != nil
	if kit.MenuItem(c, m, kit.Item{Icon: icons.Save, Label: "Save", Shortcut: "Ctrl+S", Disabled: !canSave}) {
		a.save(tab, nil)
	}
	if kit.MenuItem(c, m, kit.Item{Icon: icons.SaveAll, Label: "Save as...", Shortcut: "Ctrl+Shift+S", Disabled: tab.editor() == nil}) {
		a.saveAs(tab, nil)
	}
	if kit.MenuItem(c, m, kit.Item{Icon: icons.Printer, Label: "Print...", Shortcut: "Ctrl+P", Disabled: !a.canPrint(tab)}) {
		a.print(tab)
	}
	if kit.MenuItem(c, m, kit.Item{Icon: icons.RotateCw, Label: "Reload from disk", Shortcut: "Ctrl+R", Disabled: tab.untitled}) {
		a.confirmReload(tab)
	}
	kit.MenuSeparator(c)
	a.fileItems(c, m, tab)
	kit.MenuSeparator(c)
	if kit.MenuItem(c, m, kit.Item{Icon: icons.X, Label: "Close", Shortcut: "Ctrl+W"}) {
		a.closeTab(tab, nil)
	}
	if kit.MenuItem(c, m, kit.Item{Label: "Close other tabs", Disabled: len(others) == 0}) {
		a.closeTabs(others, func(bool) {})
	}
	if kit.MenuItem(c, m, kit.Item{Label: "Close tabs to the right", Disabled: len(right) == 0}) {
		a.closeTabs(right, func(bool) {})
	}
	if kit.MenuItem(c, m, kit.Item{Label: "Close all tabs"}) {
		a.closeTabs(slices.Clone(a.tabs), func(bool) {})
	}
}

// fileItems are the menu items that act on the tab's file.
func (a *App) fileItems(c *ui.Context, m ui.MenuParts, tab *Tab) {
	if kit.MenuItem(c, m, kit.Item{Icon: icons.Copy, Label: "Copy path", Disabled: tab.untitled}) {
		c.WriteClipboard(tab.path)
		a.Toast("Copied path")
	}
	if kit.MenuItem(c, m, kit.Item{Icon: icons.FolderSearch, Label: "Show in File Manager", Disabled: tab.untitled}) {
		path := tab.path
		go a.desk.ShowInFolder(path)
	}
	if kit.MenuItem(c, m, kit.Item{Icon: icons.ExternalLink, Label: "Open in default app", Disabled: tab.untitled}) {
		path := tab.path
		go a.desk.OpenPath(path)
	}
}
