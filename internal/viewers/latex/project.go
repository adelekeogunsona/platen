package latex

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// project is what a document names on disk: the text of the files it
// includes, comments blanked, its bibliography entries, and the files it
// names that do not exist.
type project struct {
	files   map[string]string
	bib     map[string]bibEntry
	missing map[string]bool
}

// bibEntry is a bibliography entry's key and fields, names lower case.
type bibEntry struct {
	key    string
	fields map[string]string
}

var (
	includeFiles = regexp.MustCompile(`\\(?:input|include|subfile)\s*\{([^}]+)\}`)
	bibFiles     = regexp.MustCompile(`\\(?:bibliography|addbibresource)\s*(?:\[[^\]]*\])?\s*\{([^}]+)\}`)
	graphicFiles = regexp.MustCompile(`\\includegraphics\s*\*?\s*(?:\[[^\]]*\])?\s*\{([^}]+)\}`)
	graphicsPath = regexp.MustCompile(`\\graphicspath\s*\{((?:\s*\{[^}]*\})+)\s*\}`)
	listingFiles = regexp.MustCompile(`\\(?:lstinputlisting|verbatiminput)\s*(?:\[[^\]]*\])?\s*\{([^}]+)\}`)
	pathGroup    = regexp.MustCompile(`\{([^}]*)\}`)
)

// imageExtensions are those LaTeX tries for a figure named without one.
var imageExtensions = []string{".pdf", ".png", ".jpg", ".jpeg", ".eps", ".svg"}

// resolve is path relative to dir, cleaned.
func resolve(dir, path string) string {
	path = strings.TrimSpace(path)
	if strings.HasPrefix(path, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			path = filepath.Join(home, path[2:])
		}
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(dir, path)
	}
	return filepath.Clean(path)
}

func exists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

// loadProject reads what src names, relative to dir: included files and
// the files they include, .bib files, figures and listings. dir is "" for
// an untitled document, which names nothing.
func loadProject(src, dir string) *project {
	p := &project{files: map[string]string{}, bib: map[string]bibEntry{}, missing: map[string]bool{}}
	if dir == "" {
		return p
	}
	texts := []string{blankComments(src)}
	for i := 0; i < len(texts) && len(p.files) < 200; i++ {
		for _, m := range includeFiles.FindAllStringSubmatch(texts[i], -1) {
			path := resolve(dir, m[1])
			if filepath.Ext(path) == "" {
				path += ".tex"
			}
			if _, ok := p.files[path]; ok || p.missing[path] {
				continue
			}
			data, err := os.ReadFile(path)
			if err != nil {
				p.missing[path] = true
				continue
			}
			text := blankComments(string(data))
			p.files[path] = text
			texts = append(texts, text)
		}
	}
	all := strings.Join(texts, "\n")
	for _, m := range bibFiles.FindAllStringSubmatch(all, -1) {
		for name := range strings.SplitSeq(m[1], ",") {
			if name = strings.TrimSpace(name); name == "" {
				continue
			}
			if !strings.HasSuffix(name, ".bib") {
				name += ".bib"
			}
			path := resolve(dir, name)
			data, err := os.ReadFile(path)
			if err != nil {
				p.missing[path] = true
				continue
			}
			parseBib(string(data), p.bib)
		}
	}
	folders := []string{dir}
	if m := graphicsPath.FindStringSubmatch(all); m != nil {
		for _, g := range pathGroup.FindAllStringSubmatch(m[1], -1) {
			folders = append(folders, resolve(dir, g[1]))
		}
	}
	for _, m := range graphicFiles.FindAllStringSubmatch(all, -1) {
		if !figureExists(folders, m[1]) {
			p.missing[resolve(dir, m[1])] = true
		}
	}
	for _, m := range listingFiles.FindAllStringSubmatch(all, -1) {
		if path := resolve(dir, m[1]); !exists(path) {
			p.missing[path] = true
		}
	}
	return p
}

// figureExists looks for a figure in the graphics folders, with the
// extensions LaTeX adds to a name that has none.
func figureExists(folders []string, name string) bool {
	for _, folder := range folders {
		path := resolve(folder, name)
		if exists(path) {
			return true
		}
		if filepath.Ext(path) == "" {
			for _, ext := range imageExtensions {
				if exists(path + ext) {
					return true
				}
			}
		}
	}
	return false
}

var bibHead = regexp.MustCompile(`@\s*([A-Za-z]+)\s*[{(]`)

// parseBib reads the entries of a .bib file into entries.
func parseBib(text string, entries map[string]bibEntry) {
	for at := 0; ; {
		loc := bibHead.FindStringSubmatchIndex(text[at:])
		if loc == nil {
			return
		}
		kind := strings.ToLower(text[at+loc[2] : at+loc[3]])
		open := at + loc[1] - 1
		end := closeOf(text, open)
		at = end
		if kind == "comment" || kind == "preamble" || kind == "string" {
			continue
		}
		body := text[open+1 : max(open+1, end-1)]
		comma := strings.IndexByte(body, ',')
		if comma < 0 {
			continue
		}
		e := bibEntry{key: strings.TrimSpace(body[:comma]), fields: map[string]string{}}
		for _, f := range splitFields(body[comma+1:]) {
			if eq := strings.IndexByte(f, '='); eq > 0 {
				name := strings.ToLower(strings.TrimSpace(f[:eq]))
				e.fields[name] = bibValue(f[eq+1:])
			}
		}
		entries[e.key] = e
	}
}

// closeOf is the offset after the brace or parenthesis that closes the one
// at open.
func closeOf(s string, open int) int {
	opener, closer := s[open], byte('}')
	if opener == '(' {
		closer = ')'
	}
	depth := 0
	for i := open; i < len(s); i++ {
		switch s[i] {
		case opener:
			depth++
		case closer:
			if depth--; depth == 0 {
				return i + 1
			}
		}
	}
	return len(s)
}

// splitFields splits an entry's fields at the commas outside braces and
// quotes.
func splitFields(s string) []string {
	var out []string
	depth, quoted, start := 0, false, 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '{':
			depth++
		case '}':
			depth--
		case '"':
			if depth == 0 {
				quoted = !quoted
			}
		case ',':
			if depth == 0 && !quoted {
				out = append(out, s[start:i])
				start = i + 1
			}
		}
	}
	return append(out, s[start:])
}

// bibValue is a field's text without its braces and quotes.
func bibValue(v string) string {
	v = strings.TrimSpace(v)
	v = strings.NewReplacer("{", "", "}", "", `"`, "").Replace(v)
	return strings.Join(strings.Fields(v), " ")
}

// authors is a short form of an entry's authors: "Knuth", "Knuth and
// Lamport", or "Knuth et al.".
func (e bibEntry) authors() string {
	var names []string
	for _, n := range strings.Split(e.fields["author"], " and ") {
		if n = strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(n, "and "), " and")); n != "" && n != "and" {
			names = append(names, n)
		}
	}
	if len(names) == 0 {
		return ""
	}
	last := func(n string) string {
		if before, _, ok := strings.Cut(n, ","); ok {
			return strings.TrimSpace(before)
		}
		f := strings.Fields(n)
		return f[len(f)-1]
	}
	switch len(names) {
	case 1:
		return last(names[0])
	case 2:
		return last(names[0]) + " and " + last(names[1])
	}
	return last(names[0]) + " et al."
}
