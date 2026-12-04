package pdf

import (
	"errors"
	"fmt"
	"image"
	"net/url"
	"path/filepath"
	"runtime"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
)

// Poppler's GLib API and cairo, loaded at run time from the system's
// libraries, so the build needs no Poppler headers.
var poppler struct {
	once sync.Once
	err  error

	documentNewFromFile func(uri, password string, gerr *unsafe.Pointer) unsafe.Pointer
	documentGetNPages   func(doc unsafe.Pointer) int32
	documentGetPage     func(doc unsafe.Pointer, index int32) unsafe.Pointer
	documentFindDest    func(doc unsafe.Pointer, name string) *popplerDest
	destFree            func(dest *popplerDest)
	pageGetSize         func(page unsafe.Pointer, width, height *float64)
	pageRender          func(page, cr unsafe.Pointer)
	pageRenderPrinting  func(page, cr unsafe.Pointer)
	pageGetLinkMapping  func(page unsafe.Pointer) *gList
	pageFreeLinkMapping func(list *gList)
	pageFindText        func(page unsafe.Pointer, text string) *gList
	pageGetText         func(page unsafe.Pointer) *byte
	pageGetTextLayout   func(page unsafe.Pointer, rects **popplerRect, n *uint32) bool
	indexIterNew        func(doc unsafe.Pointer) unsafe.Pointer
	indexIterGetChild   func(iter unsafe.Pointer) unsafe.Pointer
	indexIterGetAction  func(iter unsafe.Pointer) *popplerAction
	indexIterNext       func(iter unsafe.Pointer) bool
	indexIterFree       func(iter unsafe.Pointer)
	actionFree          func(action *popplerAction)
	rectangleFree       func(rect unsafe.Pointer)
	objectUnref         func(obj unsafe.Pointer)
	errorFree           func(gerr unsafe.Pointer)
	listFree            func(list *gList)
	free                func(p unsafe.Pointer)

	surfaceCreateForData func(data *byte, format, width, height, stride int32) unsafe.Pointer
	surfaceFlush         func(surface unsafe.Pointer)
	surfaceDestroy       func(surface unsafe.Pointer)
	cairoCreate          func(surface unsafe.Pointer) unsafe.Pointer
	cairoScale           func(cr unsafe.Pointer, sx, sy float64)
	cairoSetSourceRGB    func(cr unsafe.Pointer, r, g, b float64)
	cairoPaint           func(cr unsafe.Pointer)
	cairoDestroy         func(cr unsafe.Pointer)
	pdfSurfaceCreate     func(path string, width, height float64) unsafe.Pointer
	pdfSurfaceSetSize    func(surface unsafe.Pointer, width, height float64)
	cairoShowPage        func(cr unsafe.Pointer)
	surfaceFinish        func(surface unsafe.Pointer)
	surfaceStatus        func(surface unsafe.Pointer) int32
}

// The C structs Platen reads, as poppler.h and glib's gslist.h lay them
// out on 64-bit Linux.
type (
	gList struct {
		data       unsafe.Pointer
		next, prev *gList
	}
	popplerRect struct{ x1, y1, x2, y2 float64 }
	linkMapping struct {
		area   popplerRect
		action *popplerAction
	}
	// popplerAction is the head of PopplerAction's union: its type and
	// title, then the fields of the kind.
	popplerAction struct {
		kind  int32
		_     int32
		title *byte
		field unsafe.Pointer // a GotoDest's dest, a URI's uri
	}
	popplerDest struct {
		kind                     int32
		page                     int32
		left, bottom, right, top float64
		zoom                     float64
		named                    *byte
	}
)

const (
	actionGotoDest = 2
	actionURI      = 5
	destNamed      = 9

	cairoFormatARGB32 = 0
)

func loadPoppler() error {
	poppler.once.Do(func() {
		libs := map[string]uintptr{}
		for _, name := range []string{"libpoppler-glib.so.8", "libcairo.so.2", "libgobject-2.0.so.0", "libglib-2.0.so.0"} {
			h, err := purego.Dlopen(name, purego.RTLD_NOW|purego.RTLD_GLOBAL)
			if err != nil {
				poppler.err = fmt.Errorf("Platen needs Poppler to show PDF files: %w", err)
				return
			}
			libs[name] = h
		}
		p, c := libs["libpoppler-glib.so.8"], libs["libcairo.so.2"]
		g, gl := libs["libgobject-2.0.so.0"], libs["libglib-2.0.so.0"]
		for name, fn := range map[string]any{
			"poppler_document_new_from_file":   &poppler.documentNewFromFile,
			"poppler_document_get_n_pages":     &poppler.documentGetNPages,
			"poppler_document_get_page":        &poppler.documentGetPage,
			"poppler_document_find_dest":       &poppler.documentFindDest,
			"poppler_dest_free":                &poppler.destFree,
			"poppler_page_get_size":            &poppler.pageGetSize,
			"poppler_page_render":              &poppler.pageRender,
			"poppler_page_render_for_printing": &poppler.pageRenderPrinting,
			"poppler_page_get_link_mapping":    &poppler.pageGetLinkMapping,
			"poppler_page_free_link_mapping":   &poppler.pageFreeLinkMapping,
			"poppler_page_find_text":           &poppler.pageFindText,
			"poppler_page_get_text":            &poppler.pageGetText,
			"poppler_page_get_text_layout":     &poppler.pageGetTextLayout,
			"poppler_index_iter_new":           &poppler.indexIterNew,
			"poppler_index_iter_get_child":     &poppler.indexIterGetChild,
			"poppler_index_iter_get_action":    &poppler.indexIterGetAction,
			"poppler_index_iter_next":          &poppler.indexIterNext,
			"poppler_index_iter_free":          &poppler.indexIterFree,
			"poppler_action_free":              &poppler.actionFree,
			"poppler_rectangle_free":           &poppler.rectangleFree,
		} {
			purego.RegisterLibFunc(fn, p, name)
		}
		purego.RegisterLibFunc(&poppler.objectUnref, g, "g_object_unref")
		purego.RegisterLibFunc(&poppler.errorFree, gl, "g_error_free")
		purego.RegisterLibFunc(&poppler.listFree, gl, "g_list_free")
		purego.RegisterLibFunc(&poppler.free, gl, "g_free")
		purego.RegisterLibFunc(&poppler.surfaceCreateForData, c, "cairo_image_surface_create_for_data")
		purego.RegisterLibFunc(&poppler.surfaceFlush, c, "cairo_surface_flush")
		purego.RegisterLibFunc(&poppler.surfaceDestroy, c, "cairo_surface_destroy")
		purego.RegisterLibFunc(&poppler.cairoCreate, c, "cairo_create")
		purego.RegisterLibFunc(&poppler.cairoScale, c, "cairo_scale")
		purego.RegisterLibFunc(&poppler.cairoSetSourceRGB, c, "cairo_set_source_rgb")
		purego.RegisterLibFunc(&poppler.cairoPaint, c, "cairo_paint")
		purego.RegisterLibFunc(&poppler.cairoDestroy, c, "cairo_destroy")
		purego.RegisterLibFunc(&poppler.pdfSurfaceCreate, c, "cairo_pdf_surface_create")
		purego.RegisterLibFunc(&poppler.pdfSurfaceSetSize, c, "cairo_pdf_surface_set_size")
		purego.RegisterLibFunc(&poppler.cairoShowPage, c, "cairo_show_page")
		purego.RegisterLibFunc(&poppler.surfaceFinish, c, "cairo_surface_finish")
		purego.RegisterLibFunc(&poppler.surfaceStatus, c, "cairo_surface_status")
	})
	return poppler.err
}

// document is an open Poppler document. Poppler documents are not safe
// for concurrent use: one goroutine at a time calls its methods.
type document struct {
	handle unsafe.Pointer
	// sizes are the page sizes in points.
	sizes [][2]float64
}

// popplerMu serializes every call into Poppler and Cairo. Poppler keeps
// state shared by all documents, such as its fontconfig cache, that is
// unsafe to use from two threads at once.
var popplerMu sync.Mutex

func openDocument(path string) (*document, error) {
	if err := loadPoppler(); err != nil {
		return nil, err
	}
	popplerMu.Lock()
	defer popplerMu.Unlock()
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	uri := (&url.URL{Scheme: "file", Path: abs}).String()
	var gerr unsafe.Pointer
	doc := poppler.documentNewFromFile(uri, "", &gerr)
	if doc == nil {
		if gerr != nil {
			poppler.errorFree(gerr)
		}
		return nil, errors.New("This PDF is damaged or protected with a password.")
	}
	n := int(poppler.documentGetNPages(doc))
	d := &document{handle: doc, sizes: make([][2]float64, n)}
	for i := range n {
		page := poppler.documentGetPage(doc, int32(i))
		poppler.pageGetSize(page, &d.sizes[i][0], &d.sizes[i][1])
		poppler.objectUnref(page)
	}
	return d, nil
}

// render draws page i at scale pixels per point on white, as RGBA.
func (d *document) render(i int, scale float64) *image.RGBA {
	popplerMu.Lock()
	defer popplerMu.Unlock()
	w := max(1, int(d.sizes[i][0]*scale+0.5))
	h := max(1, int(d.sizes[i][1]*scale+0.5))
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	page := poppler.documentGetPage(d.handle, int32(i))
	surface := poppler.surfaceCreateForData(unsafe.SliceData(img.Pix), cairoFormatARGB32, int32(w), int32(h), int32(img.Stride))
	cr := poppler.cairoCreate(surface)
	poppler.cairoSetSourceRGB(cr, 1, 1, 1)
	poppler.cairoPaint(cr)
	poppler.cairoScale(cr, scale, scale)
	poppler.pageRender(page, cr)
	poppler.cairoDestroy(cr)
	poppler.surfaceFlush(surface)
	poppler.surfaceDestroy(surface)
	poppler.objectUnref(page)
	runtime.KeepAlive(img)
	// Cairo's ARGB32 is BGRA in memory on little-endian machines; the page
	// is opaque, so only red and blue trade places.
	pix := img.Pix
	for o := 0; o+3 < len(pix); o += 4 {
		pix[o], pix[o+2] = pix[o+2], pix[o]
	}
	return img
}

// Target is where a link or an outline entry goes: a page and the top of
// the view on it in points from the page's top, or a web address.
type Target struct {
	Page int // from 0, -1 for none
	Top  float64
	URI  string
}

// target resolves an action, named destinations included.
func (d *document) target(a *popplerAction) Target {
	if a == nil {
		return Target{Page: -1}
	}
	switch a.kind {
	case actionURI:
		return Target{Page: -1, URI: cString((*byte)(a.field))}
	case actionGotoDest:
		dest := (*popplerDest)(a.field)
		if dest == nil {
			break
		}
		if dest.kind == destNamed && dest.named != nil {
			found := poppler.documentFindDest(d.handle, cString(dest.named))
			if found == nil {
				break
			}
			defer poppler.destFree(found)
			dest = found
		}
		page := int(dest.page) - 1
		if page < 0 || page >= len(d.sizes) {
			break
		}
		top := 0.0
		if dest.top > 0 {
			top = max(0, d.sizes[page][1]-dest.top)
		}
		return Target{Page: page, Top: top}
	}
	return Target{Page: -1}
}

// Entry is one heading of the document's outline.
type Entry struct {
	Title  string
	Depth  int
	Target Target
}

// outline flattens the document's outline in reading order.
func (d *document) outline() []Entry {
	popplerMu.Lock()
	defer popplerMu.Unlock()
	var out []Entry
	var walk func(iter unsafe.Pointer, depth int)
	walk = func(iter unsafe.Pointer, depth int) {
		for {
			a := poppler.indexIterGetAction(iter)
			if a != nil {
				out = append(out, Entry{Title: cString(a.title), Depth: depth, Target: d.target(a)})
				poppler.actionFree(a)
			}
			if child := poppler.indexIterGetChild(iter); child != nil {
				walk(child, depth+1)
				poppler.indexIterFree(child)
			}
			if !poppler.indexIterNext(iter) {
				return
			}
		}
	}
	if iter := poppler.indexIterNew(d.handle); iter != nil {
		walk(iter, 0)
		poppler.indexIterFree(iter)
	}
	return out
}

// Link is a link's area on its page, in points from the top left, and
// where it goes.
type Link struct {
	X, Y, W, H float64
	Target     Target
}

func (d *document) links(i int) []Link {
	popplerMu.Lock()
	defer popplerMu.Unlock()
	page := poppler.documentGetPage(d.handle, int32(i))
	defer poppler.objectUnref(page)
	list := poppler.pageGetLinkMapping(page)
	var out []Link
	h := d.sizes[i][1]
	for l := list; l != nil; l = l.next {
		m := (*linkMapping)(l.data)
		t := d.target(m.action)
		if t.Page < 0 && t.URI == "" {
			continue
		}
		out = append(out, Link{X: m.area.x1, Y: h - m.area.y2, W: m.area.x2 - m.area.x1, H: m.area.y2 - m.area.y1, Target: t})
	}
	if list != nil {
		poppler.pageFreeLinkMapping(list)
	}
	return out
}

// Match is a match of a search on page Page, in points from the top left.
type Match struct {
	Page       int
	X, Y, W, H float64
}

func (d *document) find(i int, text string) []Match {
	popplerMu.Lock()
	defer popplerMu.Unlock()
	page := poppler.documentGetPage(d.handle, int32(i))
	defer poppler.objectUnref(page)
	list := poppler.pageFindText(page, text)
	var out []Match
	h := d.sizes[i][1]
	for l := list; l != nil; l = l.next {
		r := (*popplerRect)(l.data)
		out = append(out, Match{Page: i, X: r.x1, Y: h - max(r.y1, r.y2), W: r.x2 - r.x1, H: abs(r.y2 - r.y1)})
		poppler.rectangleFree(l.data)
	}
	if list != nil {
		poppler.listFree(list)
	}
	return out
}

// pageText is the text of a page and the box of each of its runes, in
// points from the top left.
type pageText struct {
	runes []rune
	boxes []popplerRect
}

func (d *document) text(i int) *pageText {
	popplerMu.Lock()
	defer popplerMu.Unlock()
	page := poppler.documentGetPage(d.handle, int32(i))
	defer poppler.objectUnref(page)
	out := &pageText{}
	text := poppler.pageGetText(page)
	if text == nil {
		return out
	}
	defer poppler.free(unsafe.Pointer(text))
	var rects *popplerRect
	var n uint32
	if !poppler.pageGetTextLayout(page, &rects, &n) || rects == nil {
		return out
	}
	defer poppler.free(unsafe.Pointer(rects))
	runes := []rune(cString(text))
	boxes := unsafe.Slice(rects, n)
	k := min(len(runes), len(boxes))
	out.runes, out.boxes = runes[:k], append([]popplerRect(nil), boxes[:k]...)
	return out
}

func abs(f float64) float64 {
	if f < 0 {
		return -f
	}
	return f
}

func (d *document) close() {
	popplerMu.Lock()
	defer popplerMu.Unlock()
	if d.handle != nil {
		poppler.objectUnref(d.handle)
		d.handle = nil
	}
}

// cString copies a C string.
func cString(p *byte) string {
	if p == nil {
		return ""
	}
	n := 0
	for *(*byte)(unsafe.Add(unsafe.Pointer(p), n)) != 0 {
		n++
	}
	return string(unsafe.Slice(p, n))
}
