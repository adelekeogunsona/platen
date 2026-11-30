// Package image shows PNG, JPEG, WebP, GIF, AVIF, BMP and ICO files
// read-only on a checkerboard, with zoom. Animated GIF and PNG files play.
package image

import (
	"fmt"
	"os"
	"time"

	"github.com/egoist/mygo/ui"

	"platen/internal/files"
	"platen/internal/ui/kit"
	"platen/internal/viewers/stage"
	"platen/internal/viewers/view"
	"platen/internal/web"
)

var formats = map[string]string{"jpg": "JPEG", "jpeg": "JPEG", "ico": "ICO"}

// Viewer shows one image.
type Viewer struct {
	doc  view.Doc
	zoom *stage.Zoom

	smooth, sharp *ui.Bitmap // the same pixels, the second drawn pixelated
	player        *ui.VideoPlayer
	w, h          int
	loading       bool
	// gen counts the decodes started, so a slow decode never replaces a
	// later one or shows in a closed tab.
	gen int
	// shown and released track the bitmap's pixels: once it has drawn, a
	// GPU renderer keeps its own copy, and the CPU copy goes.
	shown, released bool
}

// Open decodes the image in the background.
func Open(doc view.Doc) (view.Viewer, error) {
	v := &Viewer{doc: doc, zoom: stage.New()}
	v.load(doc.Info)
	return v, nil
}

func (v *Viewer) load(info files.FileInfo) {
	v.loading = true
	v.gen++
	gen := v.gen
	go func() {
		smooth, player, err := decode(info.Path)
		v.doc.Host.Window().Update(func() {
			if gen != v.gen {
				if player != nil {
					player.Close()
				}
				return
			}
			v.loading = false
			if err != nil {
				v.doc.Fail(err)
				return
			}
			if v.player != nil {
				v.player.Close()
			}
			v.smooth, v.player, v.sharp = smooth, player, nil
			v.shown, v.released = false, false
			if player != nil {
				v.w, v.h = player.Size()
				player.SetLoop(true).Play()
				return
			}
			sharp := *smooth
			v.sharp = sharp.Pixelated()
			v.w, v.h = smooth.Size()
		})
	}()
}

// decode reads a still image as a bitmap, and an animated GIF or PNG as a
// player of its frames.
func decode(path string) (*ui.Bitmap, *ui.VideoPlayer, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, err
	}
	if p := animation(data); p != nil {
		return nil, p, nil
	}
	if b, err := ui.DecodeBitmap(data); err == nil {
		return b, nil, nil
	}
	img, err := decodeSystem(path)
	if err != nil {
		return nil, nil, err
	}
	return ui.NewBitmap(img), nil, nil
}

func animation(data []byte) *ui.VideoPlayer {
	var d ui.VideoDecoder
	var err error
	switch {
	case len(data) > 6 && string(data[:3]) == "GIF":
		d, err = ui.NewGIFDecoder(data)
	case len(data) > 8 && string(data[1:4]) == "PNG" && containsChunk(data, "acTL"):
		d, err = ui.NewAPNGDecoder(data)
	default:
		return nil
	}
	if err != nil {
		return nil
	}
	p, err := ui.NewVideoPlayer(d)
	if err != nil {
		return nil
	}
	return p
}

// containsChunk reports whether a PNG holds a chunk of the type before its
// image data, as an animated PNG's acTL.
func containsChunk(data []byte, kind string) bool {
	for at := 8; at+8 <= len(data); {
		n := int(data[at])<<24 | int(data[at+1])<<16 | int(data[at+2])<<8 | int(data[at+3])
		name := string(data[at+4 : at+8])
		switch name {
		case kind:
			return true
		case "IDAT", "IEND":
			return false
		}
		at += 12 + n
	}
	return false
}

func (v *Viewer) Toolbar(c *ui.Context) {
	kit.ReadOnlyBadge(c)
	if step := kit.ZoomControl(c, kit.ZoomOptions{Scale: v.zoom.Scale(), Fit: true, Shortcuts: true}); step != 2 {
		v.zoom.Step(step)
	}
}

func (v *Viewer) Content(c *ui.Context) {
	v.zoom.View(c, float32(v.w), float32(v.h), func(w, h float32) {
		switch {
		case v.player != nil:
			ui.Video(c, v.player).Size(w, h).Label(v.doc.Info.Name)
		case v.smooth != nil:
			b := v.smooth
			if v.zoom.Scale() >= 3 {
				b = v.sharp
			}
			ui.Image(c, b).Size(w, h).Label(v.doc.Info.Name)
		}
	})
	v.releasePixels(c)
	if !v.loading {
		v.doc.Host.Ready()
	}
}

// releasePixels drops the CPU copy of a still image's pixels a moment
// after it first draws. The bitmap makes them again from the file's data
// when a renderer needs them.
func (v *Viewer) releasePixels(c *ui.Context) {
	switch {
	case v.smooth == nil || v.released:
	case !v.shown:
		v.shown = true
		c.After(100 * time.Millisecond)
	default:
		v.smooth.ReleasePixels()
		v.released = true
	}
}

func (v *Viewer) Status() view.Status {
	ext := view.Extension(v.doc.Info.Name)
	format, ok := formats[ext]
	if !ok {
		format = upper(ext)
	}
	end := []string{view.FormatBytes(v.doc.Info.Size)}
	if v.w > 0 {
		end = append([]string{fmt.Sprintf("%d × %d", v.w, v.h)}, end...)
	}
	return view.Status{Start: []string{format}, End: end}
}

func upper(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'a' && c <= 'z' {
			b[i] = c - 32
		}
	}
	return string(b)
}

// Zoom zooms in (1), out (-1), or fits the window (0).
func (v *Viewer) Zoom(step int) { v.zoom.Step(step) }

// PrintJob prints the image on a page of its own, once it shows.
func (v *Viewer) PrintJob() *view.PrintJob {
	if v.loading || v.w == 0 {
		return nil
	}
	path, w, h := v.doc.Info.Path, float32(v.w), float32(v.h)
	host := v.doc.Host
	return &view.PrintJob{Layout: web.PrintLayout(host.Window(), host.View().Palette, func(p *web.Page) any {
		return web.ImageLayout(p.Serve(path), w, h)
	})}
}

// Reload decodes the file again after it changed on disk.
func (v *Viewer) Reload(info files.FileInfo) {
	v.doc.Info = info
	v.load(info)
}

func (v *Viewer) Close() {
	v.gen++
	if v.player != nil {
		v.player.Close()
	}
}
