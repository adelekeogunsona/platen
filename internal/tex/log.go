package tex

import (
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// Problem is an error or warning from a TeX run, at a line of a source
// file.
type Problem struct {
	// File is the absolute path of the source file, or "" for the edited
	// document.
	File     string
	Line     int
	Message  string
	Severity string
}

var (
	fileLineError = regexp.MustCompile(`^(.+?\.[A-Za-z]+):(\d+): (.+)$`)
	bangError     = regexp.MustCompile(`^! (.+)$`)
	contextLine   = regexp.MustCompile(`^l\.(\d+) (.*)$`)
	warningStart  = regexp.MustCompile(`^(?:LaTeX|Package (\S+)|Class (\S+)) Warning: (.*)$`)
	onInputLine   = regexp.MustCompile(`\s*on input line (\d+)\.?`)
	fileOpen      = regexp.MustCompile(`^\(("?)((?:\.{0,2}/|[A-Za-z]:|[A-Za-z0-9_-]+/)?[^\s()"]*\.[A-Za-z]+)`)
	lastCommand   = regexp.MustCompile(`\\[A-Za-z@]+\*?$`)
)

// parseLog reads the errors and warnings of a TeX log written with
// -file-line-error and max_print_line=1000. cwd is the folder TeX ran in,
// and main is the source file that stands for the edited document.
func parseLog(text, cwd, main string) []Problem {
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	var stack []string
	current := func() string {
		if len(stack) == 0 {
			return main
		}
		return stack[len(stack)-1]
	}
	resolve := func(path string) string {
		path = strings.Trim(path, `"`)
		if !filepath.IsAbs(path) {
			path = filepath.Join(cwd, path)
		}
		if filepath.Clean(path) == filepath.Clean(main) {
			return ""
		}
		return filepath.Clean(path)
	}
	seen := map[Problem]bool{}
	var problems []Problem
	add := func(p Problem) {
		p.Message = strings.TrimSpace(p.Message)
		if p.Line < 1 || p.Message == "" || seen[p] {
			return
		}
		seen[p] = true
		problems = append(problems, p)
	}
	// detail reads the l.N line after an error: its line number, and the
	// command an undefined control sequence error stopped at.
	detail := func(i int, message string) (int, string) {
		for j := i + 1; j < len(lines) && j <= i+8; j++ {
			if m := contextLine.FindStringSubmatch(lines[j]); m != nil {
				n, _ := strconv.Atoi(m[1])
				if strings.HasPrefix(message, "Undefined control sequence") {
					if cmd := lastCommand.FindString(strings.TrimSpace(m[2])); cmd != "" {
						message = "Undefined control sequence " + cmd
					}
				}
				return n, message
			}
		}
		return 0, message
	}

	for i := 0; i < len(lines); i++ {
		line := lines[i]
		if m := fileLineError.FindStringSubmatch(line); m != nil && !strings.Contains(m[1], " ") {
			n, _ := strconv.Atoi(m[2])
			_, message := detail(i, m[3])
			add(Problem{File: resolve(m[1]), Line: n, Message: message, Severity: "error"})
			continue
		}
		if m := bangError.FindStringSubmatch(line); m != nil {
			n, message := detail(i, m[1])
			add(Problem{File: resolve(current()), Line: n, Message: message, Severity: "error"})
			continue
		}
		if m := warningStart.FindStringSubmatch(line); m != nil {
			message := m[3]
			// Continuation lines start with the package name in
			// parentheses, or with spaces for LaTeX itself.
			name := m[1] + m[2]
			for i+1 < len(lines) {
				next := lines[i+1]
				trimmed := strings.TrimSpace(next)
				if trimmed == "" || !(strings.HasPrefix(next, "("+name+")") || (name == "" && strings.HasPrefix(next, " "))) {
					break
				}
				message += " " + strings.TrimSpace(strings.TrimPrefix(trimmed, "("+name+")"))
				i++
			}
			if lm := onInputLine.FindStringSubmatch(message); lm != nil {
				n, _ := strconv.Atoi(lm[1])
				message = onInputLine.ReplaceAllString(message, "")
				message = strings.TrimSuffix(strings.TrimSpace(message), ",")
				add(Problem{File: resolve(current()), Line: n, Message: message, Severity: "warning"})
			}
			continue
		}
		// Follow the files that TeX opens and closes, so a warning knows
		// which file its input line belongs to.
		for j := 0; j < len(line); j++ {
			switch line[j] {
			case '(':
				if m := fileOpen.FindStringSubmatch(line[j:]); m != nil {
					stack = append(stack, m[2])
					j += len(m[0]) - 1
				} else {
					stack = append(stack, current())
				}
			case ')':
				if len(stack) > 0 {
					stack = stack[:len(stack)-1]
				}
			}
		}
	}
	return problems
}
