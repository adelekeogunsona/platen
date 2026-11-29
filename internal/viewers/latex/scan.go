package latex

import "strings"

// arg is a command argument's text and the offset after it.
type arg struct {
	text string
	end  int
}

func isLetter(c byte) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '@' }

func isSpace(c byte) bool { return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f' }

func skipSpace(s string, i int) int {
	for i < len(s) && isSpace(s[i]) {
		i++
	}
	return i
}

// commandAt is the name of the command at s[i] == '\\': a run of letters,
// or one other character, and the offset after it.
func commandAt(s string, i int) (string, int) {
	j := i + 1
	if j >= len(s) {
		return "", j
	}
	if !isLetter(s[j]) {
		return s[j : j+1], j + 1
	}
	for j < len(s) && isLetter(s[j]) {
		j++
	}
	return s[i+1 : j], j
}

// matchBrace is the offset of the brace that closes the group opened at
// i, or the end of s.
func matchBrace(s string, i int) int {
	depth := 0
	for j := i; j < len(s); j++ {
		switch s[j] {
		case '\\':
			j++
		case '{':
			depth++
		case '}':
			if depth--; depth == 0 {
				return j
			}
		}
	}
	return len(s)
}

// readArg reads a braced group, or one token, as a command argument.
func readArg(s string, i int) arg {
	i = skipSpace(s, i)
	switch {
	case i >= len(s):
		return arg{"", len(s)}
	case s[i] == '{':
		end := matchBrace(s, i)
		return arg{s[i+1 : end], min(len(s), end+1)}
	case s[i] == '\\':
		_, end := commandAt(s, i)
		return arg{s[i:end], end}
	}
	return arg{s[i : i+1], i + 1}
}

// readOptional reads an optional [argument], or reports false when the
// next token is not a bracket.
func readOptional(s string, i int) (arg, bool) {
	j := skipSpace(s, i)
	if j >= len(s) || s[j] != '[' {
		return arg{}, false
	}
	depth := 0
	for k := j + 1; k < len(s); k++ {
		switch s[k] {
		case '\\':
			k++
		case '{':
			depth++
		case '}':
			depth--
		case ']':
			if depth == 0 {
				return arg{s[j+1 : k], k + 1}, true
			}
		}
	}
	return arg{}, false
}

// rawEnvironments hold raw text: % and backslashes in them are content.
var rawEnvironments = map[string]bool{"verbatim": true, "verbatim*": true, "Verbatim": true, "lstlisting": true, "minted": true, "comment": true}

// findEnd is where the body of an environment that starts at from ends,
// and the offset after its \end, nested environments of the same name
// skipped.
func findEnd(s string, from int, env string) (bodyEnd, end int) {
	open, close := `\begin{`+env+`}`, `\end{`+env+`}`
	depth, i := 1, from
	for {
		c := strings.Index(s[i:], close)
		if c < 0 {
			return len(s), len(s)
		}
		c += i
		if o := strings.Index(s[i:], open); o >= 0 && o+i < c {
			depth++
			i += o + len(open)
			continue
		}
		if depth--; depth == 0 {
			return c, c + len(close)
		}
		i = c + len(close)
	}
}

// skipVerb is the offset after the \verb whose name ends at end.
func skipVerb(s string, end int) int {
	at := end
	if at < len(s) && s[at] == '*' {
		at++
	}
	if at >= len(s) {
		return len(s)
	}
	close := strings.IndexByte(s[at+1:], s[at])
	if close < 0 {
		return len(s)
	}
	return at + 1 + close + 1
}

// blankComments blanks comments with spaces, so offsets and lines stay as
// in the source. Raw environments and \verb keep their % characters.
func blankComments(src string) string {
	var out strings.Builder
	copied := 0
	for i := 0; i < len(src); i++ {
		switch src[i] {
		case '\\':
			if strings.HasPrefix(src[i:], `\begin{`) {
				if close := strings.IndexByte(src[i:], '}'); close > 0 && rawEnvironments[src[i+7:i+close]] {
					_, end := findEnd(src, i+close+1, src[i+7:i+close])
					i = end - 1
					continue
				}
			}
			if strings.HasPrefix(src[i:], `\verb`) && (i+5 >= len(src) || !isLetter(src[i+5])) {
				i = skipVerb(src, i+5) - 1
				continue
			}
			i++
		case '%':
			end := strings.IndexByte(src[i:], '\n')
			if end < 0 {
				end = len(src)
			} else {
				end += i
			}
			out.WriteString(src[copied:i])
			out.WriteString(strings.Repeat(" ", end-i))
			copied = end
			i = end - 1
		}
	}
	if copied == 0 {
		return src
	}
	out.WriteString(src[copied:])
	return out.String()
}
