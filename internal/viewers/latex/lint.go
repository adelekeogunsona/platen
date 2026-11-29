package latex

import (
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/egoist/mygo/ui/editor"
)

var (
	labelKeys   = regexp.MustCompile(`\\label\s*\{([^}]+)\}`)
	bibitemKeys = regexp.MustCompile(`\\bibitem\s*(?:\[[^\]]*\])?\s*\{([^}]+)\}`)
	anyCommand  = regexp.MustCompile(`\\([A-Za-z]+)\*?`)
	refNames    = regexp.MustCompile(`^(?:ref|eqref|autoref|cref|Cref|pageref|nameref|vref)$`)
	citeNames   = regexp.MustCompile(`^(?:cite[a-z]*|Cite[a-z]*|parencite|textcite|Textcite|autocite|footcite|nocite)$`)
	fileNames   = regexp.MustCompile(`^(?:input|include|subfile|includegraphics|bibliography|addbibresource|lstinputlisting)$`)
	hasExt      = regexp.MustCompile(`\.\w+$`)
)

// keysOf is every key the pattern finds in texts.
func keysOf(re *regexp.Regexp, texts []string) map[string]bool {
	keys := map[string]bool{}
	for _, t := range texts {
		for _, m := range re.FindAllStringSubmatch(t, -1) {
			keys[strings.TrimSpace(m[1])] = true
		}
	}
	return keys
}

func (p *project) texts(s string) []string {
	out := []string{s}
	for _, t := range p.files {
		out = append(out, t)
	}
	return out
}

type problem = editor.Diagnostic

func lintError(from, to int, msg string) problem {
	return problem{Start: from, End: to, Severity: editor.SeverityError, Message: msg, Source: "Platen"}
}

func lintWarning(from, to int, msg string) problem {
	return problem{Start: from, End: to, Severity: editor.SeverityWarning, Message: msg, Source: "Platen"}
}

// lint finds the problems of a LaTeX source: unmatched environments and
// braces, references to labels and citations that do not exist, and files
// that do not exist.
func lint(src string, p *project, dir string) []problem {
	s := blankComments(src)
	var out []problem
	out = structure(s, out)
	out = bracePairs(s, out)
	out = references(s, p, dir, out)
	slices.SortStableFunc(out, func(a, b problem) int { return a.Start - b.Start })
	return out
}

type openEnv struct {
	name     string
	from, to int
}

// structure finds \begin with no \end, \end with no \begin, and an \end
// that closes another environment.
func structure(s string, out []problem) []problem {
	var envs []openEnv
	unclosed := func(e openEnv) {
		out = append(out, lintError(e.from, e.to, `\begin{`+e.name+`} has no \end{`+e.name+`}.`))
	}
	for i := 0; i < len(s); i++ {
		if s[i] != '\\' {
			continue
		}
		name, end := commandAt(s, i)
		if name == "verb" {
			i = skipVerb(s, end) - 1
			continue
		}
		if name != "begin" && name != "end" {
			i = max(i, end-1)
			continue
		}
		if j := skipSpace(s, end); j >= len(s) || s[j] != '{' {
			continue
		}
		a := readArg(s, end)
		env := strings.TrimSpace(a.text)
		if name == "begin" {
			if rawEnvironments[env] {
				close := strings.Index(s[a.end:], `\end{`+env+`}`)
				if close < 0 {
					out = append(out, lintError(i, a.end, `\begin{`+env+`} has no \end{`+env+`}.`))
					i = len(s) - 1
				} else {
					i = a.end + close + len(env) + 5
				}
				continue
			}
			envs = append(envs, openEnv{env, i, a.end})
		} else {
			k := len(envs) - 1
			for k >= 0 && envs[k].name != env {
				k--
			}
			if k < 0 {
				out = append(out, lintError(i, a.end, `\end{`+env+`} has no \begin{`+env+`}.`))
			} else {
				for _, e := range envs[k+1:] {
					unclosed(e)
				}
				envs = envs[:k]
			}
		}
		i = a.end - 1
	}
	for _, e := range envs {
		unclosed(e)
	}
	return out
}

// bracePairs finds braces that never close, and closing braces with no
// opening brace.
func bracePairs(s string, out []problem) []problem {
	var open []int
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\\':
			name, end := commandAt(s, i)
			switch {
			case name == "verb":
				i = skipVerb(s, end) - 1
			case name == "begin" && rawEnvironments[strings.TrimSpace(readArg(s, end).text)]:
				env := strings.TrimSpace(readArg(s, end).text)
				if close := strings.Index(s[end:], `\end{`+env+`}`); close < 0 {
					i = len(s) - 1
				} else {
					i = end + close + len(env) + 5
				}
			default:
				i = max(i, end-1)
			}
		case '{':
			open = append(open, i)
		case '}':
			if len(open) == 0 {
				out = append(out, lintError(i, i+1, "This } has no opening {."))
			} else {
				open = open[:len(open)-1]
			}
		}
	}
	for _, at := range open[max(0, len(open)-20):] {
		out = append(out, lintError(at, at+1, "This { has no closing }."))
	}
	return out
}

// references finds \ref keys with no \label, \cite keys with no entry,
// and files that do not exist.
func references(s string, p *project, dir string, out []problem) []problem {
	texts := p.texts(s)
	labels := keysOf(labelKeys, texts)
	items := keysOf(bibitemKeys, texts)
	checkCites := len(p.bib) > 0 || len(items) > 0
	for at := 0; at < len(s); {
		loc := anyCommand.FindStringSubmatchIndex(s[at:])
		if loc == nil {
			break
		}
		name := s[at+loc[2] : at+loc[3]]
		next := at + loc[1]
		at = next
		isRef, isCite, isFile := refNames.MatchString(name), citeNames.MatchString(name), fileNames.MatchString(name)
		if !isRef && !isCite && !isFile {
			continue
		}
		for o, ok := readOptional(s, next); ok; o, ok = readOptional(s, next) {
			next = o.end
		}
		j := skipSpace(s, next)
		if j >= len(s) || s[j] != '{' || j-next > 64 {
			continue
		}
		a := readArg(s, next)
		start := j + 1
		offset := 0
		for raw := range strings.SplitSeq(a.text, ",") {
			key := strings.TrimSpace(raw)
			from := start + offset + strings.Index(raw, key)
			offset += len(raw) + 1
			if key == "" {
				continue
			}
			to := from + len(key)
			if isRef && !labels[key] {
				out = append(out, lintWarning(from, to, `No \label{`+key+`} in the document.`))
			}
			if _, ok := p.bib[key]; isCite && key != "*" && checkCites && !ok && !items[key] {
				out = append(out, lintWarning(from, to, "No bibliography entry has the key "+key+"."))
			}
			if isFile && dir != "" && missingFile(p, dir, name, key) {
				out = append(out, lintError(from, to, "The file "+key+" does not exist."))
			}
		}
		at = a.end
	}
	return out
}

func missingFile(p *project, dir, name, key string) bool {
	ext := ".tex"
	switch name {
	case "bibliography":
		ext = ".bib"
	case "includegraphics", "lstinputlisting", "addbibresource":
		ext = ""
	}
	path := key
	if ext != "" && !strings.HasSuffix(key, ext) && !(ext == ".tex" && hasExt.MatchString(key)) {
		path += ext
	}
	return p.missing[resolve(dir, path)]
}

var (
	mathSpans   = regexp.MustCompile(`(?s)\$\$.*?\$\$|\$(?:\\.|[^$\\])*\$|\\\[.*?\\\]|\\\(.*?\\\)`)
	mathEnvs    = regexp.MustCompile(`(?s)\\begin\{(equation|align|gather|multline|alignat|flalign|eqnarray|displaymath|math|verbatim|lstlisting|minted|tikzpicture)(\*?)\}.*?\\end\{(equation|align|gather|multline|alignat|flalign|eqnarray|displaymath|math|verbatim|lstlisting|minted|tikzpicture)\*?\}`)
	argCommands = regexp.MustCompile(`\\(?:label|ref|eqref|cref|Cref|autoref|pageref|cite[a-z]*|parencite|textcite|includegraphics|input|include|usepackage|bibliography\w*|addbibresource|begin|end|documentclass|url|hypersetup|vspace|hspace|setlength)\*?(?:\[[^\]]*\])*(?:\{[^}]*\})?`)
	commandWord = regexp.MustCompile(`\\[A-Za-z@]+\*?`)
)

// countWords counts the words of the running text: commands, math,
// labels and the preamble are left out.
func countWords(src string) int {
	s := blankComments(src)
	if begin := strings.Index(s, `\begin{document}`); begin >= 0 {
		s = s[begin:]
	}
	s = mathSpans.ReplaceAllString(s, " ")
	s = mathEnvs.ReplaceAllString(s, " ")
	s = argCommands.ReplaceAllString(s, " ")
	s = commandWord.ReplaceAllString(s, " ")
	n, in := 0, false
	rs := []rune(s)
	for i, r := range rs {
		word := unicode.IsLetter(r) || unicode.IsNumber(r)
		joint := (r == '\'' || r == '’' || r == '-') && in && i+1 < len(rs) && (unicode.IsLetter(rs[i+1]) || unicode.IsNumber(rs[i+1]))
		switch {
		case word && !in:
			n++
			in = true
		case !word && !joint:
			in = false
		}
	}
	return n
}
