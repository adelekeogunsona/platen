package text

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"

	"platen/internal/files"
	"platen/internal/prefs"
	"platen/internal/ui/kit"
	"platen/internal/ui/theme"
	"platen/internal/viewers/code"
	"platen/internal/viewers/view"
)

const (
	// pageLines is the count of lines between two offsets of the index.
	pageLines = 1024
	// maxPages is the count of pages of lines kept in memory.
	maxPages = 48
	// maxLineBytes cuts the lines shown: a line of megabytes, as minified
	// JSON, would lay out as one huge text.
	maxLineBytes = 4096
	scanBlock    = 1 << 20
	// showEvery is how much the index reads between two updates of the
	// line count.
	showEvery = 32 << 20
)

type textPage struct {
	lines []string
	used  uint64
}

// Large shows a large file read-only in a list of its lines. A goroutine
// indexes where every 1024th line starts. The pages of lines in view, and
// one on each side, load on goroutines, and the list keeps the last few.
// Find searches the file in Go.
type Large struct {
	doc      view.Doc
	language string
	f        *os.File
	size     int64
	list     ui.ListState

	mu      sync.Mutex
	offsets []int64 // offsets[p] is where line p*pageLines starts
	lines   int     // lines indexed so far
	done    bool
	err     error

	// pages and loading are the pages read and reading, which only the
	// main thread touches. gen counts the reloads, so a page read before
	// one is dropped.
	pages   map[int]*textPage
	loading map[int]bool
	gen     int
	clock   uint64
	stop    chan struct{}
	// held is the line count before a reload, which the list keeps while
	// the index counts the lines again, so its place stays.
	held int

	zoom   float64
	cursor int // the line clicked last

	findOpen  bool
	findFocus bool
	query     string
	searched  string
	results   files.SearchResult
	match     int
	cancel    context.CancelFunc
}

// OpenLarge opens the line list of a large text file. language names the
// file in the status bar.
func OpenLarge(doc view.Doc, language string) (*Large, error) {
	f, err := os.Open(doc.Info.Path)
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, err
	}
	v := &Large{
		doc: doc, language: language, f: f, size: info.Size(),
		offsets: []int64{0}, pages: map[int]*textPage{}, loading: map[int]bool{}, stop: make(chan struct{}),
		zoom: doc.Host.View().TextZoom, match: -1,
	}
	go v.index(f, v.stop)
	return v, nil
}

// Reload opens the file again after it changed on disk, at the same place
// in the list.
func (v *Large) Reload(info files.FileInfo) {
	f, err := os.Open(info.Path)
	if err != nil {
		v.doc.Host.Toast(err.Error())
		return
	}
	stat, err := f.Stat()
	if err != nil {
		f.Close()
		v.doc.Host.Toast(err.Error())
		return
	}
	close(v.stop)
	v.f.Close()
	v.mu.Lock()
	v.held = max(v.held, v.lines)
	v.offsets, v.lines, v.done, v.err = []int64{0}, 0, false, nil
	v.mu.Unlock()
	v.doc.Info = info
	v.f, v.size, v.stop = f, stat.Size(), make(chan struct{})
	v.gen++
	clear(v.pages)
	clear(v.loading)
	// The matches of the find bar come from the file as it was.
	v.searched = ""
	go v.index(f, v.stop)
}

// index counts the lines of the file and records an offset every
// pageLines lines, showing the lines counted so far every 32 MB.
func (v *Large) index(f *os.File, stop chan struct{}) {
	buf := make([]byte, scanBlock)
	lines, since := 0, int64(0)
	var offsets []int64
	var pos int64
	for {
		select {
		case <-stop:
			return
		default:
		}
		n, err := f.ReadAt(buf, pos)
		block := buf[:n]
		for at := 0; ; {
			i := bytes.IndexByte(block[at:], '\n')
			if i < 0 {
				break
			}
			at += i + 1
			lines++
			if lines%pageLines == 0 {
				offsets = append(offsets, pos+int64(at))
			}
		}
		pos += int64(n)
		since += int64(n)
		end := err != nil || n == 0
		if end || since >= showEvery {
			since = 0
			total := lines
			if end && pos > 0 && lastByte(f, pos) != '\n' {
				total++ // a last line with no line break
			}
			v.mu.Lock()
			select {
			case <-stop:
				// A reload replaced the file this index reads.
				v.mu.Unlock()
				return
			default:
			}
			v.offsets = append(v.offsets, offsets...)
			v.lines, v.done = total, end
			if end {
				v.held = 0
			}
			if end && err != nil && !errors.Is(err, io.EOF) {
				v.err = err
			}
			v.mu.Unlock()
			offsets = offsets[:0]
			v.doc.Host.Window().Invalidate()
		}
		if end {
			return
		}
	}
}

func lastByte(f *os.File, size int64) byte {
	b := []byte{0}
	if _, err := f.ReadAt(b, size-1); err != nil {
		return 0
	}
	return b[0]
}

// page returns the lines of page p, or nil while they load. It loads page
// p, and the pages on each side of it, once the index knows where they
// end.
func (v *Large) page(p int) *textPage {
	v.clock++
	pg := v.pages[p]
	if pg != nil {
		pg.used = v.clock
	}
	for _, k := range []int{p, p + 1, p - 1} {
		v.load(k)
	}
	return pg
}

// load reads page p on a goroutine, unless it is read, reading, or past
// the lines indexed so far.
func (v *Large) load(p int) {
	if p < 0 || v.pages[p] != nil || v.loading[p] {
		return
	}
	v.mu.Lock()
	if p >= len(v.offsets) || p+1 >= len(v.offsets) && !v.done {
		v.mu.Unlock()
		return
	}
	start, end := v.offsets[p], v.size
	if p+1 < len(v.offsets) {
		end = v.offsets[p+1]
	}
	v.mu.Unlock()
	v.loading[p] = true
	f, gen := v.f, v.gen
	go func() {
		lines, err := readLines(io.NewSectionReader(f, start, end-start))
		v.doc.Host.Window().Update(func() {
			if gen != v.gen {
				return
			}
			delete(v.loading, p)
			if err != nil {
				return
			}
			v.keep(p, &textPage{lines: lines, used: v.clock})
		})
	}()
}

// keep stores a page read, letting the page used longest ago go.
func (v *Large) keep(p int, pg *textPage) {
	if len(v.pages) >= maxPages {
		oldest, used := -1, ^uint64(0)
		for k, kept := range v.pages {
			if kept.used < used {
				oldest, used = k, kept.used
			}
		}
		delete(v.pages, oldest)
	}
	v.pages[p] = pg
}

// readLines reads the lines of r, each cut to maxLineBytes, so a line of
// megabytes costs no more memory than a short one.
func readLines(r io.Reader) ([]string, error) {
	br := bufio.NewReaderSize(r, 64<<10)
	lines := make([]string, 0, pageLines)
	head := make([]byte, 0, maxLineBytes+1)
	for {
		head = head[:0]
		ended, eof := false, false
		for !ended {
			chunk, err := br.ReadSlice('\n')
			if n := min(len(chunk), cap(head)-len(head)); n > 0 {
				head = append(head, chunk[:n]...)
			}
			switch {
			case err == nil:
				ended = true
			case errors.Is(err, bufio.ErrBufferFull):
			case errors.Is(err, io.EOF):
				ended, eof = true, true
			default:
				return nil, err
			}
		}
		if eof && len(head) == 0 {
			return lines, nil
		}
		lines = append(lines, shownLine(head))
		if eof {
			return lines, nil
		}
	}
}

// shownLine decodes the start of a line as the list shows it: up to
// maxLineBytes, cut at a whole character, with tabs as four spaces.
func shownLine(b []byte) string {
	b = bytes.TrimSuffix(b, []byte{'\n'})
	b = bytes.TrimSuffix(b, []byte{'\r'})
	more := ""
	if len(b) > maxLineBytes {
		cut := maxLineBytes
		for cut > 0 && !utf8.RuneStart(b[cut]) {
			cut--
		}
		b, more = b[:cut], " …"
	}
	text, _ := view.DecodeText(b)
	return strings.ReplaceAll(text, "\t", "    ") + more
}

func (v *Large) line(i int) string {
	if pg := v.page(i / pageLines); pg != nil && i%pageLines < len(pg.lines) {
		return pg.lines[i%pageLines]
	}
	return ""
}

func (v *Large) Toolbar(c *ui.Context) {
	wrap := v.doc.Host.View().WrapText
	if code.Toolbar(c, code.ToolbarOptions{
		ReadOnly: true, Scale: v.zoom, Zoom: v.Zoom, Wrap: &wrap, FindOpen: v.findOpen, ToggleFind: v.toggleFind,
	}) {
		v.doc.Host.SetView(func(p *prefs.ViewPrefs) { p.WrapText = wrap })
	}
}

func (v *Large) toggleFind() {
	if v.findOpen {
		v.closeFind()
		return
	}
	v.Find()
}

func (v *Large) closeFind() {
	v.findOpen = false
	if v.cancel != nil {
		v.cancel()
	}
}

// Find opens the find bar with the query focused.
func (v *Large) Find() { v.findOpen, v.findFocus = true, true }

// Zoom steps the text size in (1) or out (-1), or back to 100% (0).
func (v *Large) Zoom(step int) {
	if step == 0 {
		v.zoom = 1
		return
	}
	v.zoom = kit.StepZoom(v.zoom, step, kit.TextZoomSteps)
}

// search runs the query in Go as it changes, canceling the search before.
func (v *Large) search() {
	if v.query == v.searched {
		return
	}
	v.searched = v.query
	if v.cancel != nil {
		v.cancel()
	}
	v.results, v.match = files.SearchResult{}, -1
	if v.query == "" {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	v.cancel = cancel
	query, path := v.query, v.doc.Info.Path
	go func() {
		res, err := v.doc.Host.Files().Search(ctx, path, query, false)
		if err != nil {
			return
		}
		v.doc.Host.Window().Update(func() {
			if v.searched != query {
				return
			}
			v.results = res
			v.step(1)
		})
	}()
}

func (v *Large) step(dir int) {
	n := len(v.results.Matches)
	if n == 0 {
		return
	}
	v.match = (v.match + dir + n) % n
	v.cursor = v.results.Matches[v.match].Line - 1
	v.list.ScrollTo(v.cursor, ui.Center)
}

func (v *Large) Content(c *ui.Context) {
	t := theme.T()
	v.mu.Lock()
	lines := max(v.lines, v.held)
	v.mu.Unlock()
	wrap := v.doc.Host.View().WrapText
	size := float32(theme.TextBase * v.zoom)
	rowH := size * 1.5
	digits := len(fmt.Sprint(max(lines, 1000)))
	gutter := float32(digits)*size*0.6 + 28
	switch {
	case c.Shortcut(ui.Cmd, ui.KeyHome):
		v.list.ScrollTo(0, ui.Start)
	case c.Shortcut(ui.Cmd, ui.KeyEnd):
		v.list.ScrollToEnd()
	}
	current := -1
	if v.findOpen && v.match >= 0 {
		current = v.results.Matches[v.match].Line - 1
	}
	ui.Box(c).Grow(1).MinHeight(0).Background(t.Paper).Children(func() {
		ui.List(c, &v.list, lines, func(i int) {
			row := ui.Row(c.Key(i)).MinHeight(rowH).AlignItems(ui.Start).Font(t.Mono).FontSize(size).LineHeight(1.5)
			switch {
			case i == current:
				row.Background(t.Accent.Alpha(0.16))
			case i == v.cursor:
				row.Background(t.Ink.Alpha(0.04))
			}
			if row.Clicked() {
				v.cursor = i
			}
			row.Children(func() {
				num := ui.Text(c, fmt.Sprint(i+1)).Width(gutter).Padding(0, 12, 0, 16).TextAlign(ui.End).Shrink(0).
					FontFeatures("tnum").TextColor(t.InkFaint)
				if i == v.cursor {
					num.TextColor(t.Ink).FontWeight(500)
				}
				text := ui.Text(c, v.line(i)).Padding(0, 24, 0, 8).Shrink(1).MinWidth(0).TextColor(t.Ink).Selectable()
				if !wrap {
					text.SingleLine()
				}
			})
		}).Fill().Clip()
		if v.findOpen {
			v.findBar(c)
		}
	})
	v.doc.Host.Ready()
}

func (v *Large) findBar(c *ui.Context) {
	bar := ui.Box(c.Key("find")).Absolute()
	if c.Shortcut(0, ui.KeyEscape) {
		v.closeFind()
		return
	}
	count := ""
	if v.query != "" && v.searched == v.query && v.results.Matches != nil {
		count = code.MatchCount(v.query, v.results.Total, v.match)
	}
	code.FindBar(c, bar, &v.query, count, func(in ui.Element) ui.Element {
		if v.findFocus {
			v.findFocus = false
			in.Focus()
		}
		if in.Submitted() {
			if c.Modifiers()&ui.Shift != 0 {
				v.step(-1)
			} else {
				v.step(1)
			}
		}
		return in
	}, func() { v.step(-1) }, func() { v.step(1) }, v.closeFind)
	v.search()
}

func (v *Large) Status() view.Status {
	v.mu.Lock()
	lines, done, err := v.lines, v.done, v.err
	v.mu.Unlock()
	progress := view.GroupDigits(lines) + " lines"
	switch {
	case lines == 1 && done && err == nil:
		progress = "1 line"
	case err != nil:
		progress = "Platen stopped reading this file: " + err.Error()
	case !done:
		progress = "Counting lines… " + view.GroupDigits(lines)
	}
	matches := ""
	if v.findOpen && v.query != "" && v.results.Matches != nil {
		matches = view.GroupDigits(v.results.Total) + " matches"
		if v.results.Total == 1 {
			matches = "1 match"
		}
	}
	return view.Status{
		Start: []string{v.language, "UTF-8", "Read-only"},
		End:   []string{fmt.Sprintf("Ln %s, Col 1", view.GroupDigits(v.cursor+1)), matches, view.FormatBytes(v.size), progress},
	}
}

func (v *Large) Close() {
	if v.cancel != nil {
		v.cancel()
	}
	close(v.stop)
	v.f.Close()
}
