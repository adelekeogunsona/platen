package pdf

import (
	"bytes"
	"errors"
	"image/png"
	"math"
)

// figurePixels caps the bitmap of a figure, so a poster-size page stays
// small.
const figurePixels = 8 << 20

// FigurePNG draws the first page of the PDF at path at twice its size, at
// most figurePixels, as PNG bytes, for a figure that a document includes.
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
	scale := 2.0
	if w, h := d.sizes[0][0], d.sizes[0][1]; w*h*scale*scale > figurePixels {
		scale = math.Sqrt(figurePixels / (w * h))
	}
	if err := png.Encode(&out, d.render(0, scale)); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}
