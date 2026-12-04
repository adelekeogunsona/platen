package tex

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"
)

// searchDirs are the folders where TeX distributions put their programs.
// A desktop launch has no PATH from the shell's startup files, so Platen
// looks in these folders as well as on PATH. Newer TeX Live years come first.
func searchDirs() []string {
	home, _ := os.UserHomeDir()
	if runtime.GOOS == "windows" {
		return windowsDirs(home)
	}
	var dirs []string
	for _, pattern := range []string{
		"/usr/local/texlive/*/bin/*",
		"/opt/texlive/*/bin/*",
		filepath.Join(home, "texlive/*/bin/*"),
		filepath.Join(home, ".TinyTeX/bin/*"),
		filepath.Join(home, "Library/TinyTeX/bin/*"),
	} {
		matches, _ := filepath.Glob(pattern)
		slices.Sort(matches)
		slices.Reverse(matches)
		dirs = append(dirs, matches...)
	}
	return append(dirs,
		filepath.Join(home, "bin"),
		filepath.Join(home, ".local/bin"),
		filepath.Join(home, ".cargo/bin"),
		"/usr/local/bin",
		"/usr/bin",
		"/Library/TeX/texbin",
		"/opt/homebrew/bin",
	)
}

// windowsDirs are the folders of TeX Live, MiKTeX and TinyTeX on Windows.
func windowsDirs(home string) []string {
	local, roaming := os.Getenv("LOCALAPPDATA"), os.Getenv("APPDATA")
	programs := os.Getenv("ProgramFiles")
	matches, _ := filepath.Glob(`C:\texlive\*\bin\*`)
	slices.Sort(matches)
	slices.Reverse(matches)
	return append(matches,
		filepath.Join(local, `Programs\MiKTeX\miktex\bin\x64`),
		filepath.Join(programs, `MiKTeX\miktex\bin\x64`),
		filepath.Join(roaming, `TinyTeX\bin\windows`),
		filepath.Join(home, `.cargo\bin`),
	)
}

// lookup finds the program name: in folder when the user set one, then on
// PATH, then in the usual TeX folders.
func lookup(folder, name string) string {
	if folder != "" {
		if path := program(folder, name); path != "" {
			return path
		}
	}
	if path, err := exec.LookPath(name); err == nil {
		return path
	}
	for _, dir := range searchDirs() {
		if path := program(dir, name); path != "" {
			return path
		}
	}
	return ""
}

// program is the path of the program name in dir, with the extension
// Windows gives programs, or "" when dir has none.
func program(dir, name string) string {
	path, err := exec.LookPath(filepath.Join(dir, name))
	if err != nil {
		return ""
	}
	return path
}

// tools are the TeX programs Platen uses, by name, with their paths.
type tools struct {
	engines  map[string]string
	latexmk  string
	bibtex   string
	biber    string
	tectonic string
}

func findTools(folder string) tools {
	t := tools{engines: map[string]string{}}
	for _, engine := range []string{"pdflatex", "xelatex", "lualatex"} {
		if path := lookup(folder, engine); path != "" {
			t.engines[engine] = path
		}
	}
	t.latexmk = lookup(folder, "latexmk")
	t.bibtex = lookup(folder, "bibtex")
	t.biber = lookup(folder, "biber")
	t.tectonic = lookup(folder, "tectonic")
	return t
}

// versions caches the first line of each program's --version output.
var versions sync.Map

// versionOf names the distribution of a TeX program, such as
// "pdfTeX 3.141592653-2.6-1.40.26 (TeX Live 2024/Debian)".
func versionOf(path string) string {
	if v, ok := versions.Load(path); ok {
		return v.(string)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, path, "--version").Output()
	line := ""
	if err == nil {
		line, _, _ = strings.Cut(strings.TrimSpace(string(out)), "\n")
	}
	versions.Store(path, line)
	return line
}
