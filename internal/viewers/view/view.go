// Package view is the contract between the shell and the viewers: what a
// viewer gets to show a file, and what it offers the shell's toolbar,
// status bar, menus and shortcuts.
package view

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"platen/internal/files"
	"platen/internal/prefs"
	"platen/internal/tex"
)

// Host is what the shell does for a viewer.
type Host interface {
	Window() *mygo.Window
	Files() *files.Files
	// View returns the user's view preferences.
	View() prefs.ViewPrefs
	// SetView changes them and stores them.
	SetView(change func(v *prefs.ViewPrefs))
	Toast(text string)
	OpenPaths(paths []string)
	OpenExternal(url string)
	OpenPreferences()
	// TeX compiles TeX documents with the system's distribution.
	TeX() *tex.Tex
	// Ready tells that the first content shows.
	Ready()
}

// Doc is the file a viewer shows.
type Doc struct {
	Host Host
	Info files.FileInfo
	// Untitled is set for a new file that has no path yet; InitialText
	// is its text.
	Untitled    bool
	InitialText string
	// Fail shows that the viewer cannot show the file, and why, in place
	// of the viewer.
	Fail func(err error)
}

// Status is what the status bar shows: items at its start and its end.
// The item equal to Danger shows in the danger color, and the one equal to
// Warning in the warning color.
type Status struct {
	Start, End      []string
	Danger, Warning string
}

// Viewer shows one tab's file.
type Viewer interface {
	// Toolbar builds the viewer's actions in the document toolbar.
	Toolbar(c *ui.Context)
	// Content builds the document below the toolbar.
	Content(c *ui.Context)
	Status() Status
	// Close stops the viewer's work as its tab closes.
	Close()
}

// Editor is a viewer whose text the user edits and saves.
type Editor interface {
	Viewer
	Dirty() bool
	// Text returns the text to write.
	Text() []byte
	// Saved tells that the text written is on disk at info.
	Saved(info files.FileInfo)
}

// Bannerer shows a banner below the toolbar.
type Bannerer interface{ Banner(c *ui.Context) }

// Zoomer zooms in (1), out (-1) or back to 100% (0).
type Zoomer interface{ Zoom(step int) }

// Finder opens its find bar.
type Finder interface{ Find() }

// Reloader reads the file again after it changed on disk.
type Reloader interface{ Reload(info files.FileInfo) }

// Printer lays the document out for the print dialog.
type Printer interface{ PrintJob() *PrintJob }

// PrintJob is what the print dialog prints: the print layout of a web
// page, or a PDF file printed as it is.
type PrintJob struct {
	// Layout prints the layout to PDF bytes, at scale percent of its size.
	Layout func(scale int, opts mygo.PDFOptions) ([]byte, error)
	// PDF is the path of a PDF file to print as it is.
	PDF string
	// Prepare runs first, as a TeX compile of unsaved edits.
	Prepare func() error
	// Paper is the size of the document's own pages, as a presentation's
	// slides. The dialog offers it first among the paper sizes and picks
	// it, with no margins.
	Paper *Paper
}

// Paper is a paper size of a document's own.
type Paper struct {
	Label string
	Size  mygo.PageSize
}
