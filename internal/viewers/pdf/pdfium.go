package pdf

import (
	"errors"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"unicode"
	"unicode/utf16"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/egoist/mygo"
)

// PDFium, loaded at run time from the library that `mygo build` ships
// among the app's resources, as mygo-plugin.json names it. PDFium is
// unsafe to use from two threads at once: mu serializes every call.
//
// C's unsigned long is 32 bits on Windows and 64 bits elsewhere; the
// functions take and give it as uint32, as no count here reaches 4 GB.
var pdfium struct {
	once sync.Once
	err  error

	initLibrary       func()
	loadDocument      func(path, password string) uintptr
	closeDocument     func(doc uintptr)
	getPageCount      func(doc uintptr) int32
	getPageSize       func(doc uintptr, index int32, size *sizeF) int32
	loadPage          func(doc uintptr, index int32) uintptr
	closePage         func(page uintptr)
	pageToDevice      func(page uintptr, x, y, w, h, rotate int32, px, py float64, dx, dy *int32) int32
	bitmapCreateEx    func(w, h, format int32, scan unsafe.Pointer, stride int32) uintptr
	bitmapFillRect    func(bmp uintptr, x, y, w, h int32, color uint32) int32
	bitmapDestroy     func(bmp uintptr)
	renderPageBitmap  func(bmp, page uintptr, x, y, w, h, rotate, flags int32)
	textLoadPage      func(page uintptr) uintptr
	textClosePage     func(text uintptr)
	textCountChars    func(text uintptr) int32
	textGetUnicode    func(text uintptr, index int32) uint32
	textGetLooseBox   func(text uintptr, index int32, rect *rectF) int32
	textFindStart     func(text uintptr, what *uint16, flags uint32, start int32) uintptr
	textFindNext      func(find uintptr) int32
	textFindClose     func(find uintptr)
	textResultIndex   func(find uintptr) int32
	textResultCount   func(find uintptr) int32
	textCountRects    func(text uintptr, start, count int32) int32
	textGetRect       func(text uintptr, index int32, left, top, right, bottom *float64) int32
	linkEnumerate     func(page uintptr, pos *int32, link *uintptr) int32
	linkGetAnnotRect  func(link uintptr, rect *rectF) int32
	linkGetDest       func(doc, link uintptr) uintptr
	linkGetAction     func(link uintptr) uintptr
	actionGetType     func(action uintptr) uint32
	actionGetDest     func(doc, action uintptr) uintptr
	actionGetURIPath  func(doc, action uintptr, buf unsafe.Pointer, size uint32) uint32
	destGetPageIndex  func(doc, dest uintptr) int32
	destGetLocation   func(dest uintptr, hasX, hasY, hasZoom *int32, x, y, zoom *float32) int32
	bookmarkFirst     func(doc, parent uintptr) uintptr
	bookmarkNext      func(doc, bookmark uintptr) uintptr
	bookmarkGetTitle  func(bookmark uintptr, buf unsafe.Pointer, size uint32) uint32
	bookmarkGetDest   func(doc, bookmark uintptr) uintptr
	bookmarkGetAction func(bookmark uintptr) uintptr
	createDocument    func() uintptr
	importPages       func(dst, src uintptr, pages *int32, n uint32, at int32) int32
	saveAsCopy        func(doc uintptr, w *fileWrite, flags uint32) int32
}

// The C structs Platen passes to PDFium, as fpdfview.h lays them out.
type (
	sizeF struct{ w, h float32 }
	rectF struct{ left, top, right, bottom float32 }
	// fileWrite is FPDF_FILEWRITE: its version and the function that
	// writes each block of a saved document.
	fileWrite struct {
		version    int32
		writeBlock uintptr
	}
)

const (
	bitmapBGRA = 4

	renderAnnotations  = 0x01
	renderReverseBytes = 0x10 // RGBA in memory, as image.RGBA holds it

	actionGoTo = 1
	actionURI  = 3

	saveNoIncremental = 2
)

// mu serializes every call into PDFium.
var mu sync.Mutex

func loadPDFium() error {
	pdfium.once.Do(func() {
		lib, err := openPDFium()
		if err != nil {
			pdfium.err = fmt.Errorf("Platen could not load PDFium to show PDF files: %w", err)
			return
		}
		for name, fn := range map[string]any{
			"FPDF_InitLibrary":            &pdfium.initLibrary,
			"FPDF_LoadDocument":           &pdfium.loadDocument,
			"FPDF_CloseDocument":          &pdfium.closeDocument,
			"FPDF_GetPageCount":           &pdfium.getPageCount,
			"FPDF_GetPageSizeByIndexF":    &pdfium.getPageSize,
			"FPDF_LoadPage":               &pdfium.loadPage,
			"FPDF_ClosePage":              &pdfium.closePage,
			"FPDF_PageToDevice":           &pdfium.pageToDevice,
			"FPDFBitmap_CreateEx":         &pdfium.bitmapCreateEx,
			"FPDFBitmap_FillRect":         &pdfium.bitmapFillRect,
			"FPDFBitmap_Destroy":          &pdfium.bitmapDestroy,
			"FPDF_RenderPageBitmap":       &pdfium.renderPageBitmap,
			"FPDFText_LoadPage":           &pdfium.textLoadPage,
			"FPDFText_ClosePage":          &pdfium.textClosePage,
			"FPDFText_CountChars":         &pdfium.textCountChars,
			"FPDFText_GetUnicode":         &pdfium.textGetUnicode,
			"FPDFText_GetLooseCharBox":    &pdfium.textGetLooseBox,
			"FPDFText_FindStart":          &pdfium.textFindStart,
			"FPDFText_FindNext":           &pdfium.textFindNext,
			"FPDFText_FindClose":          &pdfium.textFindClose,
			"FPDFText_GetSchResultIndex":  &pdfium.textResultIndex,
			"FPDFText_GetSchCount":        &pdfium.textResultCount,
			"FPDFText_CountRects":         &pdfium.textCountRects,
			"FPDFText_GetRect":            &pdfium.textGetRect,
			"FPDFLink_Enumerate":          &pdfium.linkEnumerate,
			"FPDFLink_GetAnnotRect":       &pdfium.linkGetAnnotRect,
			"FPDFLink_GetDest":            &pdfium.linkGetDest,
			"FPDFLink_GetAction":          &pdfium.linkGetAction,
			"FPDFAction_GetType":          &pdfium.actionGetType,
			"FPDFAction_GetDest":          &pdfium.actionGetDest,
			"FPDFAction_GetURIPath":       &pdfium.actionGetURIPath,
			"FPDFDest_GetDestPageIndex":   &pdfium.destGetPageIndex,
			"FPDFDest_GetLocationInPage":  &pdfium.destGetLocation,
			"FPDFBookmark_GetFirstChild":  &pdfium.bookmarkFirst,
			"FPDFBookmark_GetNextSibling": &pdfium.bookmarkNext,
			"FPDFBookmark_GetTitle":       &pdfium.bookmarkGetTitle,
			"FPDFBookmark_GetDest":        &pdfium.bookmarkGetDest,
			"FPDFBookmark_GetAction":      &pdfium.bookmarkGetAction,
			"FPDF_CreateNewDocument":      &pdfium.createDocument,
			"FPDF_ImportPagesByIndex":     &pdfium.importPages,
			"FPDF_SaveAsCopy":             &pdfium.saveAsCopy,
		} {
			purego.RegisterLibFunc(fn, lib, name)
		}
		pdfium.initLibrary()
	})
	return pdfium.err
}

// libraryPath is PDFium among the app's resources.
func libraryPath() (string, error) {
	dir, err := mygo.App.Path(mygo.PathResources)
	if err != nil {
		return "", err
	}
	name := "libpdfium.so"
	switch runtime.GOOS {
	case "darwin":
		name = "libpdfium.dylib"
	case "windows":
		name = "pdfium.dll"
	}
	return filepath.Join(dir, name), nil
}

// document is an open PDF. One goroutine at a time calls its methods.
type document struct {
	handle uintptr
	// sizes are the page sizes in points, as the pages show.
	sizes [][2]float64
}

func openDocument(path string) (*document, error) {
	if err := loadPDFium(); err != nil {
		return nil, err
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	mu.Lock()
	defer mu.Unlock()
	doc := pdfium.loadDocument(abs, "")
	if doc == 0 {
		return nil, errors.New("This PDF is damaged or protected with a password.")
	}
	n := int(pdfium.getPageCount(doc))
	d := &document{handle: doc, sizes: make([][2]float64, n)}
	for i := range n {
		var s sizeF
		pdfium.getPageSize(doc, int32(i), &s)
		d.sizes[i] = [2]float64{float64(s.w), float64(s.h)}
	}
	return d, nil
}

// render draws page i at scale pixels per point on white, as RGBA.
func (d *document) render(i int, scale float64) *image.RGBA {
	mu.Lock()
	defer mu.Unlock()
	w := max(1, int(d.sizes[i][0]*scale+0.5))
	h := max(1, int(d.sizes[i][1]*scale+0.5))
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	page := pdfium.loadPage(d.handle, int32(i))
	if page == 0 {
		return img
	}
	bmp := pdfium.bitmapCreateEx(int32(w), int32(h), bitmapBGRA, unsafe.Pointer(unsafe.SliceData(img.Pix)), int32(img.Stride))
	pdfium.bitmapFillRect(bmp, 0, 0, int32(w), int32(h), 0xffffffff)
	pdfium.renderPageBitmap(bmp, page, 0, 0, int32(w), int32(h), 0, renderAnnotations|renderReverseBytes)
	pdfium.bitmapDestroy(bmp)
	pdfium.closePage(page)
	runtime.KeepAlive(img)
	return img
}

// pageSpace turns points of page i's own space, from its bottom left and
// before its rotation, into points from the top left of the page as it
// shows.
type pageSpace struct {
	page uintptr
	w, h float64
}

// devicePoints is the device's size in units per point: PageToDevice
// gives whole units.
const devicePoints = 64

func (s pageSpace) point(x, y float64) (float64, float64) {
	var dx, dy int32
	pdfium.pageToDevice(s.page, 0, 0, int32(s.w*devicePoints), int32(s.h*devicePoints), 0, x, y, &dx, &dy)
	return float64(dx) / devicePoints, float64(dy) / devicePoints
}

// box turns a rectangle of page space into a box from the top left.
func (s pageSpace) box(left, top, right, bottom float64) box {
	x1, y1 := s.point(left, top)
	x2, y2 := s.point(right, bottom)
	return box{min(x1, x2), min(y1, y2), max(x1, x2), max(y1, y2)}
}

// box is a rectangle in points from the page's top left.
type box struct{ x1, y1, x2, y2 float64 }

// Target is where a link or an outline entry goes: a page and the top of
// the view on it in points from the page's top, or a web address.
type Target struct {
	Page int // from 0, -1 for none
	Top  float64
	URI  string
}

// target resolves a destination or, when there is none, an action.
func (d *document) target(dest, action uintptr) Target {
	if dest == 0 && action != 0 {
		switch pdfium.actionGetType(action) {
		case actionURI:
			n := pdfium.actionGetURIPath(d.handle, action, nil, 0)
			if n <= 1 {
				break
			}
			buf := make([]byte, n)
			pdfium.actionGetURIPath(d.handle, action, unsafe.Pointer(&buf[0]), n)
			return Target{Page: -1, URI: string(buf[:n-1])}
		case actionGoTo:
			dest = pdfium.actionGetDest(d.handle, action)
		}
	}
	if dest == 0 {
		return Target{Page: -1}
	}
	page := int(pdfium.destGetPageIndex(d.handle, dest))
	if page < 0 || page >= len(d.sizes) {
		return Target{Page: -1}
	}
	var hasX, hasY, hasZoom int32
	var x, y, zoom float32
	top := 0.0
	if pdfium.destGetLocation(dest, &hasX, &hasY, &hasZoom, &x, &y, &zoom) != 0 && hasY != 0 {
		top = max(0, d.sizes[page][1]-float64(y))
	}
	return Target{Page: page, Top: top}
}

// Entry is one heading of the document's outline.
type Entry struct {
	Title  string
	Depth  int
	Target Target
}

// outline flattens the document's outline in reading order.
func (d *document) outline() []Entry {
	mu.Lock()
	defer mu.Unlock()
	var out []Entry
	// seen stops an outline whose entries loop.
	seen := map[uintptr]bool{}
	var walk func(parent uintptr, depth int)
	walk = func(parent uintptr, depth int) {
		for bm := pdfium.bookmarkFirst(d.handle, parent); bm != 0 && !seen[bm]; bm = pdfium.bookmarkNext(d.handle, bm) {
			seen[bm] = true
			title := utf16String(func(buf unsafe.Pointer, n uint32) uint32 { return pdfium.bookmarkGetTitle(bm, buf, n) })
			out = append(out, Entry{Title: title, Depth: depth, Target: d.target(pdfium.bookmarkGetDest(d.handle, bm), pdfium.bookmarkGetAction(bm))})
			walk(bm, depth+1)
		}
	}
	walk(0, 0)
	return out
}

// Link is a link's area on its page, in points from the top left, and
// where it goes.
type Link struct {
	X, Y, W, H float64
	Target     Target
}

func (d *document) links(i int) []Link {
	mu.Lock()
	defer mu.Unlock()
	page := pdfium.loadPage(d.handle, int32(i))
	if page == 0 {
		return nil
	}
	defer pdfium.closePage(page)
	space := pageSpace{page, d.sizes[i][0], d.sizes[i][1]}
	var out []Link
	var pos int32
	var link uintptr
	for pdfium.linkEnumerate(page, &pos, &link) != 0 {
		var r rectF
		if pdfium.linkGetAnnotRect(link, &r) == 0 {
			continue
		}
		t := d.target(pdfium.linkGetDest(d.handle, link), pdfium.linkGetAction(link))
		if t.Page < 0 && t.URI == "" {
			continue
		}
		b := space.box(float64(r.left), float64(r.top), float64(r.right), float64(r.bottom))
		out = append(out, Link{X: b.x1, Y: b.y1, W: b.x2 - b.x1, H: b.y2 - b.y1, Target: t})
	}
	return out
}

// Match is a match of a search on page Page, in points from the top left.
type Match struct {
	Page       int
	X, Y, W, H float64
}

// find finds text on page i, letter case aside: a match's box holds all
// of its lines.
func (d *document) find(i int, text string) []Match {
	mu.Lock()
	defer mu.Unlock()
	page := pdfium.loadPage(d.handle, int32(i))
	if page == 0 {
		return nil
	}
	defer pdfium.closePage(page)
	tp := pdfium.textLoadPage(page)
	if tp == 0 {
		return nil
	}
	defer pdfium.textClosePage(tp)
	what := append(utf16.Encode([]rune(text)), 0)
	find := pdfium.textFindStart(tp, &what[0], 0, 0)
	if find == 0 {
		return nil
	}
	defer pdfium.textFindClose(find)
	space := pageSpace{page, d.sizes[i][0], d.sizes[i][1]}
	var out []Match
	for pdfium.textFindNext(find) != 0 {
		start, count := pdfium.textResultIndex(find), pdfium.textResultCount(find)
		var all box
		for r := range pdfium.textCountRects(tp, start, count) {
			var left, top, right, bottom float64
			pdfium.textGetRect(tp, r, &left, &top, &right, &bottom)
			b := space.box(left, top, right, bottom)
			if r == 0 {
				all = b
			} else {
				all = box{min(all.x1, b.x1), min(all.y1, b.y1), max(all.x2, b.x2), max(all.y2, b.y2)}
			}
		}
		if all.x2 > all.x1 {
			out = append(out, Match{Page: i, X: all.x1, Y: all.y1, W: all.x2 - all.x1, H: all.y2 - all.y1})
		}
	}
	return out
}

// pageText is the text of a page and the box of each of its runes, in
// points from the top left. Line breaks are '\n'.
type pageText struct {
	runes []rune
	boxes []box
}

func (d *document) text(i int) *pageText {
	mu.Lock()
	defer mu.Unlock()
	out := &pageText{}
	page := pdfium.loadPage(d.handle, int32(i))
	if page == 0 {
		return out
	}
	defer pdfium.closePage(page)
	tp := pdfium.textLoadPage(page)
	if tp == 0 {
		return out
	}
	defer pdfium.textClosePage(tp)
	space := pageSpace{page, d.sizes[i][0], d.sizes[i][1]}
	n := pdfium.textCountChars(tp)
	for k := int32(0); k < n; k++ {
		r := rune(pdfium.textGetUnicode(tp, k))
		// PDFium ends lines with "\r\n", and gives the runes outside the
		// basic plane as two UTF-16 halves, the box with the first.
		if r == '\r' {
			continue
		}
		pair := false
		if utf16.IsSurrogate(r) && k+1 < n {
			if full := utf16.DecodeRune(r, rune(pdfium.textGetUnicode(tp, k+1))); full != unicode.ReplacementChar {
				r, pair = full, true
			}
		}
		var rect rectF
		var b box
		if r != '\n' && pdfium.textGetLooseBox(tp, k, &rect) != 0 {
			b = space.box(float64(rect.left), float64(rect.top), float64(rect.right), float64(rect.bottom))
		}
		out.runes = append(out.runes, r)
		out.boxes = append(out.boxes, b)
		if pair {
			k++
		}
	}
	return out
}

func (d *document) close() {
	mu.Lock()
	defer mu.Unlock()
	if d.handle != 0 {
		pdfium.closeDocument(d.handle)
		d.handle = 0
	}
}

// utf16String reads a UTF-16LE string that get writes into a buffer of n
// bytes, after it gives the size the string needs with no buffer.
func utf16String(get func(buf unsafe.Pointer, n uint32) uint32) string {
	n := get(nil, 0)
	if n <= 2 {
		return ""
	}
	buf := make([]uint16, n/2)
	get(unsafe.Pointer(&buf[0]), n)
	for len(buf) > 0 && buf[len(buf)-1] == 0 {
		buf = buf[:len(buf)-1]
	}
	return string(utf16.Decode(buf))
}

// writing is the file that PDFium writes a saved document into, and
// writeErr the first error writing it, both under mu.
var (
	writing    *os.File
	writeErr   error
	writeBlock = purego.NewCallback(func(_ uintptr, data unsafe.Pointer, size uintptr) uintptr {
		n := int(uint32(size))
		if writeErr == nil && n > 0 {
			_, writeErr = writing.Write(unsafe.Slice((*byte)(data), n))
		}
		if writeErr != nil {
			return 0
		}
		return 1
	})
)
