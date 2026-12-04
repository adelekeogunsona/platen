// Package prefs keeps the user's theme and recent files in a JSON file in
// the app's data folder, so the theme applies before the first paint.
package prefs

import (
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/egoist/mygo"

	"platen/internal/files"
)

const maxRecent = 8

// Theme is the appearance the user picked.
type Theme string

const (
	ThemeSystem Theme = "system"
	ThemeLight  Theme = "light"
	ThemeDark   Theme = "dark"
)

// RecentFile is a file the user opened.
type RecentFile struct {
	Path string `json:"path"`
	// Dir is the folder of the file, with the home folder written as ~.
	Dir string `json:"dir,omitzero"`
	// OpenedAt is when the user last opened it, in Unix milliseconds.
	OpenedAt int64 `json:"openedAt"`
}

// ViewPrefs holds the user's remembered appearance, font, and viewer settings.
type ViewPrefs struct {
	Palette      string  `json:"palette"`
	FontUI       string  `json:"fontUI"`
	FontProse    string  `json:"fontProse"`
	FontMono     string  `json:"fontMono"`
	TextZoom     float64 `json:"textZoom"`
	MarkdownMode string  `json:"markdownMode"`
	// MarkdownSplit shows the rendered preview beside the Markdown source.
	MarkdownSplit bool   `json:"markdownSplit"`
	TeXMode       string `json:"texMode"`
	// TeXSplit shows the rendered preview beside the TeX source.
	TeXSplit     bool   `json:"texSplit"`
	SVGMode      string `json:"svgMode"`
	WrapText     bool   `json:"wrapText"`
	WrapMarkdown bool   `json:"wrapMarkdown"`
	Minimap      bool   `json:"minimap"`
	// InterfaceZoom scales the whole window; 1 is 100%.
	InterfaceZoom float64 `json:"interfaceZoom"`
	// CloseWithLastTab closes the window when the user closes its last tab.
	CloseWithLastTab bool `json:"closeWithLastTab"`
	// TeXEngine is auto, pdflatex, xelatex or lualatex.
	TeXEngine string `json:"texEngine"`
	// TeXFolder holds the TeX programs; "" finds them on PATH and in the
	// usual install folders.
	TeXFolder string `json:"texFolder"`
}

func defaultView() ViewPrefs {
	return ViewPrefs{
		Palette:      "paper",
		TextZoom:     1,
		MarkdownMode: "live",
		TeXMode:      "source",
		TeXSplit:     true,
		SVGMode:      "visual",
		WrapText:     false,
		WrapMarkdown: true,
		Minimap:      false,

		InterfaceZoom:    1,
		CloseWithLastTab: true,
		TeXEngine:        "auto",
	}
}

// Limits of ViewPrefs.InterfaceZoom.
const (
	MinInterfaceZoom = 0.75
	MaxInterfaceZoom = 2
)

// palettes are the color themes Platen offers.
var palettes = []string{
	"paper", "warm", "sage", "slate", "contrast", "solarized", "gruvbox", "nord", "dracula",
	"catppuccin", "rose-pine", "tokyo-night", "one", "github", "everforest", "ayu", "kanagawa",
}

func normalizeView(v ViewPrefs) ViewPrefs {
	if !slices.Contains(palettes, v.Palette) {
		v.Palette = "paper"
	}
	if v.TextZoom < 0.5 || v.TextZoom > 3 {
		v.TextZoom = 1
	}
	if v.InterfaceZoom < MinInterfaceZoom || v.InterfaceZoom > MaxInterfaceZoom {
		v.InterfaceZoom = 1
	}
	if v.MarkdownMode != "live" && v.MarkdownMode != "source" && v.MarkdownMode != "preview" {
		v.MarkdownMode = "live"
	}
	if v.TeXMode != "source" && v.TeXMode != "preview" {
		v.TeXMode = "source"
	}
	if !slices.Contains([]string{"auto", "pdflatex", "xelatex", "lualatex"}, v.TeXEngine) {
		v.TeXEngine = "auto"
	}
	if v.SVGMode != "visual" && v.SVGMode != "source" {
		v.SVGMode = "visual"
	}
	return v
}

// State is what Prefs stores.
type State struct {
	Theme  Theme        `json:"theme"`
	Recent []RecentFile `json:"recent"`
	View   ViewPrefs    `json:"view"`
	// OpenFolder is the folder of the files the user last picked to open.
	OpenFolder string `json:"openFolder,omitzero"`
}

// Prefs holds the preferences and recent files in prefs.json.
type Prefs struct {
	mu    sync.Mutex
	path  string
	state State
}

// Load reads the stored preferences and applies the stored theme. Call it
// before App.Run so the window opens in that appearance. Missing or damaged
// files give the defaults.
func Load() *Prefs {
	p := read()
	mygo.Theme.SetSource(mygo.ThemeSource(p.state.Theme))
	return p
}

func read() *Prefs {
	p := &Prefs{state: State{Theme: ThemeSystem, Recent: []RecentFile{}, View: defaultView()}}
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		log.Printf("platen: preferences folder: %v", err)
		return p
	}
	p.path = filepath.Join(dir, "prefs.json")
	data, err := os.ReadFile(p.path)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			log.Printf("platen: read preferences: %v", err)
		}
		return p
	}
	s := State{Theme: ThemeSystem, Recent: []RecentFile{}, View: defaultView()}
	if err := json.Unmarshal(data, &s); err != nil {
		log.Printf("platen: preferences: %v", err)
		return p
	}
	if s.Theme != ThemeLight && s.Theme != ThemeDark {
		s.Theme = ThemeSystem
	}
	if s.Recent == nil {
		s.Recent = []RecentFile{}
	}
	s.View = normalizeView(s.View)
	p.state = s
	return p
}

// Get returns the theme, the view preferences, and the recent files as
// stored. Recent checks which recent files still exist.
func (p *Prefs) Get() State {
	p.mu.Lock()
	recent := slices.Clone(p.state.Recent)
	s := State{Theme: p.state.Theme, View: p.state.View, OpenFolder: p.state.OpenFolder}
	p.mu.Unlock()
	s.Recent = withDirs(recent)
	return s
}

// Recent returns the recent files that still exist. It reads the disk, so
// call it off the main thread.
func (p *Prefs) Recent() []RecentFile {
	p.mu.Lock()
	recent := slices.Clone(p.state.Recent)
	p.mu.Unlock()
	return withDirs(slices.DeleteFunc(recent, func(r RecentFile) bool {
		info, err := os.Stat(r.Path)
		return err != nil || info.IsDir()
	}))
}

func withDirs(recent []RecentFile) []RecentFile {
	for i := range recent {
		recent[i].Dir = files.DisplayDir(filepath.Dir(recent[i].Path))
	}
	return recent
}

// SetTheme stores the theme and applies it to every window.
func (p *Prefs) SetTheme(theme Theme) error {
	if theme != ThemeLight && theme != ThemeDark {
		theme = ThemeSystem
	}
	mygo.Theme.SetSource(mygo.ThemeSource(theme))
	return p.update(func(s *State) { s.Theme = theme })
}

// SetView stores the user's zoom, viewer mode, line wrap, and minimap preferences.
func (p *Prefs) SetView(v ViewPrefs) error {
	v = normalizeView(v)
	return p.update(func(s *State) { s.View = v })
}

// Reset gives the theme and every view preference their defaults, and
// keeps the recent files.
func (p *Prefs) Reset() error {
	mygo.Theme.SetSource(mygo.ThemeSource(ThemeSystem))
	return p.update(func(s *State) {
		s.Theme = ThemeSystem
		s.View = defaultView()
	})
}

// AddRecent puts path first in the recent files.
func (p *Prefs) AddRecent(path string) error {
	if err := mygo.App.AddRecentDocument(path); err != nil {
		log.Printf("platen: add recent document: %v", err)
	}
	return p.update(func(s *State) {
		s.Recent = slices.DeleteFunc(s.Recent, func(r RecentFile) bool { return r.Path == path })
		s.Recent = slices.Insert(s.Recent, 0, RecentFile{Path: path, OpenedAt: time.Now().UnixMilli()})
		s.Recent = s.Recent[:min(len(s.Recent), maxRecent)]
	})
}

// SetOpenFolder stores the folder the open dialog shows first.
func (p *Prefs) SetOpenFolder(dir string) error {
	return p.update(func(s *State) { s.OpenFolder = dir })
}

// ClearRecent forgets the recent files.
func (p *Prefs) ClearRecent() error {
	return p.update(func(s *State) { s.Recent = []RecentFile{} })
}

func (p *Prefs) update(change func(*State)) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	change(&p.state)
	if p.path == "" {
		return nil
	}
	data, err := json.MarshalIndent(p.state, "", "  ")
	if err != nil {
		return err
	}
	return files.WriteFileAtomic(p.path, data)
}
