package shell

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"platen/internal/prefs"
	"platen/internal/ui/icons"
	"platen/internal/ui/kit"
	"platen/internal/ui/theme"
	"platen/internal/viewers/view"
)

func filepathBase(path string) string { return filepath.Base(path) }

// frame lays out a tab: toolbar, banners, the document and the status bar.
func (a *App) frame(c *ui.Context, tab *Tab, actions func(), content func(), status view.Status) {
	t := a.tokens
	ui.Column(c.Key(tab.id)).Grow(1).MinHeight(0).AlignItems(ui.Stretch).Background(t.Paper).Children(func() {
		a.toolbar(c, tab, actions)
		a.conflictBanner(c, tab)
		if b, ok := tab.viewer.(view.Bannerer); ok {
			b.Banner(c)
		}
		ui.Column(c).Grow(1).MinHeight(0).AlignItems(ui.Stretch).Clip().Children(content)
		statusBar(c, status)
	})
}

func (a *App) toolbar(c *ui.Context, tab *Tab, actions func()) {
	t := a.tokens
	ui.Row(c).Height(44).Shrink(0).AlignItems(ui.Center).Gap(8).Padding(0, 12, 0, 16).Background(t.Paper).
		InsetShadow(0, -1, 0, 0, t.LineSoft).Children(func() {
		var path ui.Element
		if tab.untitled {
			path = ui.RichText(c,
				ui.Span{Text: tab.name, Weight: 500, Color: t.Ink},
				ui.Span{Text: "  Unsaved", Font: t.UI, Color: t.InkFaint},
			)
		} else {
			dir := tab.info.Dir
			if dir == "" {
				dir = filepath.Dir(tab.path)
			}
			if dir == "/" {
				dir = ""
			}
			path = ui.RichText(c, ui.Span{Text: dir + "/"}, ui.Span{Text: tab.name, Weight: 500, Color: t.Ink})
		}
		path.Font(t.Mono).FontSize(theme.TextXS).TextColor(t.InkMuted).SingleLine().TruncateStart().Grow(1).MinWidth(0)
		kit.Tooltip(c, path, pick(tab.path != "", tab.path, tab.name), "")
		if actions != nil {
			ui.Row(c).AlignItems(ui.Center).Gap(8).Shrink(0).Children(actions)
		}
		a.appMenu(c, tab)
	})
}

func pick[T any](on bool, yes, no T) T {
	if on {
		return yes
	}
	return no
}

func (a *App) conflictBanner(c *ui.Context, tab *Tab) {
	switch tab.conflict {
	case "changed":
		kit.Banner(c, kit.BannerWarning, tab.name+" changed on disk.", "Reloading discards your unsaved edits.", func() {
			if kit.Button(c, kit.ButtonOptions{Label: "Keep my edits", Size: kit.SM}).Clicked() {
				tab.conflict = ""
			}
			if kit.Button(c, kit.ButtonOptions{Label: "Reload from disk", Size: kit.SM}).Clicked() {
				a.reload(tab)
			}
		})
	case "deleted":
		kit.Banner(c, kit.BannerDanger, tab.name+" was deleted on disk.", "Save to write your edits back to it.", func() {
			if kit.Button(c, kit.ButtonOptions{Label: "Save", Size: kit.SM}).Clicked() {
				a.save(tab, nil)
			}
		})
	}
}

// statusBar is the line under a document.
func statusBar(c *ui.Context, s view.Status) {
	t := theme.T()
	ui.Row(c).Height(26).Shrink(0).AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(16).PaddingX(16).
		Background(t.Bed).FontSize(theme.Text2XS).TextColor(t.InkMuted).FontFeatures("tnum").Children(func() {
		group := func(items []string) {
			ui.Row(c).AlignItems(ui.Center).Gap(16).MinWidth(0).Children(func() {
				for _, it := range items {
					if it == "" {
						continue
					}
					text := ui.Text(c, it).SingleLine()
					switch it {
					case s.Danger:
						text.TextColor(t.Danger)
					case s.Warning:
						text.TextColor(t.Warning)
					}
				}
			})
		}
		group(s.Start)
		group(s.End)
	})
}

// appMenu is the ⋯ button at the end of the toolbar.
func (a *App) appMenu(c *ui.Context, tab *Tab) {
	m := ui.MenuBase(c.Key("app-menu"), &a.appMenuOpen)
	a.menuTrigger(c, m, icons.Ellipsis, "More", a.appMenuOpen)
	m.Popup(func(panel ui.Element) {
		kit.MenuPanel(panel).AttachTo(m.Trigger, ui.AnchorBottomRight, ui.AnchorTopRight).Margin(6, 0, 0, 0)
		if kit.MenuItem(c, m, kit.Item{Icon: icons.FilePlus, Label: "New file", Shortcut: "Ctrl+N"}) {
			a.createUntitled("", "")
		}
		if kit.MenuItem(c, m, kit.Item{Icon: icons.FolderOpen, Label: "Open file", Shortcut: "Ctrl+O"}) {
			a.pickFiles()
		}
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
		if kit.MenuItem(c, m, kit.Item{Icon: icons.Copy, Label: "Copy path", Disabled: tab.untitled}) {
			c.WriteClipboard(tab.path)
			a.Toast("Copied path")
		}
		if kit.MenuItem(c, m, kit.Item{Icon: icons.FolderSearch, Label: "Show in File Manager", Disabled: tab.untitled}) {
			path := tab.path
			go a.desk.ShowInFolder(path)
		}
		if kit.MenuItem(c, m, kit.Item{Icon: icons.RotateCw, Label: "Reload from disk", Shortcut: "Ctrl+R", Disabled: tab.untitled}) {
			a.confirmReload(tab)
		}
		if z, ok := tab.viewer.(view.Zoomer); ok {
			kit.MenuSeparator(c)
			if kit.MenuItem(c, m, kit.Item{Icon: icons.ZoomIn, Label: "Zoom in", Shortcut: "Ctrl++"}) {
				z.Zoom(1)
			}
			if kit.MenuItem(c, m, kit.Item{Icon: icons.ZoomOut, Label: "Zoom out", Shortcut: "Ctrl+-"}) {
				z.Zoom(-1)
			}
			if kit.MenuItem(c, m, kit.Item{Icon: icons.Scan, Label: "Reset zoom", Shortcut: "Ctrl+0"}) {
				z.Zoom(0)
			}
		}
		kit.MenuSeparator(c)
		a.themeItems(c, m)
		if kit.MenuItem(c, m, kit.Item{Icon: icons.SlidersHorizontal, Label: "Preferences", Shortcut: "Ctrl+,"}) {
			a.openPreferences()
		}
		kit.MenuSeparator(c)
		if kit.MenuItem(c, m, kit.Item{Icon: icons.X, Label: "Close tab", Shortcut: "Ctrl+W"}) {
			a.closeTab(tab, nil)
		}
	})
}

// menuTrigger styles a menu's trigger as an IconButton.
func (a *App) menuTrigger(c *ui.Context, m ui.MenuParts, icon icons.Name, label string, open bool) {
	t := a.tokens
	b := m.Trigger.Size(28, 28).Center().Radius(theme.RadiusSM).Shrink(0).Label(label)
	b.Transition(ui.ElementTransition{Duration: 120 * time.Millisecond, Colors: true})
	if open || b.Hovered() {
		b.Background(t.Ink.Alpha(0.07)).TextColor(t.Ink)
	} else {
		b.TextColor(t.InkMuted)
	}
	b.Children(func() { icons.Icon(c, icon, 16) })
	if !open {
		kit.Tooltip(c, b, label, "")
	}
}

func (a *App) themeItems(c *ui.Context, m ui.MenuParts) {
	for _, it := range []struct {
		th    prefs.Theme
		icon  icons.Name
		label string
	}{
		{prefs.ThemeLight, icons.Sun, "Light theme"},
		{prefs.ThemeDark, icons.Moon, "Dark theme"},
		{prefs.ThemeSystem, icons.Monitor, "System theme"},
	} {
		if kit.MenuItem(c, m, kit.Item{Icon: it.icon, Label: it.label, Checked: a.state.Theme == it.th}) {
			a.setTheme(it.th)
		}
	}
}

// themeMenu is the theme button of the empty window.
func (a *App) themeMenu(c *ui.Context) {
	glyph := icons.Monitor
	switch a.state.Theme {
	case prefs.ThemeLight:
		glyph = icons.Sun
	case prefs.ThemeDark:
		glyph = icons.Moon
	}
	m := ui.MenuBase(c.Key("theme-menu"), &a.themeOpen)
	a.menuTrigger(c, m, glyph, "Theme", a.themeOpen)
	m.Popup(func(panel ui.Element) {
		kit.MenuPanel(panel).AttachTo(m.Trigger, ui.AnchorBottomRight, ui.AnchorTopRight).Margin(6, 0, 0, 0)
		a.themeItems(c, m)
		kit.MenuSeparator(c)
		if kit.MenuItem(c, m, kit.Item{Icon: icons.SlidersHorizontal, Label: "Preferences", Shortcut: "Ctrl+,"}) {
			a.openPreferences()
		}
	})
}

func (a *App) clearRecent() {
	if err := a.prefs.ClearRecent(); err == nil {
		a.recentRun++
		a.state.Recent = nil
	}
}

// refreshRecent lists the recent files that still exist, checking them on
// a goroutine.
func (a *App) refreshRecent() {
	a.recentRun++
	run := a.recentRun
	go func() {
		recent := a.prefs.Recent()
		a.win.Update(func() {
			if run == a.recentRun {
				a.state.Recent = recent
			}
		})
	}()
}

// emptyState is the window with no tabs.
func (a *App) emptyState(c *ui.Context) {
	ui.Box(c).Grow(1).Children(func() {
		ui.Scroll(c.Key("empty")).Fill().Children(func() {
			ui.Column(c).FillWidth().AlignItems(ui.Center).Padding(72, 24, 48, 24).Children(func() {
				ui.Column(c).FillWidth().MaxWidth(560).
					Transition(ui.ElementTransition{Duration: 120 * time.Millisecond, Enter: &ui.Motion{Opacity: 0}}).
					Children(func() { a.emptyContent(c) })
			})
		})
		ui.Row(c).Absolute().Top(10).Right(12).AlignItems(ui.Center).Gap(4).Children(func() {
			a.themeMenu(c)
			if kit.IconButton(c, kit.IconButtonOptions{Icon: icons.SlidersHorizontal, Label: "Preferences", Shortcut: "Ctrl+,"}).Clicked() {
				a.openPreferences()
			}
		})
	})
}

func (a *App) emptyContent(c *ui.Context) {
	t := a.tokens
	ui.Image(c, appMark()).Size(48, 48)
	ui.Text(c, "Open a file").Margin(24, 0, 0, 0).Font(t.Prose).FontSize(theme.TextXL).LineHeight(theme.LeadingTight).
		FontWeight(600).LetterSpacing(-0.02 * theme.TextXL)
	ui.Text(c, "Text, code, Markdown, SVG, PDF, DOCX, PPTX and images open in their own tabs. Drop a file anywhere in this window.").
		Margin(8, 0, 0, 0).MaxWidth(460).FontSize(theme.TextBase).LineHeight(theme.LeadingNormal).TextColor(t.InkMuted)
	ui.Row(c).Margin(24, 0, 0, 0).Wrap().AlignItems(ui.Center).Gap(12).Children(func() {
		if kit.Button(c, kit.ButtonOptions{Label: "Open file", Tone: kit.Primary, Size: kit.LG, Icon: icons.FolderOpen}).Clicked() {
			a.pickFiles()
		}
		if kit.Button(c, kit.ButtonOptions{Label: "New file", Size: kit.LG, Icon: icons.FilePlus}).Clicked() {
			a.createUntitled("", "")
		}
		ui.Row(c).AlignItems(ui.Center).Gap(6).PaddingStart(4).Children(func() {
			kit.Kbd(c, "Ctrl+O")
			kit.Kbd(c, "Ctrl+N")
		})
	})
	recent := a.state.Recent
	if len(recent) == 0 {
		return
	}
	ui.Column(c).Margin(48, 0, 0, 0).AlignItems(ui.Stretch).Children(func() {
		ui.Row(c).Margin(0, 0, 8, 0).PaddingStart(12).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
			ui.Text(c, "Recent files").FontSize(theme.TextXS).FontWeight(500).TextColor(t.InkMuted)
			if kit.Button(c, kit.ButtonOptions{Label: "Clear list", Tone: kit.Ghost, Size: kit.SM}).Clicked() {
				a.clearRecent()
			}
		})
		now := time.Now()
		for _, f := range recent {
			row := ui.ButtonBase(c.Key(f.Path)).Row().AlignItems(ui.Center).Gap(12).Height(52).PaddingX(12).
				Radius(theme.RadiusMD).Label(f.Path)
			row.Transition(ui.ElementTransition{Duration: 120 * time.Millisecond, Colors: true})
			if row.Hovered() {
				row.Background(t.SurfaceHover)
			}
			name := filepath.Base(f.Path)
			row.Children(func() {
				ui.Box(c).Size(32, 32).Center().Radius(theme.RadiusSM).Background(t.Bed).TextColor(t.InkMuted).Shrink(0).
					Children(func() { icons.Icon(c, fileIcon(name, ""), 16) })
				ui.Column(c).Gap(2).Grow(1).MinWidth(0).Children(func() {
					ui.Text(c, name).FontWeight(500).SingleLine()
					ui.Text(c, f.Dir).Font(t.Mono).FontSize(theme.TextXS).TextColor(t.InkMuted).SingleLine()
				})
				ui.Text(c, view.FormatWhen(f.OpenedAt, now)).FontSize(theme.TextXS).TextColor(t.InkMuted).
					FontFeatures("tnum").Shrink(0)
			})
			kit.Tooltip(c, row, f.Path, "")
			if row.Clicked() {
				a.OpenPaths([]string{f.Path})
			}
		}
	})
}

var markSVG *ui.SVG

// appMark is Platen's mark: a sheet under a blue platen bar with a white
// caret.
func appMark() *ui.SVG {
	if markSVG == nil {
		ink, paper, blue := "#171a1b", "#fcfdfc", "#3b7fea"
		markSVG = ui.MustParseSVG([]byte(strings.NewReplacer("INK", ink, "PAPER", paper, "BLUE", blue).Replace(
			`<svg xmlns="http://www.w3.org/2000/svg" width="64" height="64" viewBox="0 0 64 64">` +
				`<rect width="64" height="64" rx="16" fill="INK"/>` +
				`<rect x="0.5" y="0.5" width="63" height="63" rx="15.5" fill="none" stroke="PAPER" stroke-opacity="0.14"/>` +
				`<rect x="15" y="10" width="34" height="44" rx="4" fill="PAPER"/>` +
				`<rect x="21" y="17" width="22" height="3.5" rx="1.75" fill="INK" fill-opacity="0.22"/>` +
				`<rect x="21" y="23" width="15" height="3.5" rx="1.75" fill="INK" fill-opacity="0.22"/>` +
				`<rect x="21" y="44" width="18" height="3.5" rx="1.75" fill="INK" fill-opacity="0.22"/>` +
				`<rect x="10" y="29" width="44" height="10" rx="5" fill="BLUE"/>` +
				`<rect x="38" y="26" width="3" height="16" rx="1.5" fill="PAPER"/></svg>`)))
	}
	return markSVG
}

// kindLabel is the file type a problem screen names.
func kindLabel(name string) string {
	if ext := view.Extension(name); ext != "" {
		return strings.ToUpper(ext)
	}
	return "File"
}

// problem is the screen of a file Platen cannot show.
func (a *App) problem(c *ui.Context, tab *Tab, title, detail string, primary kit.ButtonOptions, onPrimary func()) {
	t := a.tokens
	a.frame(c, tab, nil, func() {
		ui.Column(c).Grow(1).Center().Padding(24).Children(func() {
			ui.Column(c).MaxWidth(440).AlignItems(ui.Center).Children(func() {
				ui.Box(c).Size(48, 48).Center().Radius(theme.RadiusMD).Background(t.DangerSoft).TextColor(t.Danger).
					Children(func() { icons.Icon(c, icons.CircleAlert, 24) })
				ui.Text(c, title).Margin(16, 0, 0, 0).FontSize(theme.TextMD).FontWeight(600).TextAlign(ui.Center)
				ui.Text(c, detail).Margin(6, 0, 0, 0).FontSize(theme.TextBase).LineHeight(theme.LeadingNormal).
					TextColor(t.InkMuted).TextAlign(ui.Center)
				ui.Text(c, tab.path).Margin(12, 0, 0, 0).Font(t.Mono).FontSize(theme.TextXS).TextColor(t.InkMuted).
					TextAlign(ui.Center)
				ui.Row(c).Margin(24, 0, 0, 0).Gap(8).Children(func() {
					if kit.Button(c, primary).Clicked() {
						onPrimary()
					}
					if kit.Button(c, kit.ButtonOptions{Label: "Close tab"}).Clicked() {
						a.closeTab(tab, nil)
					}
				})
			})
		})
	}, view.Status{Start: []string{kindLabel(tab.name)}, End: []string{"Not loaded"}})
}

func (a *App) unreadable(c *ui.Context, tab *Tab) {
	detail := tab.err
	if detail == "The file was moved or deleted." {
		detail += "\nPut it back at this path, then try again."
	}
	a.problem(c, tab, fmt.Sprintf("Cannot open %s", tab.name), detail,
		kit.ButtonOptions{Label: "Try again", Tone: kit.Primary, Icon: icons.RotateCw}, func() { a.reload(tab) })
}

func (a *App) unsupported(c *ui.Context, tab *Tab) {
	a.problem(c, tab, fmt.Sprintf("Platen cannot show %s", tab.name),
		"Platen shows text, code, Markdown, SVG, PDF, DOCX, PPTX and image files. Open this file in the app your system uses for it.",
		kit.ButtonOptions{Label: "Open in default app", Tone: kit.Primary, Icon: icons.ExternalLink},
		func() {
			path := tab.path
			go a.desk.OpenPath(path)
		})
}
