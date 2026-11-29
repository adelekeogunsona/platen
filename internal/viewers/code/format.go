package code

import (
	"fmt"
	"strings"
)

// Format is the line ending and indentation of a file, so edits keep its
// style.
type Format struct {
	CRLF   bool
	Tabs   bool
	Indent int
}

// DetectFormat reads the line ending and indentation of the first 256 KB.
func DetectFormat(text string) Format {
	head := text[:min(len(text), 256*1024)]
	f := Format{CRLF: strings.Contains(head, "\r\n")}
	tabs := 0
	widths := map[int]int{}
	for i, line := range strings.SplitN(head, "\n", 4001) {
		if i == 4000 {
			break
		}
		if strings.HasPrefix(line, "\t") {
			tabs++
			continue
		}
		w := len(line) - len(strings.TrimLeft(line, " "))
		if w >= 2 {
			widths[w]++
		}
	}
	spaced := 0
	for _, n := range widths {
		spaced += n
	}
	f.Indent = 4
	if n, ok := widths[2]; ok && float64(n) >= float64(widths[4])/2 {
		f.Indent = 2
	}
	f.Tabs = tabs > spaced
	return f
}

// Labels are the status bar items of the format: "LF" and "Spaces: 2".
func (f Format) Labels() []string {
	eol := "LF"
	if f.CRLF {
		eol = "CRLF"
	}
	indent := fmt.Sprintf("Spaces: %d", f.Indent)
	if f.Tabs {
		indent = fmt.Sprintf("Tabs: %d", f.Indent)
	}
	return []string{eol, indent}
}
