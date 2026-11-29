package image

import (
	"errors"
	"fmt"
	"image"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
)

// GDK-Pixbuf, loaded at run time, decodes the formats Go has no decoder
// for, as AVIF and ICO, through the loaders the system installed.
var pixbuf struct {
	once sync.Once
	err  error

	newFromFile func(path string, gerr *uintptr) uintptr
	width       func(pb uintptr) int32
	height      func(pb uintptr) int32
	rowstride   func(pb uintptr) int32
	channels    func(pb uintptr) int32
	pixels      func(pb uintptr) *byte
	objectUnref func(obj uintptr)
	errorFree   func(gerr uintptr)
}

func loadPixbuf() error {
	pixbuf.once.Do(func() {
		pb, err := purego.Dlopen("libgdk_pixbuf-2.0.so.0", purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err != nil {
			pixbuf.err = fmt.Errorf("load GDK-Pixbuf: %w", err)
			return
		}
		gobj, err := purego.Dlopen("libgobject-2.0.so.0", purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err != nil {
			pixbuf.err = fmt.Errorf("load GObject: %w", err)
			return
		}
		glib, err := purego.Dlopen("libglib-2.0.so.0", purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err != nil {
			pixbuf.err = fmt.Errorf("load GLib: %w", err)
			return
		}
		purego.RegisterLibFunc(&pixbuf.newFromFile, pb, "gdk_pixbuf_new_from_file")
		purego.RegisterLibFunc(&pixbuf.width, pb, "gdk_pixbuf_get_width")
		purego.RegisterLibFunc(&pixbuf.height, pb, "gdk_pixbuf_get_height")
		purego.RegisterLibFunc(&pixbuf.rowstride, pb, "gdk_pixbuf_get_rowstride")
		purego.RegisterLibFunc(&pixbuf.channels, pb, "gdk_pixbuf_get_n_channels")
		purego.RegisterLibFunc(&pixbuf.pixels, pb, "gdk_pixbuf_get_pixels")
		purego.RegisterLibFunc(&pixbuf.objectUnref, gobj, "g_object_unref")
		purego.RegisterLibFunc(&pixbuf.errorFree, glib, "g_error_free")
	})
	return pixbuf.err
}

// decodeSystem decodes the image at path with GDK-Pixbuf.
func decodeSystem(path string) (image.Image, error) {
	if err := loadPixbuf(); err != nil {
		return nil, err
	}
	var gerr uintptr
	pb := pixbuf.newFromFile(path, &gerr)
	if pb == 0 {
		if gerr != 0 {
			pixbuf.errorFree(gerr)
		}
		return nil, errors.New("Platen could not decode this image.")
	}
	defer pixbuf.objectUnref(pb)
	w, h := int(pixbuf.width(pb)), int(pixbuf.height(pb))
	stride, n := int(pixbuf.rowstride(pb)), int(pixbuf.channels(pb))
	src := unsafe.Slice(pixbuf.pixels(pb), stride*(h-1)+w*n)
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		row := src[y*stride:]
		out := img.Pix[y*img.Stride:]
		for x := range w {
			copy(out[x*4:x*4+3], row[x*n:x*n+3])
			out[x*4+3] = 255
			if n == 4 {
				out[x*4+3] = row[x*n+3]
			}
		}
	}
	return img, nil
}
