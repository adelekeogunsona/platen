// Package icons draws the Lucide icons of Platen's interface.
//
//go:generate bun gen.ts
package icons

import (
	"fmt"

	"github.com/egoist/mygo/ui"
)

// Name is the SVG content of an icon.
type Name string

type key struct {
	name   Name
	stroke float32
}

var parsed = map[key]*ui.SVG{}

// SVG returns the icon drawn with lines stroke units wide in its 24-unit
// box, as Lucide's strokeWidth.
func SVG(name Name, stroke float32) *ui.SVG {
	k := key{name, stroke}
	if s := parsed[k]; s != nil {
		return s
	}
	src := fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="%g" stroke-linecap="round" stroke-linejoin="round">%s</svg>`, stroke, name)
	s := ui.MustParseSVG([]byte(src))
	parsed[k] = s
	return s
}

// Icon shows the icon size DIPs square, with Lucide's default stroke of
// 1.75 used across Platen.
func Icon(c *ui.Context, name Name, size float32) ui.Element {
	return IconStroke(c, name, size, 1.75)
}

// IconStroke shows the icon with another stroke width.
func IconStroke(c *ui.Context, name Name, size, stroke float32) ui.Element {
	return ui.Icon(c, SVG(name, stroke)).Size(size, size).Shrink(0)
}
