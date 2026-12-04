package desktop

import "github.com/egoist/mygo/ui"

// FontList holds the font families installed on the system, sorted by
// name with case ignored.
type FontList struct {
	All  []string
	Mono []string
}

// SystemFonts lists the system's font families, and its monospaced ones
// apart. The fonts Platen bundles are left out. The first call takes a
// while with many fonts installed, so call it off the main thread.
func (d *Desktop) SystemFonts() FontList {
	list := FontList{All: []string{}, Mono: []string{}}
	for _, f := range ui.FontFamilies() {
		if f.Registered {
			continue
		}
		list.All = append(list.All, f.Name)
		if f.Monospaced {
			list.Mono = append(list.Mono, f.Name)
		}
	}
	return list
}
