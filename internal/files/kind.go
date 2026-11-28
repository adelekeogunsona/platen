package files

import (
	"bytes"
	"path/filepath"
	"strings"
)

// Kind selects the viewer that shows a file.
type Kind string

const (
	KindText     Kind = "text"
	KindMarkdown Kind = "markdown"
	KindTeX      Kind = "tex"
	KindSVG      Kind = "svg"
	KindImage    Kind = "image"
	KindPDF      Kind = "pdf"
	KindDOCX     Kind = "docx"
	KindPPTX     Kind = "pptx"
	KindBinary   Kind = "binary"
)

var kindByExt = map[string]Kind{
	".md": KindMarkdown, ".markdown": KindMarkdown, ".mdown": KindMarkdown, ".mkd": KindMarkdown,
	".tex": KindTeX, ".ltx": KindTeX, ".latex": KindTeX,
	".svg": KindSVG,
	".png": KindImage, ".jpg": KindImage, ".jpeg": KindImage, ".webp": KindImage,
	".gif": KindImage, ".avif": KindImage, ".bmp": KindImage, ".ico": KindImage,
	".pdf":  KindPDF,
	".docx": KindDOCX,
	".pptx": KindPPTX,
}

// detectKind picks a kind by extension, then by sniffing the first bytes:
// content with a NUL byte is binary. The editor reads text that is not
// UTF-8 as Latin-1 and shows it read-only.
func detectKind(path string, head []byte) Kind {
	if k, ok := kindByExt[strings.ToLower(filepath.Ext(path))]; ok {
		return k
	}
	if bytes.IndexByte(head, 0) >= 0 {
		return KindBinary
	}
	return KindText
}
