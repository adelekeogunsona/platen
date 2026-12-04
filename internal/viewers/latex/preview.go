package latex

import (
	"log"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"platen/internal/prefs"
	"platen/internal/ui/theme"
	"platen/internal/viewers/pdf"
	"platen/internal/viewers/view"
	"platen/internal/web"
)

// Preview is Platen's own rendering of a LaTeX source, for a system with
// no TeX: web/tex.ts draws it, with temml for math, in a web view that
// starts when the preview first shows.
type Preview struct {
	v    *Viewer
	page *web.Page
	err  string

	// rendered is one more than the buffer version on screen, 0 for none;
	// seen is the version the last frame saw, since seenAt.
	rendered, seen uint64
	seenAt         time.Time
	rendering      bool
	zoom           float64

	figures map[string]figure

	mu      sync.Mutex
	want    [2]float64 // top line and end, which sync scrolls to
	sent    [2]float64
	syncing bool
}

// figure is the URL a figure is served at, for the file's modification
// time.
type figure struct {
	mod time.Time
	url string
}

// pageFiles is what tex.ts reads for a render.
type pageFiles struct {
	Dir      string            `json:"dir"`
	Files    map[string]string `json:"files"`
	Bibs     []string          `json:"bibs"`
	Listings map[string]string `json:"listings"`
	Images   map[string]string `json:"images"`
	Missing  []string          `json:"missing"`
}

func newPreview(v *Viewer) *Preview {
	return &Preview{v: v, figures: map[string]figure{}, sent: [2]float64{-1, -1}}
}

// splitDelay is the pause in typing that renders the side preview.
const splitDelay = 150 * time.Millisecond

func (p *Preview) view(c *ui.Context) {
	t := theme.T()
	if p.err != "" {
		ui.Column(c).Fill().Center().Padding(24).Background(t.Paper).Children(func() {
			ui.Text(c, p.err).FontSize(theme.TextSM).TextColor(t.InkMuted).TextAlign(ui.Center).MaxWidth(384)
		})
		return
	}
	if p.page == nil && !p.start() {
		return
	}
	host := p.v.doc.Host
	p.page.Theme(host.View().Palette, t)
	if z := p.v.ed.Scale(); z != p.zoom {
		p.zoom = z
		go p.page.Invoke("zoom", z)
	}
	p.schedule(c)
	split := host.View().TeXSplit && p.v.mode() == "source"
	if split {
		p.follow()
	}
	// Beside the source, the editor keeps the keyboard.
	p.page.Show(c, !split).Fill()
}

func (p *Preview) start() bool {
	page, err := web.Open(p.v.doc.Host.Window(), "tex", theme.T().Paper)
	if err != nil {
		log.Printf("platen: TeX preview: %v", err)
		p.err = "Platen could not start the preview."
		return false
	}
	page.OnLink = p.v.doc.Host.OpenExternal
	page.OnMessage = p.message
	p.page = page
	return true
}

func (p *Preview) message(m web.Message) {
	switch m.Kind {
	case "locate":
		p.v.goToLine(m.Line - 1)
	case "copy":
		mygo.Clipboard.WriteText(m.Text)
		p.v.doc.Host.Toast("Copied code")
	}
}

// schedule renders the text once it changed, after a short pause in
// typing while the preview shows beside the source.
func (p *Preview) schedule(c *ui.Context) {
	ver := p.v.ed.St.Buffer.Version() + 1
	if ver != p.seen {
		p.seen, p.seenAt = ver, c.Now()
	}
	if ver == p.rendered || p.rendering {
		return
	}
	if p.v.mode() == "source" {
		if wait := splitDelay - c.Now().Sub(p.seenAt); wait > 0 {
			c.After(wait)
			return
		}
	}
	p.rendering = true
	src, dir, page := p.v.ed.St.Buffer.String(), p.v.dir(), p.page
	go func() {
		_, err := page.Invoke("render", src, p.gather(page, true, src, dir))
		p.v.doc.Host.Window().Update(func() {
			p.rendering = false
			p.rendered = ver
			if err != nil {
				log.Printf("platen: TeX preview: %v", err)
			}
		})
	}()
}

var mintedFiles = regexp.MustCompile(`\\inputminted\s*(?:\[[^\]]*\])?\s*\{[^}]*\}\s*\{([^}]+)\}`)

// previewExtensions are those the preview tries, in order, for a figure
// named without one.
var previewExtensions = []string{"", ".pdf", ".png", ".jpg", ".jpeg", ".svg", ".webp", ".gif"}

// gather reads what src, in dir, names on disk for page. keep is true for
// the preview's own page, which keeps the URLs of figures that stay as
// they are.
func (p *Preview) gather(page *web.Page, keep bool, src, dir string) pageFiles {
	out := pageFiles{Dir: dir, Files: map[string]string{}, Listings: map[string]string{}, Images: map[string]string{}, Bibs: []string{}, Missing: []string{}}
	proj := loadProject(src, dir)
	if dir == "" {
		return out
	}
	out.Files = proj.files
	for path := range proj.missing {
		out.Missing = append(out.Missing, path)
	}
	all := strings.Join(proj.texts(blankComments(src)), "\n")
	for _, m := range bibFiles.FindAllStringSubmatch(all, -1) {
		for name := range strings.SplitSeq(m[1], ",") {
			if name = strings.TrimSpace(name); name == "" {
				continue
			}
			if !strings.HasSuffix(name, ".bib") {
				name += ".bib"
			}
			if data, err := os.ReadFile(resolve(dir, name)); err == nil {
				out.Bibs = append(out.Bibs, string(data))
			}
		}
	}
	listings := append(listingFiles.FindAllStringSubmatch(all, -1), mintedFiles.FindAllStringSubmatch(all, -1)...)
	for _, m := range listings {
		path := resolve(dir, m[1])
		if data, err := os.ReadFile(path); err == nil {
			out.Listings[path] = string(data)
		}
	}
	folders := []string{dir}
	if m := graphicsPath.FindStringSubmatch(all); m != nil {
		for _, g := range pathGroup.FindAllStringSubmatch(m[1], -1) {
			folders = append(folders, resolve(dir, g[1]))
		}
	}
	for _, m := range graphicFiles.FindAllStringSubmatch(all, -1) {
		name := strings.TrimSpace(m[1])
		if _, ok := out.Images[name]; ok {
			continue
		}
		if u := p.figureURL(page, keep, folders, name); u != "" {
			out.Images[name] = u
		}
	}
	return out
}

// figureURL serves the file a figure names to page, a PDF's first page
// drawn as PNG, and returns its URL, or "" when no file matches.
func (p *Preview) figureURL(page *web.Page, keep bool, folders []string, name string) string {
	exts := previewExtensions
	if filepath.Ext(name) != "" {
		exts = []string{""}
	}
	for _, folder := range folders {
		for _, ext := range exts {
			path := resolve(folder, name+ext)
			info, err := os.Stat(path)
			if err != nil || info.IsDir() {
				continue
			}
			p.mu.Lock()
			f, ok := p.figures[path]
			p.mu.Unlock()
			if keep && ok {
				if f.mod.Equal(info.ModTime()) {
					return f.url
				}
				web.Drop([]string{f.url})
			}
			var u string
			if strings.EqualFold(filepath.Ext(path), ".pdf") {
				data, err := pdf.FigurePNG(path)
				if err != nil {
					return ""
				}
				u = page.ServeBytes(data, filepath.Base(path)+".png")
			} else {
				u = page.Serve(path)
			}
			if keep {
				p.mu.Lock()
				p.figures[path] = figure{info.ModTime(), u}
				p.mu.Unlock()
			}
			return u
		}
	}
	return ""
}

// follow scrolls the side preview with the editor.
func (p *Preview) follow() {
	st := p.v.ed.St
	y := st.ScrollY()
	n := st.Buffer.LineCount()
	end := 0.0
	if total := st.LineTop(n); y > 0 && y >= total-st.ViewportHeight()-1 {
		end = 1
	}
	lo, hi := 0, n-1
	for lo < hi {
		mid := (lo + hi + 1) / 2
		if st.LineTop(mid) <= y {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	top, next := st.LineTop(lo), st.LineTop(lo+1)
	line := float64(lo)
	if next > top {
		line += math.Min(1, (y-top)/(next-top))
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.want = [2]float64{line, end}
	if p.syncing || p.want == p.sent {
		return
	}
	p.syncing = true
	page := p.page
	go func() {
		for {
			p.mu.Lock()
			want := p.want
			if want == p.sent {
				p.syncing = false
				p.mu.Unlock()
				return
			}
			p.sent = want
			p.mu.Unlock()
			page.Invoke("sync", want[0], want[1] == 1)
		}
	}()
}

// reveal scrolls the preview to the block of a source line, from 0.
func (p *Preview) reveal(line int) {
	if p.v.mode() == "source" && !p.v.doc.Host.View().TeXSplit {
		p.v.doc.Host.SetView(func(v *prefs.ViewPrefs) { v.TeXSplit = true })
	}
	if p.page != nil {
		go p.page.Invoke("reveal", line+1)
	}
}

// printJob prints the rendering of the text as it is, in a page of its
// own.
func (p *Preview) printJob() *view.PrintJob {
	src, dir, win := p.v.ed.St.Buffer.String(), p.v.dir(), p.v.doc.Host.Window()
	palette := p.v.doc.Host.View().Palette
	return &view.PrintJob{Layout: func(scale int, opts mygo.PDFOptions) ([]byte, error) {
		page, err := web.Open(win, "tex", ui.RGB(255, 255, 255))
		if err != nil {
			return nil, err
		}
		defer page.Close()
		page.Theme(palette, web.Light(palette))
		if _, err := page.Invoke("render", src, p.gather(page, false, src, dir)); err != nil {
			return nil, err
		}
		return page.PrintToPDF(scale, opts)
	}}
}

func (p *Preview) close() {
	if p.page != nil {
		p.page.Close()
		p.page = nil
	}
}
