package pdf

import (
	"bytes"
	"errors"
	"image/png"
)

// FigurePNG draws the first page of the PDF at path at twice its size, as
// PNG bytes, for a figure that a document includes.
func FigurePNG(path string) ([]byte, error) {
	d, err := openDocument(path)
	if err != nil {
		return nil, err
	}
	defer d.close()
	if len(d.sizes) == 0 {
		return nil, errors.New("This PDF has no pages.")
	}
	var out bytes.Buffer
	if err := png.Encode(&out, d.render(0, 2)); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}
