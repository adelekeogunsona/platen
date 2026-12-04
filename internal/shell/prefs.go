package shell

import (
	"log"
	"slices"

	"github.com/egoist/mygo/ui"

	"platen/internal/desktop"
	"platen/internal/prefs"
	"platen/internal/tex"
	"platen/internal/ui/icons"
	"platen/internal/ui/kit"
	"platen/internal/ui/theme"
)

var paletteLabels = map[string]string{
	"paper": "Paper", "warm": "Warm", "sage": "Sage", "slate": "Slate", "contrast": "Contrast",
	"solarized": "Solarized", "gruvbox": "Gruvbox", "nord": "Nord", "dracula": "Dracula",
	"catppuccin": "Catppuccin", "rose-pine": "Rosé Pine", "tokyo-night": "Tokyo Night", "one": "One",
	"github": "GitHub", "everforest": "Everforest", "ayu": "Ayu", "kanagawa": "Kanagawa",
}

var (
	themes        = []prefs.Theme{prefs.ThemeSystem, prefs.ThemeLight, prefs.ThemeDark}
	themeSegments = []kit.Segment{{Label: "System", Icon: icons.Monitor}, {Label: "Light", Icon: icons.Sun}, {Label: "Dark", Icon: icons.Moon}}
	markdownModes = []string{"live", "source", "preview"}
	markdownSegs  = []kit.Segment{{Label: "Live"}, {Label: "Source"}, {Label: "Preview"}}
	engines       = []kit.Option{{Value: "auto", Label: "Automatic"}, {Value: "pdflatex", Label: "pdfLaTeX"}, {Value: "xelatex", Label: "XeLaTeX"}, {Value: "lualatex", Label: "LuaLaTeX"}}
)

// prefsData is what Preferences reads from the system as it opens.
type prefsData struct {
	fonts     *desktop.FontList
	tex       *tex.Status
	apps      *desktop.DefaultApps
	appsBusy  bool
	texFolder string
}

// openPreferences shows Preferences and reads the fonts, TeX and default
// apps in the background.
func (a *App) openPreferences() {
	a.prefsOpen = true
	a.prefsData.texFolder = a.state.View.TeXFolder
	if a.prefsData.fonts == nil {
		go func() {
			list := a.desk.SystemFonts()
			a.win.Update(func() { a.prefsData.fonts = &list })
		}()
	}
	a.refreshTeX()
	a.refreshApps()
}

func (a *App) refreshTeX() {
	folder := a.state.View.TeXFolder
	go func() {
		s := a.tex.Status(folder)
		a.win.Update(func() { a.prefsData.tex = &s })
	}()
}

func (a *App) refreshApps() {
	go func() {
		apps, err := a.desk.DefaultApps()
		a.win.Update(func() {
			a.prefsData.appsBusy = false
			if err != nil {
				a.prefsData.apps = nil
				return
			}
			a.prefsData.apps = &apps
		})
	}()
}

func (a *App) preferences(c *ui.Context) {
	t := a.tokens
	_, h := c.Size()
	ui.DialogBase(c.Key("prefs"), &a.prefsOpen, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGB(16, 22, 22).Alpha(0.32)).Padding(24).
			Transition(ui.ElementTransition{Duration: 120e6, Enter: &ui.Motion{Opacity: 0}, Exit: &ui.Motion{Opacity: 0}})
		panel.Column().AlignItems(ui.Stretch).Width(520).MaxWidthPercent(100).MaxHeight(h-48).Clip().
			Radius(theme.RadiusLG).Border(1, t.Line).Background(t.Surface).TextColor(t.Ink).Label("Preferences").
			Transition(ui.ElementTransition{Duration: 180e6, ExitDuration: 120e6, Enter: &ui.Motion{Opacity: 0, Scale: 0.98}, Exit: &ui.Motion{Opacity: 0, Scale: 0.98}})
		theme.Apply(panel, theme.ShadowDialog)

		ui.Row(c).Height(48).Shrink(0).AlignItems(ui.Center).Justify(ui.SpaceBetween).PaddingX(20).
			BorderWidth(0, 0, 1, 0).BorderColor(t.LineSoft).Children(func() {
			ui.Text(c, "Preferences").FontSize(theme.TextMD).FontWeight(600).LineHeight(theme.LeadingSnug)
			if kit.IconButton(c, kit.IconButtonOptions{Icon: icons.X, IconSize: 14, Small: true, Label: "Close", Shortcut: "Esc"}).Clicked() {
				a.prefsOpen = false
			}
		})
		ui.Scroll(c).Grow(1).Shrink(1).MinHeight(0).Children(func() {
			ui.Column(c).AlignItems(ui.Stretch).Gap(24).Padding(20).Children(func() {
				a.appearanceSection(c)
				a.windowSection(c)
				a.fontsSection(c)
				a.editorSection(c)
				a.texSection(c)
				a.defaultAppsSection(c)
			})
		})
		ui.Row(c).Shrink(0).AlignItems(ui.Center).Justify(ui.SpaceBetween).Padding(12, 20).
			BorderWidth(1, 0, 0, 0).BorderColor(t.LineSoft).Children(func() {
			if kit.Button(c, kit.ButtonOptions{Label: "Reset defaults", Tone: kit.Ghost, Size: kit.SM, Icon: icons.RotateCcw, IconSize: 13}).Clicked() {
				a.resetPrefs()
			}
			if kit.Button(c, kit.ButtonOptions{Label: "Done", Tone: kit.Primary}).Clicked() {
				a.prefsOpen = false
			}
		})
	})
}

func (a *App) resetPrefs() {
	if err := a.prefs.Reset(); err != nil {
		log.Printf("platen: reset preferences: %v", err)
	}
	recent := a.state.Recent
	a.state = a.prefs.Get()
	a.state.Recent = recent
	a.prefsData.texFolder = ""
	a.refreshTeX()
	a.win.Invalidate()
}

// section is a titled group of settings. The first one has no rule above.
func section(c *ui.Context, title string, first bool, gap float32, header func(), body func()) {
	t := theme.T()
	s := ui.Column(c.Key(title)).AlignItems(ui.Stretch).Gap(gap)
	if !first {
		s.BorderWidth(1, 0, 0, 0).BorderColor(t.LineSoft).Padding(20, 0, 0, 0)
	}
	s.Children(func() {
		ui.Row(c).AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(16).Children(func() {
			ui.Text(c, upper(title)).FontSize(theme.TextXS).FontWeight(500).LetterSpacing(0.3).TextColor(t.InkMuted)
			if header != nil {
				header()
			}
		})
		body()
	})
}

func upper(s string) string {
	b := []rune(s)
	for i, r := range b {
		if r >= 'a' && r <= 'z' {
			b[i] = r - 32
		}
	}
	return string(b)
}

// setting is a muted label with its control at the end of the row.
func setting(c *ui.Context, label string, control func()) {
	ui.Row(c.Key(label)).AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(16).Children(func() {
		ui.Text(c, label).FontSize(theme.TextSM).TextColor(theme.T().InkMuted)
		control()
	})
}

// field is a muted label of fixed width with its control filling the row.
func field(c *ui.Context, label string, control func()) {
	ui.Row(c.Key(label)).AlignItems(ui.Center).Gap(16).Children(func() {
		ui.Text(c, label).Width(112).Shrink(0).FontSize(theme.TextSM).TextColor(theme.T().InkMuted)
		control()
	})
}

func (a *App) appearanceSection(c *ui.Context) {
	t := a.tokens
	section(c, "Appearance", true, 12, nil, func() {
		setting(c, "Color mode", func() {
			sel := max(slices.Index(themes, a.state.Theme), 0)
			kit.Segmented(c, &sel, themeSegments)
			if themes[sel] != a.state.Theme {
				a.setTheme(themes[sel])
			}
		})
		ui.Box(c).Grid().Columns(5).Gap(8).Children(func() {
			for _, id := range theme.Palettes {
				active := a.state.View.Palette == id
				sw := theme.Resolve(id, a.dark)
				b := ui.ButtonBase(c.Key(id)).Column().AlignItems(ui.Center).Gap(6).Padding(8).Radius(theme.RadiusMD).
					FontSize(theme.TextXS).FontWeight(500).Selected(active).Label(paletteLabels[id])
				b.Transition(ui.ElementTransition{Duration: 120e6, Colors: true})
				switch {
				case active:
					b.Border(1, t.Accent).Background(t.AccentSoft).TextColor(t.Accent)
				case b.Hovered():
					b.Border(1, t.Line).Background(t.Paper).TextColor(t.Ink)
				default:
					b.Border(1, t.LineSoft).Background(t.Paper).TextColor(t.InkMuted)
				}
				b.Children(func() {
					ui.Box(c).Height(28).FillWidth().Center().Radius(theme.RadiusXS).Border(1, t.Line.Alpha(0.7)).
						Background(sw.Paper).Children(func() {
						ui.Box(c).Size(12, 12).Radius(999).Background(sw.Accent)
						if active {
							icons.IconStroke(c, icons.Check, 10, 2.5).Absolute().Right(4).Bottom(4).TextColor(t.Accent)
						}
					})
					ui.Text(c, paletteLabels[id]).SingleLine().FillWidth().TextAlign(ui.Center)
				})
				if b.Clicked() && !active {
					a.SetView(func(v *prefs.ViewPrefs) { v.Palette = id })
				}
			}
		})
	})
}

func (a *App) windowSection(c *ui.Context) {
	section(c, "Window", false, 10, nil, func() {
		setting(c, "Interface zoom", func() {
			if step := kit.ZoomControl(c, kit.ZoomOptions{Scale: a.state.View.InterfaceZoom}); step != 2 {
				z := 1.0
				if step != 0 {
					z = kit.StepZoom(a.state.View.InterfaceZoom, step, kit.InterfaceZoomSteps)
				}
				a.SetView(func(v *prefs.ViewPrefs) { v.InterfaceZoom = z })
			}
		})
		on := a.state.View.CloseWithLastTab
		if kit.ToggleRow(c, &on, "Close Platen with the last tab") {
			a.SetView(func(v *prefs.ViewPrefs) { v.CloseWithLastTab = on })
		}
	})
}

func (a *App) fontsSection(c *ui.Context) {
	t := a.tokens
	var all, mono []string
	if f := a.prefsData.fonts; f != nil {
		all, mono = f.All, f.Mono
	}
	options := func(names []string) []kit.Option {
		out := make([]kit.Option, len(names))
		for i, n := range names {
			out[i] = kit.Option{Value: n, Label: n}
		}
		return out
	}
	fontSelect := func(label, value, defaultLabel string, groups []kit.OptionGroup, set func(v *prefs.ViewPrefs, f string)) {
		field(c, label, func() {
			sel := value
			groups = append([]kit.OptionGroup{{Options: []kit.Option{{Value: "", Label: defaultLabel}}}}, groups...)
			if kit.Select(c, &sel, groups) {
				a.SetView(func(v *prefs.ViewPrefs) { set(v, sel) })
			}
		})
	}
	section(c, "Fonts", false, 10, nil, func() {
		v := a.state.View
		system := []kit.OptionGroup{{Label: "System fonts", Options: options(all)}}
		fontSelect("Interface", v.FontUI, "Geist (Default)", system, func(v *prefs.ViewPrefs, f string) { v.FontUI = f })
		fontSelect("Prose", v.FontProse, "Source Serif 4 (Default)", system, func(v *prefs.ViewPrefs, f string) { v.FontProse = f })
		fontSelect("Code", v.FontMono, "Geist Mono (Default)",
			[]kit.OptionGroup{{Label: "Monospace fonts", Options: options(mono)}, {Label: "All fonts", Options: options(all)}},
			func(v *prefs.ViewPrefs, f string) { v.FontMono = f })
		ui.Column(c).Margin(4, 0, 0, 0).Gap(4).Radius(theme.RadiusMD).Border(1, t.LineSoft).Background(t.Paper).
			Padding(10, 14).Children(func() {
			ui.Text(c, "The quick brown fox reads clean prose at a steady pace.").Font(t.Prose).FontSize(theme.TextBase).
				LineHeight(theme.LeadingNormal)
			ui.Text(c, "const platen = { fast: true, offline: true };").Font(t.Mono).FontSize(theme.TextXS).TextColor(t.InkMuted)
		})
	})
}

func (a *App) editorSection(c *ui.Context) {
	section(c, "Editor", false, 10, nil, func() {
		setting(c, "Text zoom", func() {
			if step := kit.ZoomControl(c, kit.ZoomOptions{Scale: a.state.View.TextZoom, Shortcuts: true}); step != 2 {
				z := 1.0
				if step != 0 {
					z = kit.StepZoom(a.state.View.TextZoom, step, kit.TextZoomSteps)
				}
				a.SetView(func(v *prefs.ViewPrefs) { v.TextZoom = z })
			}
		})
		setting(c, "Markdown view", func() {
			sel := max(slices.Index(markdownModes, a.state.View.MarkdownMode), 0)
			kit.Segmented(c, &sel, markdownSegs)
			if mode := markdownModes[sel]; mode != a.state.View.MarkdownMode {
				a.SetView(func(v *prefs.ViewPrefs) { v.MarkdownMode = mode })
			}
		})
		wrap := a.state.View.WrapText
		if kit.ToggleRow(c, &wrap, "Wrap plain text and code") {
			a.SetView(func(v *prefs.ViewPrefs) { v.WrapText = wrap })
		}
		wrapMD := a.state.View.WrapMarkdown
		if kit.ToggleRow(c, &wrapMD, "Wrap Markdown source") {
			a.SetView(func(v *prefs.ViewPrefs) { v.WrapMarkdown = wrapMD })
		}
	})
}

func (a *App) texSection(c *ui.Context) {
	t := a.tokens
	status := a.prefsData.tex
	setFolder := func(folder string) {
		a.prefsData.texFolder = folder
		a.SetView(func(v *prefs.ViewPrefs) { v.TeXFolder = folder })
		a.refreshTeX()
	}
	section(c, "TeX", false, 10, nil, func() {
		line, color := "Looking for TeX…", t.InkMuted
		switch {
		case status == nil:
		case status.Found:
			dist := status.Distribution
			if dist == "" {
				dist = "TeX"
			}
			line = dist + " in " + status.Folder
		default:
			line = "Platen found no TeX. Install TeX Live, MiKTeX, TinyTeX or Tectonic to see TeX files as PDF, or choose the folder of its programs."
			color = t.Warning
		}
		ui.Text(c, line).FontSize(theme.TextSM).TextColor(color)
		field(c, "Engine", func() {
			opts := slices.Clone(engines)
			for i := range opts {
				opts[i].Disabled = opts[i].Value != "auto" && status != nil && status.Found && !slices.Contains(status.Engines, opts[i].Value)
			}
			sel := a.state.View.TeXEngine
			if kit.Select(c, &sel, []kit.OptionGroup{{Options: opts}}) {
				a.SetView(func(v *prefs.ViewPrefs) { v.TeXEngine = sel })
			}
		})
		ui.Text(c, "A “% !TEX program = xelatex” line in a document picks its engine.").PaddingStart(128).
			FontSize(theme.TextXS).TextColor(t.InkMuted)
		field(c, "Folder", func() {
			if kit.TextField(c, &a.prefsData.texFolder, "Found automatically", t.Mono, theme.TextXS) &&
				a.prefsData.texFolder != a.state.View.TeXFolder {
				setFolder(a.prefsData.texFolder)
			}
			if kit.Button(c, kit.ButtonOptions{Label: "Choose", Size: kit.SM, Icon: icons.FolderOpen, IconSize: 13}).Clicked() {
				go func() {
					folder, err := a.tex.PickFolder(a.win)
					a.win.Update(func() {
						switch {
						case err != nil:
							a.Toast(err.Error())
						case folder != "":
							setFolder(folder)
						}
					})
				}()
			}
		})
	})
}

func (a *App) defaultAppsSection(c *ui.Context) {
	t := a.tokens
	apps := a.prefsData.apps
	if apps == nil || len(apps.Types) == 0 {
		return
	}
	busy := a.prefsData.appsBusy
	var others, restorable []string
	for _, ft := range apps.Types {
		switch {
		case !ft.Platen:
			others = append(others, ft.ID)
		case ft.Restorable:
			restorable = append(restorable, ft.ID)
		}
	}
	change := func(action func([]string) error, ids []string) {
		a.prefsData.appsBusy = true
		go func() {
			err := action(ids)
			a.win.Update(func() {
				if err != nil {
					a.Toast(err.Error())
				}
				a.refreshApps()
			})
		}()
	}
	small := func(label string, tone kit.Tone) bool {
		return kit.Button(c.Key(label), kit.ButtonOptions{Label: label, Tone: tone, Size: kit.SM, Disabled: busy}).Clicked()
	}
	header := func() {
		ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
			if len(restorable) > 1 && small("Restore all", kit.Ghost) {
				change(a.desk.RestoreDefaultApp, restorable)
			}
			if apps.Installed && len(others) > 0 && small("Use Platen for all", kit.Secondary) {
				change(a.desk.SetDefaultApp, others)
			}
		})
	}
	section(c, "Default app", false, 10, header, func() {
		if !apps.Installed {
			ui.Text(c, "Install Platen from its .deb package to open these files with it by default.").
				FontSize(theme.TextSM).TextColor(t.InkMuted)
		}
		ui.Column(c).AlignItems(ui.Stretch).Children(func() {
			for _, ft := range apps.Types {
				ui.Row(c.Key(ft.ID)).Height(32).AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(16).PaddingX(4).
					FontSize(theme.TextSM).Children(func() {
					ui.Text(c, ft.Label)
					ui.Row(c).AlignItems(ui.Center).Gap(8).MinWidth(0).Children(func() {
						if ft.Platen {
							ui.Row(c).AlignItems(ui.Center).Gap(6).TextColor(t.Accent).Children(func() {
								icons.IconStroke(c, icons.Check, 13, 2)
								ui.Text(c, "Platen")
							})
							if !ft.Restorable {
								return
							}
							label, tip := "Restore", "Open with the system default"
							if ft.Previous != "" {
								label, tip = "Restore "+ft.Previous, "Open with "+ft.Previous
							}
							b := kit.Button(c.Key(ft.ID+"restore"), kit.ButtonOptions{Label: label, Tone: kit.Ghost, Size: kit.SM, Disabled: busy})
							kit.Tooltip(c, b, tip, "")
							if b.Clicked() {
								change(a.desk.RestoreDefaultApp, []string{ft.ID})
							}
							return
						}
						name := ft.App
						if name == "" {
							name = "No app"
						}
						ui.Text(c, name).SingleLine().MinWidth(0).TextColor(t.InkMuted)
						if apps.Installed && kit.Button(c.Key(ft.ID+"use"), kit.ButtonOptions{Label: "Use Platen", Tone: kit.Ghost, Size: kit.SM, Disabled: busy}).Clicked() {
							change(a.desk.SetDefaultApp, []string{ft.ID})
						}
					})
				})
			}
		})
	})
}
