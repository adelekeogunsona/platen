package markdown

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// isPaste reports whether ev asks the editor to paste.
func isPaste(ev ui.InputEvent) bool {
	switch ev.Kind {
	case ui.InputKeyDown:
		return ev.Mods == ui.Cmd && ev.Key == ui.KeyV || ev.Mods == ui.Shift && ev.Key == ui.KeyInsert
	case ui.InputCommand:
		return ev.Text == "paste" || ev.Text == "pasteAndMatchStyle"
	}
	return false
}

// pasteImage writes an image on the clipboard beside the document and
// inserts a reference to it, when the clipboard holds an image and no
// text. It reports whether it took the paste.
func (v *Viewer) pasteImage() bool {
	if v.ed.ReadOnly || mygo.Clipboard.ReadText() != "" {
		return false
	}
	data := mygo.Clipboard.ReadImage()
	if len(data) == 0 {
		return false
	}
	if v.doc.Untitled {
		v.doc.Host.Toast("Save the document before pasting images, so they have a folder to go in.")
		return true
	}
	name, err := writeImage(filepath.Dir(v.doc.Info.Path), data)
	if err != nil {
		v.doc.Host.Toast("Platen could not save the pasted image: " + err.Error())
		return true
	}
	v.ed.St.Insert("![](" + name + ")")
	return true
}

// writeImage writes a PNG image into dir under a name of its own, and
// returns the name.
func writeImage(dir string, data []byte) (string, error) {
	stem := "image-" + time.Now().Format("20060102-150405")
	for n := 1; ; n++ {
		name := stem + ".png"
		if n > 1 {
			name = fmt.Sprintf("%s-%d.png", stem, n)
		}
		f, err := os.OpenFile(filepath.Join(dir, name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		if _, err = f.Write(data); err == nil {
			err = f.Close()
		} else {
			f.Close()
		}
		if err != nil {
			os.Remove(f.Name())
			return "", err
		}
		return name, nil
	}
}
