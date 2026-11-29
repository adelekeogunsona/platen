package latex

import (
	"os"
	"regexp"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui/editor"
)

var (
	headingLevels = map[string]int{"part": 0, "chapter": 1, "section": 2, "subsection": 3, "subsubsection": 4, "paragraph": 5, "subparagraph": 6}
	headingLine   = regexp.MustCompile(`^\s*\\(part|chapter|section|subsection|subsubsection|paragraph|subparagraph)\*?\s*[\[{]`)
	lists         = map[string]bool{"itemize": true, "enumerate": true, "description": true}
	argumentAt    = regexp.MustCompile(`\\([A-Za-z]+)\*?(?:\[[^\]]*\])*(?:\{[^{}]*\})?(?:\[[^\]]*\])*\{([^{}]*)$`)
	commandBefore = regexp.MustCompile(`\\[A-Za-z@]*\*?$`)
	defined       = regexp.MustCompile(`\\(?:(?:re)?newcommand|providecommand|DeclareMathOperator)\*?\s*\{?\s*\\([A-Za-z]+)`)
	definedEnvs   = regexp.MustCompile(`\\(?:newenvironment|newtheorem)\*?\s*\{([^{}]+)\}`)
	beginEnd      = regexp.MustCompile(`\\(begin|end)\s*\{([^{}]+)\}`)
	beginAtEnd    = regexp.MustCompile(`\\begin\{([^{}]+)\}(?:\[[^\]]*\]|\{[^{}]*\})*\s*$`)
	refCommands   = regexp.MustCompile(`^(?:ref|eqref|autoref|cref|Cref|pageref|nameref|vref|hyperref)$`)
	imageFiles    = regexp.MustCompile(`(?i)\.(?:png|jpe?g|pdf|svg|webp|gif|eps)$`)
	texFiles      = regexp.MustCompile(`(?i)\.tex$`)
	bibFile       = regexp.MustCompile(`(?i)\.bib$`)
	anyFile       = regexp.MustCompile(`.`)
)

// fileArg is the files a command takes, and the extension LaTeX adds when
// the path has none.
type fileArg struct {
	match *regexp.Regexp
	strip string
}

var fileArgs = map[string]fileArg{
	"input": {texFiles, ".tex"}, "include": {texFiles, ".tex"}, "subfile": {texFiles, ".tex"},
	"includegraphics": {imageFiles, ""}, "bibliography": {bibFile, ".bib"}, "addbibresource": {bibFile, ""},
	"lstinputlisting": {anyFile, ""}, "verbatiminput": {anyFile, ""},
}

// snippet turns a template with ${} and ${text} fields into an editor
// snippet, indenting each line after the first as the line it starts on.
func snippet(template, indent string) *editor.Snippet {
	var b strings.Builder
	n := 0
	for i := 0; i < len(template); i++ {
		ch := template[i]
		if ch == '$' && i+1 < len(template) && template[i+1] == '{' {
			end := strings.IndexByte(template[i:], '}')
			if end > 0 {
				n++
				def := template[i+2 : i+end]
				b.WriteString("${")
				b.WriteString(itoa(n))
				if def != "" {
					b.WriteByte(':')
					b.WriteString(escape(def))
				}
				b.WriteByte('}')
				i += end
				continue
			}
		}
		if ch == '\n' {
			b.WriteByte('\n')
			b.WriteString(escape(indent))
			continue
		}
		b.WriteString(escape(string(ch)))
	}
	s, err := editor.ParseSnippet(b.String())
	if err != nil {
		return nil
	}
	return s
}

func escape(s string) string {
	return strings.NewReplacer(`\`, `\\`, `$`, `\$`, `}`, `\}`).Replace(s)
}

func itoa(n int) string {
	if n < 10 {
		return string(rune('0' + n))
	}
	return itoa(n/10) + string(rune('0'+n%10))
}

// complete answers a completion request: commands after a backslash, and
// environments, labels, citations, packages and file names in the
// arguments of the commands that take them.
func (v *Viewer) complete(req editor.CompletionRequest) {
	st := v.ed.St
	buf := st.Buffer
	if req.Version != buf.Version() {
		return
	}
	pos := buf.Pos(req.Offset)
	line := buf.Line(pos.Line)
	before := line[:min(pos.Col, len(line))]
	lineStart := req.Offset - len(before)
	indent := before[:len(before)-len(strings.TrimLeft(before, " \t"))]
	if m := argumentAt.FindStringSubmatch(before); m != nil {
		command, text := m[1], m[2]
		word := text[strings.LastIndexAny(text, ", \t")+1:]
		from := req.Offset - len(word)
		doc := buf.String()
		var items []editor.Completion
		switch {
		case command == "begin" || command == "end":
			items = environmentItems(doc, req.Offset, command == "end", line[min(pos.Col, len(line)):], indent)
		case refCommands.MatchString(command):
			for key := range keysOf(labelKeys, v.proj.texts(doc)) {
				items = append(items, editor.Completion{Label: key, Kind: editor.CompletionVariable})
			}
		case citeNames.MatchString(command):
			for _, e := range v.proj.bib {
				detail := e.authors()
				if y := e.fields["year"]; y != "" {
					detail = strings.TrimPrefix(detail+", "+y, ", ")
				}
				items = append(items, editor.Completion{Label: e.key, Detail: detail, Documentation: e.fields["title"]})
			}
			for key := range keysOf(bibitemKeys, []string{doc}) {
				items = append(items, editor.Completion{Label: key})
			}
		case command == "usepackage" || command == "RequirePackage":
			for _, p := range packages {
				items = append(items, editor.Completion{Label: p, Kind: editor.CompletionModule})
			}
		default:
			if kind, ok := fileArgs[command]; ok && v.dir() != "" {
				folder := word[:strings.LastIndexByte(word, '/')+1]
				from += len(folder)
				items = fileItems(resolve(v.dir(), folder), kind)
			}
		}
		sortItems(items)
		st.ShowCompletions(from, items)
		return
	}
	typed := commandBefore.FindString(before)
	if typed == "" || (len(typed) < 2 && !req.Explicit) {
		return
	}
	st.ShowCompletions(lineStart+len(before)-len(typed), commandItems(buf.String(), indent))
}

func sortItems(items []editor.Completion) {
	slices.SortStableFunc(items, func(a, b editor.Completion) int { return strings.Compare(a.Label, b.Label) })
}

func commandItems(doc, indent string) []editor.Completion {
	own := map[string]bool{}
	items := make([]editor.Completion, 0, len(commands)+8)
	for _, cmd := range commands {
		own[cmd.name] = true
		it := editor.Completion{Label: `\` + cmd.name, Detail: cmd.detail, Kind: editor.CompletionKeyword}
		switch {
		case cmd.name == "begin" || cmd.name == "end":
			it.Snippet = snippet(`\`+cmd.name+"{${}}", indent)
		case cmd.snippet != "":
			it.Kind = editor.CompletionFunction
			it.Snippet = snippet(cmd.snippet, indent)
		}
		items = append(items, it)
	}
	for _, m := range defined.FindAllStringSubmatch(doc, -1) {
		if !own[m[1]] {
			own[m[1]] = true
			items = append(items, editor.Completion{Label: `\` + m[1], Detail: "Defined in this file", Kind: editor.CompletionVariable})
		}
	}
	return items
}

// openEnvironment is the environment open at pos, which \end{ offers first.
func openEnvironment(doc string, pos int) string {
	var stack []string
	for _, m := range beginEnd.FindAllStringSubmatch(doc[:pos], -1) {
		switch {
		case m[1] == "begin":
			stack = append(stack, m[2])
		case len(stack) > 0 && stack[len(stack)-1] == m[2]:
			stack = stack[:len(stack)-1]
		}
	}
	if len(stack) == 0 {
		return ""
	}
	return stack[len(stack)-1]
}

// environmentItems are the environments for \begin{, whose completion
// writes the body and the \end, and for \end{, the open one first. after
// is the rest of the line, whose closing brace a completion steps over.
func environmentItems(doc string, pos int, end bool, after, indent string) []editor.Completion {
	names := slices.Clone(environments)
	known := map[string]bool{}
	for _, e := range environments {
		known[e.name] = true
	}
	for _, m := range definedEnvs.FindAllStringSubmatch(doc, -1) {
		if !known[m[1]] {
			known[m[1]] = true
			names = append(names, environment{name: m[1]})
		}
	}
	closing := strings.HasPrefix(after, "}")
	open := ""
	if end {
		open = openEnvironment(doc, pos)
	}
	items := make([]editor.Completion, 0, len(names))
	for _, e := range names {
		it := editor.Completion{Label: e.name, Kind: editor.CompletionType}
		if end {
			if !closing {
				it.Insert = e.name + "}"
			}
			if e.name == open {
				it.FilterText = e.name
				it.Detail = "Open"
			}
		} else {
			body := e.body
			if body == "" && lists[e.name] {
				body = `\item `
			}
			tail := "}"
			if closing {
				tail = ""
			}
			it.Snippet = snippet(e.name+tail+e.args+"\n\t"+body+"${}\n"+`\end{`+e.name+"}", indent)
		}
		items = append(items, it)
	}
	if open != "" {
		slices.SortStableFunc(items, func(a, b editor.Completion) int {
			switch {
			case a.Label == open:
				return -1
			case b.Label == open:
				return 1
			}
			return 0
		})
	}
	return items
}

// fileItems lists a folder's subfolders and the files a command takes.
func fileItems(folder string, kind fileArg) []editor.Completion {
	entries, err := os.ReadDir(folder)
	if err != nil {
		return nil
	}
	var items []editor.Completion
	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		if e.IsDir() {
			items = append(items, editor.Completion{Label: name + "/", Kind: editor.CompletionModule})
			continue
		}
		if !kind.match.MatchString(name) {
			continue
		}
		it := editor.Completion{Label: name}
		if kind.strip != "" && strings.HasSuffix(strings.ToLower(name), kind.strip) {
			it.Label, it.Detail = name[:len(name)-len(kind.strip)], name
		}
		items = append(items, it)
	}
	return items
}

// closeEnvironment is Enter at the end of a \begin{env} line: it opens an
// indented line and closes the environment, unless it is closed already.
func (v *Viewer) closeEnvironment(st *editor.State) bool {
	if st.ReadOnly || len(st.Selections()) != 1 {
		return false
	}
	sel := st.Selection()
	if sel.Anchor != sel.Head {
		return false
	}
	buf := st.Buffer
	pos := buf.Pos(sel.Head)
	line := buf.Line(pos.Line)
	if strings.TrimSpace(line[pos.Col:]) != "" {
		return false
	}
	m := beginAtEnd.FindStringSubmatch(line[:pos.Col])
	if m == nil {
		return false
	}
	env := m[1]
	doc := buf.String()
	if strings.Count(doc, `\end{`+env+`}`) >= strings.Count(doc, `\begin{`+env+`}`) {
		return false
	}
	indent := line[:len(line)-len(strings.TrimLeft(line, " \t"))]
	unit := "\t"
	if !v.ed.Format.Tabs {
		unit = strings.Repeat(" ", max(v.ed.Format.Indent, 2))
	}
	body := indent + unit
	if lists[env] {
		body += `\item `
	}
	end := sel.Head + len(line) - pos.Col
	buf.Edit(editor.Edit{Start: sel.Head, End: end, Text: "\n" + body + "\n" + indent + `\end{` + env + "}"})
	at := sel.Head + 1 + len(body)
	st.Select(at, at)
	return true
}

// entry is a heading of the outline: its line, from 0, its depth from 0
// to 3, and its title.
type entry struct {
	line, depth int
	title       string
}

var titleNoise = regexp.MustCompile(`\\[A-Za-z@]+\*?|[{}$~]`)

// outline lists the document's headings.
func outline(buf *editor.Buffer) []entry {
	var out []entry
	type found struct {
		line, level int
		title       string
	}
	var all []found
	top := 9
	for i := range buf.LineCount() {
		text := buf.Line(i)
		if !strings.Contains(text, `\`) {
			continue
		}
		m := headingLine.FindStringSubmatchIndex(text)
		if m == nil {
			continue
		}
		rest := text[m[1]-1:]
		if rest[0] == '[' {
			if close := strings.IndexByte(rest, ']'); close >= 0 {
				rest = rest[close+1:]
			}
		}
		title := strings.Join(strings.Fields(titleNoise.ReplaceAllString(readArg(rest, 0).text, " ")), " ")
		if title == "" {
			title = "Untitled"
		}
		level := headingLevels[text[m[2]:m[3]]]
		top = min(top, level)
		all = append(all, found{i, level, title})
	}
	for _, f := range all {
		out = append(out, entry{f.line, min(3, f.level-top), f.title})
	}
	return out
}
