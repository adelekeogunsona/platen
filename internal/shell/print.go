package shell

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"platen/internal/desktop"
	"platen/internal/files"
	"platen/internal/ui/icons"
	"platen/internal/ui/kit"
	"platen/internal/ui/theme"
	"platen/internal/viewers/pdf"
	"platen/internal/viewers/view"
)

// printSettings are the choices of the print dialog.
type printSettings struct {
	printer   string
	paper     string
	landscape bool
	margins   string
	scale     int
	copies    int
	custom    bool
	pages     string
}

// rememberedPrint holds the settings of the last print while Platen runs.
var rememberedPrint *printSettings

var (
	paperOptions = []kit.OptionGroup{{Options: []kit.Option{
		{Value: "a4", Label: "A4"}, {Value: "letter", Label: "Letter"}, {Value: "legal", Label: "Legal"},
		{Value: "a3", Label: "A3"}, {Value: "a5", Label: "A5"}, {Value: "tabloid", Label: "Tabloid"},
	}}}
	marginOptions = []kit.OptionGroup{{Options: []kit.Option{
		{Value: "default", Label: "Default"}, {Value: "narrow", Label: "Narrow"}, {Value: "wide", Label: "Wide"}, {Value: "none", Label: "None"},
	}}}
	layoutSegments = []kit.Segment{{Label: "Portrait"}, {Label: "Landscape"}}
	rangeSegments  = []kit.Segment{{Label: "All"}, {Label: "Custom"}}
)

// letterRegions print on US Letter paper.
var letterRegions = map[string]bool{"US": true, "CA": true, "MX": true, "PH": true, "CL": true, "CO": true, "VE": true, "GT": true, "CR": true, "PR": true}

var localeRegion = regexp.MustCompile(`^[a-z]{2,3}_([A-Z]{2})`)

func defaultPrintSettings() printSettings {
	paper := "a4"
	for _, k := range []string{"LC_ALL", "LC_PAPER", "LANG"} {
		if v := os.Getenv(k); v != "" {
			if m := localeRegion.FindStringSubmatch(v); m != nil && letterRegions[m[1]] {
				paper = "letter"
			}
			break
		}
	}
	return printSettings{paper: paper, margins: "default", scale: 100, copies: 1}
}

// printState is the print dialog: its tab, what it prints, and the
// preview of the pages.
type printState struct {
	tab *Tab
	job *view.PrintJob
	set printSettings
	// open is false once the user closes the dialog.
	open     bool
	printers []desktop.Printer
	// prepared is set once the job's Prepare ran, and failed when it
	// failed.
	prepared, failed bool

	// layout is the page setup of the preview, and gen counts the layouts
	// asked for, so a slow layout never replaces a later one.
	layout  string
	gen     int
	loading bool
	err     string
	preview *pdf.Preview
	// src is the PDF that the preview shows and that prints; tmp is set
	// when it is a layout Platen wrote.
	src, tmp string
	busy     bool

	scaleText, copiesText string
	mu                    sync.Mutex
}

func (a *App) canPrint(tab *Tab) bool {
	if tab == nil || tab.viewer == nil {
		return false
	}
	p, ok := tab.viewer.(view.Printer)
	return ok && p.PrintJob() != nil
}

func (a *App) print(tab *Tab) {
	p, ok := tab.viewer.(view.Printer)
	if !ok || a.printing != nil {
		return
	}
	job := p.PrintJob()
	if job == nil {
		return
	}
	set := defaultPrintSettings()
	if rememberedPrint != nil {
		set = *rememberedPrint
	}
	switch {
	case job.Paper != nil:
		size := job.Paper.Size
		set.paper, set.margins, set.landscape = desktop.OwnPaper, "none", size.Width > size.Height
	case set.paper == desktop.OwnPaper:
		d := defaultPrintSettings()
		set.paper, set.margins = d.paper, d.margins
	}
	s := &printState{tab: tab, job: job, set: set, open: true, loading: true,
		scaleText: strconv.Itoa(set.scale), copiesText: strconv.Itoa(set.copies)}
	a.printing = s
	go func() {
		list := desktop.Printers()
		a.win.Update(func() {
			s.printers = list
			if s.set.printer != "" && !slices.ContainsFunc(list, func(p desktop.Printer) bool { return p.Name == s.set.printer }) {
				s.set.printer = ""
			}
		})
	}()
	go func() {
		var err error
		if job.Prepare != nil {
			err = job.Prepare()
		}
		a.win.Update(func() {
			s.prepared = true
			if err != nil {
				s.loading, s.err, s.failed = false, err.Error(), true
			}
		})
	}()
}

func (a *App) endPrint() {
	s := a.printing
	if s == nil {
		return
	}
	a.printing = nil
	s.gen++
	if s.preview != nil {
		s.preview.Close()
	}
	if s.tmp != "" {
		os.Remove(s.tmp)
	}
}

// relayout shows the pages for the settings. A PDF file shows as it is;
// a layout prints again after a 200 ms pause in the changes.
func (a *App) relayout(s *printState) {
	s.gen++
	gen := s.gen
	s.loading, s.err = true, ""
	if s.job.Layout == nil {
		path := s.job.PDF
		go func() {
			p, err := pdf.OpenPreview(a.win, path)
			a.win.Update(func() { a.showPreview(s, gen, p, path, "", err) })
		}()
		return
	}
	set := s.set
	time.AfterFunc(200*time.Millisecond, func() {
		a.win.Update(func() {
			if s.gen != gen || a.printing != s {
				return
			}
			go func() {
				path, err := s.writeLayout(set)
				var p *pdf.Preview
				if err == nil {
					p, err = pdf.OpenPreview(a.win, path)
				}
				a.win.Update(func() { a.showPreview(s, gen, p, path, path, err) })
			}()
		})
	})
}

// options are the print options of set for the job.
func (s *printState) options(set printSettings) desktop.PrintOptions {
	opts := desktop.PrintOptions{Paper: set.paper, Landscape: set.landscape, Margins: set.margins, Scale: set.scale, Copies: set.copies, Printer: set.printer}
	if s.job.Paper != nil {
		// Paper sizes stand in portrait, and a wide page lies in landscape.
		size := s.job.Paper.Size
		opts.Own = mygo.PageSize{Width: min(size.Width, size.Height), Height: max(size.Width, size.Height)}
	}
	return opts
}

// papers are the paper sizes the dialog offers for the job.
func (s *printState) papers() []kit.OptionGroup {
	if s.job.Paper == nil {
		return paperOptions
	}
	own := kit.Option{Value: desktop.OwnPaper, Label: s.job.Paper.Label}
	return []kit.OptionGroup{{Options: append([]kit.Option{own}, paperOptions[0].Options...)}}
}

// writeLayout prints the layout for set to a temporary PDF file.
func (s *printState) writeLayout(set printSettings) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	opts := s.options(set)
	data, err := s.job.Layout(opts.ScalePercent(), opts.PDF())
	if err != nil {
		return "", err
	}
	f, err := os.CreateTemp("", "platen-print-*.pdf")
	if err != nil {
		return "", err
	}
	if _, err = f.Write(data); err == nil {
		err = f.Close()
	} else {
		f.Close()
	}
	if err != nil {
		os.Remove(f.Name())
		return "", err
	}
	return f.Name(), nil
}

func (a *App) showPreview(s *printState, gen int, p *pdf.Preview, path, tmp string, err error) {
	if s.gen != gen || a.printing != s {
		if p != nil {
			p.Close()
		}
		if tmp != "" {
			os.Remove(tmp)
		}
		return
	}
	s.loading = false
	if err != nil {
		s.err = err.Error()
		return
	}
	if s.preview != nil {
		p.Follow(s.preview)
		s.preview.Close()
	}
	if s.tmp != "" {
		os.Remove(s.tmp)
	}
	s.preview, s.src, s.tmp = p, path, tmp
}

// selectedPages reads pages such as "1-3, 5" up to total; ok is false
// when the text is no list of pages.
func selectedPages(text string, total int) (pages []int, ok bool) {
	ranges, err := desktop.PageRanges(text)
	if err != nil {
		return nil, false
	}
	seen := map[int]bool{}
	for _, r := range ranges {
		for n := r[0]; n <= min(r[1], total); n++ {
			if !seen[n] {
				seen[n] = true
				pages = append(pages, n)
			}
		}
	}
	slices.Sort(pages)
	return pages, len(pages) > 0
}

// suggestedPDF is where Save as PDF suggests the file: beside the
// document, named after it, or after its chosen pages.
func suggestedPDF(tab *Tab, pages string) string {
	stem := strings.TrimSuffix(tab.name, filepath.Ext(tab.name))
	if stem == "" {
		stem = "Document"
	}
	name := stem + ".pdf"
	if tab.info.Kind == files.KindPDF {
		name = stem + ", copy.pdf"
		if pages != "" {
			name = stem + ", pages " + strings.Join(strings.Fields(pages), "") + ".pdf"
		}
	}
	if tab.path == "" || tab.untitled {
		return name
	}
	return filepath.Join(filepath.Dir(tab.path), name)
}

func (a *App) submitPrint(s *printState, pages []int) {
	set := s.set
	opts := s.options(set)
	if pages != nil {
		opts.Pages = set.pages
	}
	s.busy = true
	src, name, suggested := s.src, s.tab.name, suggestedPDF(s.tab, opts.Pages)
	go func() {
		done, err := "", error(nil)
		if opts.Printer != "" {
			if err = desktop.PrintFile(src, name, opts); err == nil {
				done = fmt.Sprintf("Sent %s to %s", name, opts.Printer)
			}
		} else {
			var path string
			if path, err = desktop.PickPDF(a.win, suggested); err == nil && path != "" {
				if err = savePDF(src, path, pages); err == nil {
					done = "Saved " + filepath.Base(path)
				}
			}
		}
		a.win.Update(func() {
			s.busy = false
			switch {
			case err != nil:
				a.Toast(err.Error())
			case done != "":
				rememberedPrint = &set
				a.endPrint()
				a.Toast(done)
			}
		})
	}()
}

// savePDF writes the PDF at src, or its pages, to path.
func savePDF(src, path string, pages []int) error {
	if pages == nil && desktop.SameFile(src, path) {
		return nil
	}
	part := path + ".part"
	var err error
	if pages != nil {
		err = pdf.WritePages(src, part, pages)
	} else {
		err = copyFile(src, part)
	}
	if err == nil {
		err = os.Rename(part, path)
	}
	if err != nil {
		os.Remove(part)
		return errors.New("Platen could not write the PDF file.")
	}
	return nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err = io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

func (a *App) printDialog(c *ui.Context) {
	s := a.printing
	t := a.tokens
	// A PDF file prints as it is, so its pages keep their size and layout.
	isPDF := s.job.Layout == nil
	if s.prepared && !s.failed {
		key := fmt.Sprint(s.set.paper, s.set.landscape, s.set.margins, s.set.scale)
		if isPDF {
			key = "pdf"
		}
		if key != s.layout {
			s.layout = key
			a.relayout(s)
		}
	}
	total := 0
	if s.preview != nil {
		total = s.preview.Count()
	}
	var pages []int
	invalid := false
	if s.set.custom {
		var ok bool
		pages, ok = selectedPages(s.set.pages, total)
		invalid = total > 0 && !ok
	}
	toPrinter := s.set.printer != ""
	canSubmit := !s.loading && s.err == "" && s.preview != nil && !invalid && !s.busy

	w, h := c.Size()
	narrow := w < 768
	ui.DialogBase(c.Key("print"), &s.open, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGB(16, 22, 22).Alpha(0.32)).Padding(24).
			Transition(ui.ElementTransition{Duration: 120e6, Enter: &ui.Motion{Opacity: 0}, Exit: &ui.Motion{Opacity: 0}})
		panel.Column().AlignItems(ui.Stretch).Width(960).MaxWidthPercent(100).Height(min(720, h-48)).Clip().
			Radius(theme.RadiusLG).Border(1, t.Line).Background(t.Surface).TextColor(t.Ink).Label("Print").
			Transition(ui.ElementTransition{Duration: 180e6, ExitDuration: 120e6, Enter: &ui.Motion{Opacity: 0, Scale: 0.98}, Exit: &ui.Motion{Opacity: 0, Scale: 0.98}})
		theme.Apply(panel, theme.ShadowDialog)

		ui.Row(c).Height(48).Shrink(0).AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(16).PaddingX(20).
			BorderWidth(0, 0, 1, 0).BorderColor(t.LineSoft).Children(func() {
			ui.Row(c).AlignItems(ui.Baseline).Gap(8).MinWidth(0).Shrink(1).Children(func() {
				ui.Text(c, "Print").FontSize(theme.TextMD).FontWeight(600).LineHeight(theme.LeadingSnug).Shrink(0)
				ui.Text(c, s.tab.name).FontSize(theme.TextSM).TextColor(t.InkMuted).SingleLine().MinWidth(0)
			})
			if kit.IconButton(c, kit.IconButtonOptions{Icon: icons.X, IconSize: 14, Small: true, Label: "Close", Shortcut: "Esc", Disabled: s.busy}).Clicked() {
				s.open = false
			}
		})

		body := ui.Row(c).Grow(1).Shrink(1).MinHeight(0).AlignItems(ui.Stretch)
		if narrow {
			body = ui.Column(c).Grow(1).Shrink(1).MinHeight(0).AlignItems(ui.Stretch)
		}
		body.Children(func() {
			if narrow {
				a.printSettings(c, s, isPDF, toPrinter, invalid, total, narrow, h)
			}
			ui.Box(c).Grow(1).Shrink(1).MinHeight(0).MinWidth(0).Background(t.Bed).Children(func() {
				if s.preview != nil {
					s.preview.View(c, func(page int) bool { return pages == nil || slices.Contains(pages, page) })
				}
				if s.loading {
					ui.Row(c).Absolute().Top(16).Left(0).Right(0).Justify(ui.Center).PassThrough().Children(func() {
						pill := ui.Row(c).AlignItems(ui.Center).Gap(8).Padding(4, 12).Radius(999).Border(1, t.LineSoft).
							Background(t.Surface).FontSize(theme.TextXS).TextColor(t.InkMuted)
						theme.Apply(pill, theme.ShadowXS)
						pill.Children(func() {
							spin := icons.IconStroke(c, icons.LoaderCircle, 12, 2)
							spin.Rotate(float32(c.Now().UnixMilli()%1000) / 1000 * 360)
							c.After(time.Second / 30)
							ui.Text(c, "Laying out pages")
						})
					})
				}
				if s.err != "" {
					ui.Row(c).Absolute().Top(64).Left(24).Right(24).Justify(ui.Center).Children(func() {
						ui.Text(c, s.err).FontSize(theme.TextSM).TextColor(t.InkMuted).TextAlign(ui.Center).MaxWidth(384)
					})
				}
			})
			if !narrow {
				a.printSettings(c, s, isPDF, toPrinter, invalid, total, narrow, h)
			}
		})

		ui.Row(c).Shrink(0).AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(16).Padding(12, 20).
			BorderWidth(1, 0, 0, 0).BorderColor(t.LineSoft).Children(func() {
			count := ""
			if total > 0 {
				n := total
				if pages != nil {
					n = len(pages)
				}
				count = "1 page"
				if n != 1 {
					count = fmt.Sprintf("%d pages", n)
				}
				if pages != nil {
					count += fmt.Sprintf(" of %d", total)
				}
			}
			ui.Text(c, count).FontSize(theme.TextSM).TextColor(t.InkMuted).FontFeatures("tnum")
			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				if kit.Button(c, kit.ButtonOptions{Label: "Cancel", Tone: kit.Ghost, Disabled: s.busy}).Clicked() {
					s.open = false
				}
				o := kit.ButtonOptions{Label: "Save", Tone: kit.Primary, Icon: icons.FileText, Disabled: !canSubmit}
				if toPrinter {
					o.Label, o.Icon = "Print", icons.Printer
				}
				if s.busy {
					o.Icon, o.Spin = icons.LoaderCircle, true
				}
				if kit.Button(c, o).Clicked() && canSubmit {
					a.submitPrint(s, pages)
				}
			})
		})
	})
	if !s.open {
		if s.busy {
			s.open = true
		} else {
			a.endPrint()
		}
	}
}

func (a *App) printSettings(c *ui.Context, s *printState, isPDF, toPrinter, invalid bool, total int, narrow bool, h float32) {
	t := a.tokens
	col := ui.Scroll(c.Key("print-settings")).Shrink(0).BorderColor(t.LineSoft)
	if narrow {
		col.MaxHeight((min(720, h-48)-100)*0.45).BorderWidth(0, 0, 1, 0)
	} else {
		col.Width(300).BorderWidth(0, 0, 0, 1)
	}
	col.Children(func() {
		// The settings rest while a print runs, so its PDF stays the one
		// that prints.
		ui.Column(c).AlignItems(ui.Stretch).Gap(16).Padding(20).Disabled(s.busy).Children(func() {
			printField(c, "Destination", func() {
				dest := []kit.Option{{Value: "", Label: "Save as PDF"}}
				for _, p := range s.printers {
					dest = append(dest, kit.Option{Value: p.Name, Label: p.Name})
				}
				kit.Select(c, &s.set.printer, []kit.OptionGroup{{Options: dest}})
				if !desktop.PrintsToPrinters {
					ui.Text(c, "Platen saves a PDF here. Print it from your PDF reader.").FontSize(theme.TextXS).TextColor(t.InkMuted)
				}
			})
			printField(c, "Pages", func() {
				r := 0
				if s.set.custom {
					r = 1
				}
				kit.Segmented(c, &r, rangeSegments)
				s.set.custom = r == 1
				if s.set.custom {
					placeholder := "1-3, 5"
					if total > 0 {
						placeholder = fmt.Sprintf("1-%d", total)
					}
					in := kit.Input(c, &s.set.pages, placeholder)
					if invalid {
						in.BorderColor(t.Danger)
					}
				}
				if invalid {
					ui.Text(c, "Use pages and ranges such as 1-3, 5.").FontSize(theme.TextXS).TextColor(t.Danger)
				}
			})
			if toPrinter {
				printField(c, "Copies", func() {
					in := kit.Input(c, &s.copiesText, "")
					if n, err := strconv.Atoi(strings.TrimSpace(s.copiesText)); err == nil {
						s.set.copies = max(1, min(99, n))
					}
					if in.Submitted() || in.FocusLeft() {
						s.copiesText = strconv.Itoa(s.set.copies)
					}
				})
			}
			if !isPDF || toPrinter {
				printField(c, "Paper size", func() { kit.Select(c, &s.set.paper, s.papers()) })
			}
			if isPDF {
				return
			}
			printField(c, "Layout", func() {
				l := 0
				if s.set.landscape {
					l = 1
				}
				kit.Segmented(c, &l, layoutSegments)
				s.set.landscape = l == 1
			})
			printField(c, "Margins", func() { kit.Select(c, &s.set.margins, marginOptions) })
			printField(c, "Scale", func() {
				ui.Box(c).Row().Children(func() {
					in := kit.Input(c, &s.scaleText, "").Padding(0, 28, 0, 8)
					if in.Submitted() || in.FocusLeft() {
						n, err := strconv.Atoi(strings.TrimSpace(s.scaleText))
						if err != nil {
							n = 100
						}
						s.set.scale = max(10, min(200, n))
						s.scaleText = strconv.Itoa(s.set.scale)
					}
					ui.Row(c).Absolute().Top(0).Bottom(0).Right(10).AlignItems(ui.Center).PassThrough().Children(func() {
						ui.Text(c, "%").FontSize(theme.TextSM).TextColor(t.InkMuted)
					})
				})
			})
		})
	})
}

func printField(c *ui.Context, label string, body func()) {
	ui.Column(c.Key(label)).AlignItems(ui.Stretch).Gap(6).Children(func() {
		ui.Text(c, label).FontSize(theme.TextXS).FontWeight(500).TextColor(theme.T().InkMuted)
		body()
	})
}
