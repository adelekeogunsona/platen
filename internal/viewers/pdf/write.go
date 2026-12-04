package pdf

import (
	"errors"
	"os"
)

// WritePages writes pages, counted from 1, of the PDF at src to a new
// PDF at dst, in order, as Poppler draws them for printing.
func WritePages(src, dst string, pages []int) error {
	d, err := openDocument(src)
	if err != nil {
		return err
	}
	defer d.close()
	if len(pages) == 0 {
		return errors.New("Choose the pages to save.")
	}
	first := pages[0] - 1
	if first < 0 || first >= len(d.sizes) {
		return errors.New("This PDF has no such page.")
	}
	popplerMu.Lock()
	defer popplerMu.Unlock()
	surface := poppler.pdfSurfaceCreate(dst, d.sizes[first][0], d.sizes[first][1])
	cr := poppler.cairoCreate(surface)
	for _, n := range pages {
		i := n - 1
		if i < 0 || i >= len(d.sizes) {
			continue
		}
		poppler.pdfSurfaceSetSize(surface, d.sizes[i][0], d.sizes[i][1])
		page := poppler.documentGetPage(d.handle, int32(i))
		poppler.pageRenderPrinting(page, cr)
		poppler.objectUnref(page)
		poppler.cairoShowPage(cr)
	}
	poppler.cairoDestroy(cr)
	poppler.surfaceFinish(surface)
	status := poppler.surfaceStatus(surface)
	poppler.surfaceDestroy(surface)
	if status != 0 {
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
