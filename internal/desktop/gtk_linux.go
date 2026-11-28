package desktop

import (
	"sync"

	"github.com/ebitengine/purego"
)

// webkit is WebKitGTK, opened once. Its handle also finds the GTK, GLib and
// GObject functions WebKitGTK links to.
var webkit struct {
	once sync.Once
	lib  uintptr
	err  error
}

func webkitLib() (uintptr, error) {
	webkit.once.Do(func() {
		webkit.lib, webkit.err = purego.Dlopen("libwebkit2gtk-4.1.so.0", purego.RTLD_NOW|purego.RTLD_LOCAL)
		if webkit.err != nil {
			webkit.lib, webkit.err = purego.Dlopen("libwebkit2gtk-4.0.so.37", purego.RTLD_NOW|purego.RTLD_LOCAL)
		}
	})
	return webkit.lib, webkit.err
}
