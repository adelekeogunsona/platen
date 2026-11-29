package tex

import (
	"bufio"
	"compress/gzip"
	"io"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// spPerBP is the number of TeX scaled points in a PostScript point.
const spPerBP = 65781.76

// syncBox is a SyncTeX record: a box, glue, kern or math node at a source
// line, in points from the top-left corner of its page.
type syncBox struct {
	// kind is the record type: [ and ( for boxes, h and v for void boxes,
	// x, k, g and $ for points inside a line.
	kind              byte
	page, input, line int
	x, y, w, h, d     float64
}

// point reports a record at a spot inside a line. TeX writes a box at the
// line where it ends its paragraph, but a point at the line it comes from.
func (b *syncBox) point() bool {
	return b.kind == 'x' || b.kind == 'k' || b.kind == 'g' || b.kind == '$'
}

// syncData is a parsed SyncTeX file.
type syncData struct {
	inputs map[int]string
	boxes  []syncBox
}

// SyncPoint is a place on a PDF page, in points from its top-left corner.
type SyncPoint struct {
	Page   int
	X      float64
	Y      float64
	Width  float64
	Height float64
}

// SourceLine is a line of a source file. File is "" for the edited
// document.
type SourceLine struct {
	File string
	Line int
}

// readSync parses the .synctex.gz file at path.
func readSync(path string) (*syncData, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var r io.Reader = f
	if strings.HasSuffix(path, ".gz") {
		gz, err := gzip.NewReader(f)
		if err != nil {
			return nil, err
		}
		defer gz.Close()
		r = gz
	}
	data := &syncData{inputs: map[int]string{}}
	unit, xOffset, yOffset, mag := 1.0, 0.0, 0.0, 1.0
	toBP := func(v float64, offset float64) float64 { return (v*unit + offset) * mag / spPerBP }
	page := 0
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 64*1024), 4*1024*1024)
	for scanner.Scan() {
		line := scanner.Text()
		if line == "" {
			continue
		}
		if key, value, ok := strings.Cut(line, ":"); ok && len(key) > 1 && !strings.ContainsAny(key[:1], "[(hvxkg$") {
			switch key {
			case "Input":
				tag, name, _ := strings.Cut(value, ":")
				if n, err := strconv.Atoi(tag); err == nil {
					data.inputs[n] = name
				}
			case "Unit":
				unit = parseNumber(value, 1)
			case "X Offset":
				xOffset = parseNumber(value, 0)
			case "Y Offset":
				yOffset = parseNumber(value, 0)
			case "Magnification":
				mag = parseNumber(value, 1000) / 1000
			}
			if key == "Input" || key == "Unit" || key == "X Offset" || key == "Y Offset" || key == "Magnification" {
				continue
			}
		}
		switch line[0] {
		case '{':
			page, _ = strconv.Atoi(line[1:])
		case '[', '(', 'h', 'v', 'x', 'k', 'g', '$':
			if page == 0 {
				continue
			}
			// kind tag,line[,column]:h,v[:W,H,D]
			parts := strings.Split(line[1:], ":")
			if len(parts) < 2 {
				continue
			}
			link := strings.Split(parts[0], ",")
			pos := strings.Split(parts[1], ",")
			if len(link) < 2 || len(pos) < 2 {
				continue
			}
			input, _ := strconv.Atoi(link[0])
			n, _ := strconv.Atoi(link[1])
			box := syncBox{kind: line[0], page: page, input: input, line: n, x: toBP(parseNumber(pos[0], 0), xOffset), y: toBP(parseNumber(pos[1], 0), yOffset)}
			if len(parts) > 2 {
				size := strings.Split(parts[2], ",")
				if len(size) >= 1 {
					box.w = math.Abs(parseNumber(size[0], 0) * unit * mag / spPerBP)
				}
				if len(size) >= 3 {
					box.h = parseNumber(size[1], 0) * unit * mag / spPerBP
					box.d = parseNumber(size[2], 0) * unit * mag / spPerBP
				}
			}
			if n > 0 {
				data.boxes = append(data.boxes, box)
			}
		}
	}
	return data, scanner.Err()
}

func parseNumber(s string, fallback float64) float64 {
	v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil {
		return fallback
	}
	return v
}

// inputOf finds the SyncTeX input tag of the file at path. relative names
// in the SyncTeX file start at cwd.
func (s *syncData) inputOf(path, cwd string) int {
	for tag, name := range s.inputs {
		if !filepath.IsAbs(name) {
			name = filepath.Join(cwd, name)
		}
		if filepath.Clean(name) == filepath.Clean(path) {
			return tag
		}
	}
	return 0
}

// forward finds where a line of the file with the input tag lands in the
// PDF: the first page that shows it, and the box around its records there.
// A line with no records uses the nearest line after it, then before it.
func (s *syncData) forward(input, line int) (SyncPoint, bool) {
	if p, ok := s.forwardBy(input, line, (*syncBox).point); ok {
		return p, true
	}
	return s.forwardBy(input, line, func(*syncBox) bool { return true })
}

func (s *syncData) forwardBy(input, line int, use func(*syncBox) bool) (SyncPoint, bool) {
	best := -1
	for i := range s.boxes {
		b := &s.boxes[i]
		if b.input != input || !use(b) {
			continue
		}
		if best < 0 || distance(b.line, line) < distance(s.boxes[best].line, line) {
			best = i
		}
	}
	if best < 0 {
		return SyncPoint{}, false
	}
	target := s.boxes[best].line
	page := 0
	minX, minY, maxX, maxY := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for i := range s.boxes {
		b := &s.boxes[i]
		if b.input != input || b.line != target || !use(b) || (page != 0 && b.page != page) {
			continue
		}
		page = b.page
		h := b.h
		if b.point() {
			// A point has no height; the line around it is about 10pt tall.
			h = 8
		}
		minX, maxX = math.Min(minX, b.x), math.Max(maxX, b.x+b.w)
		minY, maxY = math.Min(minY, b.y-h), math.Max(maxY, b.y+b.d+2)
	}
	return SyncPoint{Page: page, X: minX, Y: minY, Width: math.Max(maxX-minX, 4), Height: maxY - minY}, true
}

// distance ranks lines near want, preferring a line after it to one before it.
func distance(line, want int) int {
	if line >= want {
		return 2 * (line - want)
	}
	return 2*(want-line) + 1
}

// inverse finds the source line at a point of a page: the nearest point
// record inside the smallest box that holds the point, or the nearest
// record when no box holds it.
func (s *syncData) inverse(page int, x, y float64) (int, int, bool) {
	var hit *syncBox
	hitArea := math.Inf(1)
	for i := range s.boxes {
		b := &s.boxes[i]
		if b.page == page && !b.point() && b.w > 0 && x >= b.x && x <= b.x+b.w && y >= b.y-b.h && y <= b.y+b.d {
			if area := b.w * (b.h + b.d); area < hitArea {
				hit, hitArea = b, area
			}
		}
	}
	var near *syncBox
	nearDist := math.Inf(1)
	for i := range s.boxes {
		b := &s.boxes[i]
		if b.page != page || !b.point() {
			continue
		}
		if hit != nil && (b.y < hit.y-hit.h-0.5 || b.y > hit.y+hit.d+0.5) {
			continue
		}
		dx := math.Max(0, math.Max(b.x-x, x-(b.x+b.w)))
		dy := math.Abs(b.y - 3 - y)
		if d := dx*dx + 16*dy*dy; d < nearDist {
			near, nearDist = b, d
		}
	}
	if near == nil {
		near = hit
	}
	if near == nil {
		return 0, 0, false
	}
	return near.input, near.line, true
}
