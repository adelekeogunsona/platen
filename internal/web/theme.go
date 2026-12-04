package web

import (
	"fmt"
	"reflect"
	"strings"
	"unicode"

	"github.com/egoist/mygo/ui"

	"platen/internal/ui/theme"
)

var colorType = reflect.TypeFor[ui.Color]()

// themeCSS is the inline style of the page's root for the tokens: each
// color as --color-<name>, as BedHover gives --color-bed-hover, the fonts,
// and the color scheme.
func themeCSS(t *theme.Tokens) string {
	var b strings.Builder
	v := reflect.ValueOf(t).Elem()
	for i := range v.NumField() {
		f := v.Type().Field(i)
		if f.Type != colorType {
			continue
		}
		fmt.Fprintf(&b, "--color-%s: %s; ", kebab(f.Name), cssColor(v.Field(i).Interface().(ui.Color)))
	}
	fmt.Fprintf(&b, "--font-ui: %s, system-ui, sans-serif; ", cssFamilies(t.UI, "Geist Variable"))
	fmt.Fprintf(&b, "--font-prose: %s, Georgia, serif; ", cssFamilies(t.Prose, "Source Serif 4 Variable"))
	fmt.Fprintf(&b, "--font-mono: %s, ui-monospace, monospace; ", cssFamilies(t.Mono, "Geist Mono Variable"))
	scheme := "light"
	if t.Dark {
		scheme = "dark"
	}
	b.WriteString("color-scheme: " + scheme)
	return b.String()
}

// cssFamilies writes the font families of list for CSS, each quoted, then
// bundled, the family of the page's own web font, which draws the fonts
// Platen bundles. It leaves out the emoji family: the emoji font also has
// digits and spaces, which then draw wide, and WebKit finds color emoji on
// its own.
func cssFamilies(list, bundled string) string {
	var out []string
	for _, f := range strings.Split(list, ",") {
		if f = strings.TrimSpace(f); f != "" && f != "emoji" {
			out = append(out, fmt.Sprintf("%q", f))
		}
	}
	return strings.Join(append(out, fmt.Sprintf("%q", bundled)), ", ")
}

// kebab turns SynKeyword into syn-keyword.
func kebab(name string) string {
	var b strings.Builder
	for i, r := range name {
		if unicode.IsUpper(r) {
			if i > 0 {
				b.WriteByte('-')
			}
			r = unicode.ToLower(r)
		}
		b.WriteRune(r)
	}
	return b.String()
}

func cssColor(c ui.Color) string {
	if c.A == 255 {
		return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
	}
	return fmt.Sprintf("rgb(%d %d %d / %.3f)", c.R, c.G, c.B, float64(c.A)/255)
}

// Light is the light variant of palette, with the fonts the user picked.
func Light(palette string) *theme.Tokens {
	t := theme.Resolve(palette, false)
	cur := theme.T()
	t.UI, t.Prose, t.Mono = cur.UI, cur.Prose, cur.Mono
	return t
}
