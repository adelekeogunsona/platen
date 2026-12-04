package pdf

import (
	"errors"
	"os"
)

// WritePages writes pages, counted from 1, of the PDF at src to a new
// PDF at dst, in order, as they are in src.
func WritePages(src, dst string, pages []int) error {
	if len(pages) == 0 {
		return errors.New("Choose the pages to save.")
	}
	d, err := openDocument(src)
	if err != nil {
		return err
	}
	defer d.close()
	var indices []int32
	for _, n := range pages {
		if n >= 1 && n <= len(d.sizes) {
			indices = append(indices, int32(n-1))
		}
	}
	if len(indices) == 0 {
		return errors.New("This PDF has no such page.")
	}
	f, err := os.Create(dst)
	if err != nil {
		return err
	}
	mu.Lock()
	out := pdfium.createDocument()
	ok := out != 0 && pdfium.importPages(out, d.handle, &indices[0], uint32(len(indices)), 0) != 0
	if ok {
		writing, writeErr = f, nil
		ok = pdfium.saveAsCopy(out, &fileWrite{version: 1, writeBlock: writeBlock}, saveNoIncremental) != 0 && writeErr == nil
		writing = nil
	}
	if out != 0 {
		pdfium.closeDocument(out)
	}
	mu.Unlock()
	if err := f.Close(); err != nil {
		ok = false
	}
	if !ok {
		os.Remove(dst)
		return errors.New("Platen could not write the PDF file.")
	}
	return nil
}

// PageCount is the number of pages of the PDF at path.
func PageCount(path string) (int, error) {
	d, err := openDocument(path)
	if err != nil {
		return 0, err
	}
	defer d.close()
	return len(d.sizes), nil
}
