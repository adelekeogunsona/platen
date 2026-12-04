package desktop

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/egoist/mygo"
)

// PrintOptions describe how a document goes on paper.
type PrintOptions struct {
	// Paper is a4, a3, a5, letter, legal, tabloid, or own for Own.
	Paper string
	// Own is the size of the document's own pages.
	Own       mygo.PageSize
	Landscape bool
	// Margins is default, narrow, wide or none.
	Margins string
	// Scale is the size of the content in percent.
	Scale int
	// Pages lists 1-based pages and ranges, such as "1-3, 5". Empty prints
	// every page.
	Pages  string
	Copies int
	// Printer is the name of the printer. Empty writes a PDF file.
	Printer string
}

// Printer is a printer the system can print to.
type Printer struct {
	Name    string
	Default bool
}

// cupsMedia maps the paper sizes of PrintOptions to CUPS media names.
var cupsMedia = map[string]string{
	"a4":      "A4",
	"a3":      "A3",
	"a5":      "A5",
	"letter":  "Letter",
	"legal":   "Legal",
	"tabloid": "Tabloid",
}

var papers = map[string]mygo.PageSize{
	"a4":      mygo.PageA4,
	"a3":      mygo.PageA3,
	"a5":      mygo.PageA5,
	"letter":  mygo.PageLetter,
	"legal":   mygo.PageLegal,
	"tabloid": mygo.PageTabloid,
}

// OwnPaper is the Paper of a document's own page size.
const OwnPaper = "own"

// media is the CUPS media name of o's paper.
func (o PrintOptions) media() (string, bool) {
	if o.Paper == OwnPaper && o.Own.Width > 0 && o.Own.Height > 0 {
		return fmt.Sprintf("Custom.%.2fx%.2fin", o.Own.Width, o.Own.Height), true
	}
	m, ok := cupsMedia[o.Paper]
	return m, ok
}

// margins in inches.
var margins = map[string]float64{"default": 0.4, "narrow": 0.25, "wide": 1, "none": 0}

// PDF is how WebKit lays a page out for o: its paper, orientation and
// margins, with backgrounds.
func (o PrintOptions) PDF() mygo.PDFOptions {
	size, ok := papers[o.Paper]
	switch {
	case o.Paper == OwnPaper && o.Own.Width > 0 && o.Own.Height > 0:
		size = o.Own
	case !ok:
		size = mygo.PageA4
	}
	m, ok := margins[o.Margins]
	if !ok {
		m = margins["default"]
	}
	return mygo.PDFOptions{PageSize: size, Landscape: o.Landscape, Margins: &mygo.Margins{Top: m, Right: m, Bottom: m, Left: m}, Background: true}
}

// ScalePercent is o.Scale within 10% and 400%, 100% when unset.
func (o PrintOptions) ScalePercent() int {
	if o.Scale < 10 || o.Scale > 400 {
		return 100
	}
	return o.Scale
}

// PageRanges reads 1-based pages such as "1-3, 5" as [first, last] pairs.
func PageRanges(pages string) ([][2]int, error) {
	var out [][2]int
	for part := range strings.SplitSeq(pages, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		from, to, isRange := strings.Cut(part, "-")
		start, err := strconv.Atoi(strings.TrimSpace(from))
		end := start
		if err == nil && isRange {
			end, err = strconv.Atoi(strings.TrimSpace(to))
		}
		if err != nil || start < 1 || end < start {
			return nil, fmt.Errorf("Pages must look like 1-3, 5, not %q.", part)
		}
		out = append(out, [2]int{start, end})
	}
	return out, nil
}

func formatRanges(ranges [][2]int) string {
	parts := make([]string, len(ranges))
	for i, r := range ranges {
		if r[0] == r[1] {
			parts[i] = strconv.Itoa(r[0])
		} else {
			parts[i] = fmt.Sprintf("%d-%d", r[0], r[1])
		}
	}
	return strings.Join(parts, ",")
}

// Printers lists the printers of the system, the default one first.
func Printers() []Printer { return listPrinters() }

// PrintFile sends the PDF file at path to the printer that opts names, as
// it is, under the job name title. CUPS prints the pages, copies and paper
// size of opts.
func PrintFile(path, title string, opts PrintOptions) error {
	if opts.Printer == "" {
		return errors.New("Choose a printer.")
	}
	ranges, err := PageRanges(opts.Pages)
	if err != nil {
		return err
	}
	options := map[string]string{"copies": strconv.Itoa(max(1, min(opts.Copies, 99)))}
	if len(ranges) > 0 {
		options["page-ranges"] = formatRanges(ranges)
	}
	if media, ok := opts.media(); ok {
		options["media"] = media
	}
	return printFile(opts.Printer, path, title, options)
}

// PickPDF asks where to save a PDF file, suggesting suggested. It returns
// "" when the user cancels.
func PickPDF(win *mygo.Window, suggested string) (string, error) {
	path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
		Parent:            win,
		Title:             "Save as PDF",
		DefaultPath:       suggested,
		ButtonLabel:       "Save",
		CreateDirectories: true,
		Filters:           []mygo.FileFilter{{Name: "PDF documents", Extensions: []string{"pdf"}}},
	})
	if err != nil || path == "" {
		return "", err
	}
	if !strings.EqualFold(filepath.Ext(path), ".pdf") {
		path += ".pdf"
	}
	return path, nil
}

// SameFile reports whether a and b are the same file on disk.
func SameFile(a, b string) bool {
	ia, err := os.Stat(a)
	if err != nil {
		return false
	}
	ib, err := os.Stat(b)
	return err == nil && os.SameFile(ia, ib)
}
