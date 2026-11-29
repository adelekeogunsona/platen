package web

import (
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// CodeLayout prints text as highlighted code. language names the
// highlighting; with none, the file name picks it.
func CodeLayout(text, name, language string) any {
	if language == "Plain text" {
		language = ""
	}
	return map[string]any{"kind": "code", "text": text, "path": name, "language": language}
}

// ImageLayout prints the image at u on a page of its own, at width by
// height CSS pixels when both are set.
func ImageLayout(u string, width, height float32) any {
	return map[string]any{"kind": "image", "url": u, "width": width, "height": height}
}

var (
	inlineImage = regexp.MustCompile(`!\[[^\]]*\]\(\s*(<[^>]*>|[^)\s]+)`)
	linkDef     = regexp.MustCompile(`(?m)^ {0,3}\[[^\]]+\]:\s*(<[^>]*>|\S+)`)
	htmlImage   = regexp.MustCompile(`(?i)<img\b[^>]*?\bsrc\s*=\s*["']([^"']+)["']`)
)

// MarkdownLayout prints Markdown as rendered prose. p serves the images
// in dir that the text names, in Markdown and in <img> tags.
func MarkdownLayout(p *Page, text, dir string) any {
	images := map[string]string{}
	if dir != "" {
		for _, re := range []*regexp.Regexp{inlineImage, linkDef, htmlImage} {
			for _, m := range re.FindAllStringSubmatch(text, -1) {
				src := strings.TrimSuffix(strings.TrimPrefix(m[1], "<"), ">")
				if _, ok := images[src]; ok || strings.Contains(src, ":") {
					continue
				}
				name := src
				if u, err := url.PathUnescape(src); err == nil {
					name = u
				}
				path := name
				if !filepath.IsAbs(path) {
					path = filepath.Join(dir, path)
				}
				if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
					images[src] = p.Serve(path)
				}
			}
		}
	}
	return map[string]any{"kind": "markdown", "text": text, "dir": dir, "images": images}
}
