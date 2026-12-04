// Package tex compiles LaTeX documents to PDF with the TeX distribution
// installed on the system, reads the errors of the run, and maps between
// source lines and PDF positions through SyncTeX.
package tex

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
)

// Tex compiles TeX documents with the system's distribution.
type Tex struct {
	mu   sync.Mutex
	jobs map[string]*job
}

// job is the build folder of one document, and its running compile.
type job struct {
	mu     sync.Mutex
	dir    string
	cancel context.CancelFunc
	run    int
	sync   *syncData
	// syncPath is the SyncTeX file that sync was read from, and syncTime
	// its modification time.
	syncPath string
	syncTime time.Time
	// citations is the \citation and \bibdata part of the last .aux file,
	// so BibTeX runs only when the citations change.
	citations string
	cwd, main string
}

func New() *Tex {
	return &Tex{jobs: map[string]*job{}}
}

// Status describes the TeX distribution that Platen found.
type Status struct {
	Found bool
	// Distribution is the version line of the main program, such as
	// "pdfTeX 3.141592653-2.6-1.40.26 (TeX Live 2024/Debian)".
	Distribution string
	// Folder holds the TeX programs.
	Folder   string
	Engines  []string
	Latexmk  bool
	Tectonic bool
}

// Status looks for TeX programs in folder, on PATH, and in the folders TeX
// distributions install to.
func (t *Tex) Status(folder string) Status {
	tools := findTools(folder)
	s := Status{Engines: []string{}, Latexmk: tools.latexmk != "", Tectonic: tools.tectonic != ""}
	for _, engine := range []string{"pdflatex", "xelatex", "lualatex"} {
		if path, ok := tools.engines[engine]; ok {
			s.Engines = append(s.Engines, engine)
			if s.Folder == "" {
				s.Folder = filepath.Dir(path)
				s.Distribution = versionOf(path)
			}
		}
	}
	if s.Folder == "" && tools.tectonic != "" {
		s.Folder = filepath.Dir(tools.tectonic)
		s.Distribution = versionOf(tools.tectonic)
	}
	s.Found = s.Folder != ""
	return s
}

// CompileRequest is a document to compile.
type CompileRequest struct {
	// Key names the document's build folder: its path, or an id for an
	// untitled document.
	Key string
	// Path is the document's file, or "" for an untitled document.
	Path string
	// Text is the document with unsaved edits.
	Text string
	// Engine is auto, pdflatex, xelatex or lualatex.
	Engine string
	// Folder holds the TeX programs; "" searches for them.
	Folder string
}

// CompileResult is the outcome of a compile.
type CompileResult struct {
	// PDF is the path of the compiled PDF file, or "" when TeX wrote none.
	PDF string
	// Engine is the program that ran: pdflatex, xelatex, lualatex or tectonic.
	Engine   string
	Problems []Problem
	// Canceled is true when a later compile of the document replaced this one.
	Canceled bool
	Millis   int64
}

var (
	programComment = regexp.MustCompile(`(?im)^\s*%\s*!\s*TeX\s+(?:TS-)?program\s*=\s*([A-Za-z]+)`)
	needsUnicode   = regexp.MustCompile(`\\usepackage\s*(?:\[[^\]]*\])?\s*\{[^}]*\b(?:fontspec|unicode-math|polyglossia|xeCJK|xltxtra)\b`)
	needsLua       = regexp.MustCompile(`\\(?:directlua|luaexec)\b|\\usepackage\s*(?:\[[^\]]*\])?\s*\{[^}]*\b(?:luacode|luatexbase|luaotfload)\b`)
	includes       = regexp.MustCompile(`\\include\s*\{([^}]+)\}`)
	auxCitations   = regexp.MustCompile(`(?m)^\\(?:citation|bibdata|bibstyle)\{.*\}$`)
)

// engineFor picks the engine: a "% !TEX program" comment, then the
// preference, then the packages that need XeLaTeX or LuaLaTeX.
func engineFor(text, preference string) string {
	if m := programComment.FindStringSubmatch(text); m != nil {
		switch strings.ToLower(m[1]) {
		case "xelatex", "xetex":
			return "xelatex"
		case "lualatex", "luatex", "luahblatex":
			return "lualatex"
		case "pdflatex", "latex", "pdftex":
			return "pdflatex"
		case "tectonic":
			return "tectonic"
		}
	}
	switch preference {
	case "pdflatex", "xelatex", "lualatex":
		return preference
	}
	if needsLua.MatchString(text) {
		return "lualatex"
	}
	if needsUnicode.MatchString(text) {
		return "xelatex"
	}
	return "pdflatex"
}

// stemOf is the job name of a document: its file name with letters,
// digits, - and _ only, so TeX reads it as one word.
func stemOf(path string) string {
	name := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	stem := strings.Map(func(r rune) rune {
		if r == '-' || r == '_' || r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' {
			return r
		}
		return '_'
	}, name)
	if stem == "" || path == "" {
		return "document"
	}
	return stem
}

func (t *Tex) jobFor(key string) (*job, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if j := t.jobs[key]; j != nil {
		return j, nil
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		cache = os.TempDir()
	}
	sum := sha256.Sum256([]byte(key))
	dir := filepath.Join(cache, "platen", "tex", hex.EncodeToString(sum[:8]))
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("Platen could not make a build folder: %w", err)
	}
	j := &job{dir: dir}
	t.jobs[key] = j
	return j, nil
}

// Compile writes the document's text into its build folder and compiles it
// in the document's own folder, so \input files, images and .bib files
// resolve from there. A compile of the same document replaces a running one.
func (t *Tex) Compile(req CompileRequest) (CompileResult, error) {
	start := time.Now()
	j, err := t.jobFor(req.Key)
	if err != nil {
		return CompileResult{}, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	j.mu.Lock()
	if j.cancel != nil {
		j.cancel()
	}
	j.cancel = cancel
	j.run++
	run := j.run
	j.mu.Unlock()

	result, err := t.compile(ctx, j, req)
	result.Millis = time.Since(start).Milliseconds()
	j.mu.Lock()
	if j.run != run {
		result = CompileResult{Canceled: true}
		err = nil
	} else {
		j.cancel = nil
	}
	j.mu.Unlock()
	return result, err
}

func (t *Tex) compile(ctx context.Context, j *job, req CompileRequest) (CompileResult, error) {
	tools := findTools(req.Folder)
	engine := engineFor(req.Text, req.Engine)
	if engine != "tectonic" && tools.engines[engine] == "" {
		switch {
		case tools.tectonic != "":
			engine = "tectonic"
		default:
			if len(tools.engines) == 0 {
				return CompileResult{}, errors.New("Platen found no TeX programs. Install TeX Live, MiKTeX, TinyTeX or Tectonic, or choose its folder in Preferences.")
			}
			return CompileResult{}, fmt.Errorf("Platen found no %s. Install it with your TeX distribution, or pick another engine.", engine)
		}
	}
	if engine == "tectonic" && tools.tectonic == "" {
		return CompileResult{}, errors.New("Platen found no tectonic program.")
	}

	cwd := j.dir
	if req.Path != "" {
		cwd = filepath.Dir(req.Path)
	}
	stem := stemOf(req.Path)
	main := filepath.Join(j.dir, stem+".tex")
	if err := os.WriteFile(main, []byte(req.Text), 0o600); err != nil {
		return CompileResult{}, err
	}
	// \include writes an .aux file per included file, in a matching
	// subfolder of the build folder.
	for _, m := range includes.FindAllStringSubmatch(req.Text, -1) {
		if sub := filepath.Dir(strings.TrimSpace(m[1])); sub != "." && !filepath.IsAbs(sub) && !strings.HasPrefix(sub, "..") {
			os.MkdirAll(filepath.Join(j.dir, sub), 0o700)
		}
	}
	j.mu.Lock()
	j.cwd, j.main = cwd, main
	j.mu.Unlock()

	pdf := filepath.Join(j.dir, stem+".pdf")
	var before time.Time
	if info, err := os.Stat(pdf); err == nil {
		before = info.ModTime()
	}
	env := texEnv(cwd)
	result := CompileResult{Engine: engine}
	var logText string
	var err error
	switch {
	case engine == "tectonic":
		logText, err = runTectonic(ctx, tools.tectonic, j.dir, cwd, main, env)
	case tools.latexmk != "":
		logText, err = runLatexmk(ctx, tools.latexmk, engine, j.dir, cwd, main, stem, env)
	default:
		logText, err = t.runPasses(ctx, j, tools, engine, cwd, main, stem, env)
	}
	if ctx.Err() != nil {
		return CompileResult{Canceled: true}, nil
	}
	if err != nil && logText == "" {
		return result, err
	}
	result.Problems = parseLog(logText, cwd, main)
	if result.Problems == nil {
		result.Problems = []Problem{}
	}
	if info, statErr := os.Stat(pdf); statErr == nil && !info.ModTime().Equal(before) && info.Size() > 0 {
		result.PDF, err = publish(j, pdf)
		if err != nil {
			return result, err
		}
	}
	return result, nil
}

// texEnv lets TeX, BibTeX and Biber find files of the document's folder,
// and keeps log lines whole for parseLog.
func texEnv(cwd string) []string {
	env := os.Environ()
	for _, name := range []string{"TEXINPUTS", "BIBINPUTS", "BSTINPUTS"} {
		// The trailing separator keeps the distribution's own folders.
		env = append(env, name+"="+cwd+string(os.PathListSeparator)+os.Getenv(name))
	}
	return append(env, "max_print_line=1000", "error_line=254", "half_error_line=238")
}

func command(ctx context.Context, dir string, env []string, name string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	cmd.Env = env
	cmd.Stdin = nil
	killGroup(cmd)
	return cmd
}

// runPasses runs the engine, then BibTeX or Biber when the citations
// change, then the engine again while TeX asks for a rerun.
func (t *Tex) runPasses(ctx context.Context, j *job, tools tools, engine, cwd, main, stem string, env []string) (string, error) {
	args := []string{"-interaction=nonstopmode", "-file-line-error", "-synctex=1", "-output-directory=" + j.dir, "-jobname=" + stem, main}
	logPath := filepath.Join(j.dir, stem+".log")
	pass := func() (string, error) {
		err := command(ctx, cwd, env, tools.engines[engine], args...).Run()
		data, readErr := os.ReadFile(logPath)
		if readErr != nil {
			return "", errors.Join(err, readErr)
		}
		return string(data), nil
	}
	logText, err := pass()
	if err != nil || ctx.Err() != nil {
		return logText, err
	}
	ranBibliography := false
	aux, _ := os.ReadFile(filepath.Join(j.dir, stem+".aux"))
	citations := strings.Join(auxCitations.FindAllString(string(aux), -1), "\n")
	bcf := filepath.Join(j.dir, stem+".bcf")
	if _, statErr := os.Stat(bcf); statErr == nil && tools.biber != "" {
		if data, _ := os.ReadFile(bcf); j.swapCitations(string(data)) {
			command(ctx, j.dir, env, tools.biber, "--input-directory", cwd, stem).Run()
			ranBibliography = true
		}
	} else if strings.Contains(citations, `\bibdata`) && tools.bibtex != "" && j.swapCitations(citations) {
		command(ctx, j.dir, env, tools.bibtex, stem).Run()
		ranBibliography = true
	}
	if ranBibliography && ctx.Err() != nil {
		// The bibliography of a canceled compile may be half written, so the
		// next compile runs BibTeX or Biber again.
		j.swapCitations("")
	}
	for n := 0; n < 3 && ctx.Err() == nil; n++ {
		if !ranBibliography && !needsRerun(logText) {
			break
		}
		ranBibliography = false
		if logText, err = pass(); err != nil {
			return logText, err
		}
	}
	return logText, nil
}

// swapCitations stores the citations of a compile and reports whether they
// differ from the last stored ones.
func (j *job) swapCitations(citations string) bool {
	j.mu.Lock()
	defer j.mu.Unlock()
	if citations == j.citations {
		return false
	}
	j.citations = citations
	return true
}

var rerun = regexp.MustCompile(`Rerun to get|Label\(s\) may have changed|Please rerun LaTeX|rerun LaTeX`)

func needsRerun(log string) bool {
	return rerun.MatchString(log)
}

func runLatexmk(ctx context.Context, latexmk, engine, dir, cwd, main, stem string, env []string) (string, error) {
	mode := map[string]string{"pdflatex": "-pdf", "xelatex": "-pdfxe", "lualatex": "-pdflua"}[engine]
	cmd := command(ctx, cwd, env, latexmk, mode, "-interaction=nonstopmode", "-file-line-error", "-synctex=1", "-outdir="+dir, "-jobname="+stem, main)
	cmd.Stdout, cmd.Stderr = io.Discard, io.Discard
	err := cmd.Run()
	data, readErr := os.ReadFile(filepath.Join(dir, stem+".log"))
	if readErr != nil {
		return "", errors.Join(err, readErr)
	}
	return string(data), nil
}

func runTectonic(ctx context.Context, tectonic, dir, cwd, main string, env []string) (string, error) {
	var stderr bytes.Buffer
	cmd := command(ctx, cwd, env, tectonic, "-X", "compile", "--synctex", "--keep-logs", "--keep-intermediates", "--outdir", dir, "-Z", "search-path="+cwd, main)
	cmd.Stderr = &stderr
	err := cmd.Run()
	stem := strings.TrimSuffix(filepath.Base(main), ".tex")
	data, _ := os.ReadFile(filepath.Join(dir, stem+".log"))
	// Tectonic prints its own error lines as "error: file:line: message".
	text := string(data) + "\n" + strings.NewReplacer("error: ", "", "warning: ", "").Replace(stderr.String())
	if err != nil && len(data) == 0 && stderr.Len() == 0 {
		return "", err
	}
	return text, nil
}

// publish copies the compiled PDF to a file of its own, so the next compile
// can write its PDF while the viewer still reads this one. It keeps the
// previous copy and deletes older ones.
func publish(j *job, pdf string) (string, error) {
	data, err := os.ReadFile(pdf)
	if err != nil {
		return "", err
	}
	j.mu.Lock()
	n := j.run
	j.mu.Unlock()
	path := filepath.Join(j.dir, fmt.Sprintf("view-%d.pdf", n))
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return "", err
	}
	copies, _ := filepath.Glob(filepath.Join(j.dir, "view-*.pdf"))
	for _, file := range copies {
		var k int
		if _, err := fmt.Sscanf(filepath.Base(file), "view-%d.pdf", &k); err == nil && k < n-1 {
			os.Remove(file)
		}
	}
	return path, nil
}

// syncFiles are the files of a job's last compile that SyncTeX lookups
// read.
type syncFiles struct {
	dir, cwd, main string
}

func (t *Tex) syncOf(key string) (syncFiles, *syncData, error) {
	t.mu.Lock()
	j := t.jobs[key]
	t.mu.Unlock()
	if j == nil {
		return syncFiles{}, nil, errors.New("Compile the document first.")
	}
	j.mu.Lock()
	f := syncFiles{dir: j.dir, cwd: j.cwd, main: j.main}
	j.mu.Unlock()
	if f.main == "" {
		return syncFiles{}, nil, errors.New("Compile the document first.")
	}
	stem := strings.TrimSuffix(filepath.Base(f.main), ".tex")
	path := filepath.Join(j.dir, stem+".synctex.gz")
	info, err := os.Stat(path)
	if err != nil {
		path = filepath.Join(j.dir, stem+".synctex")
		if info, err = os.Stat(path); err != nil {
			return syncFiles{}, nil, errors.New("This build has no SyncTeX data.")
		}
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.sync == nil || j.syncPath != path || !j.syncTime.Equal(info.ModTime()) {
		data, err := readSync(path)
		if err != nil {
			return syncFiles{}, nil, errors.New("Platen could not read the SyncTeX data.")
		}
		j.sync, j.syncPath, j.syncTime = data, path, info.ModTime()
	}
	return f, j.sync, nil
}

// Forward finds where a source line shows in the compiled PDF. file is ""
// for the edited document.
func (t *Tex) Forward(key, file string, line int) (*SyncPoint, error) {
	f, data, err := t.syncOf(key)
	if err != nil {
		return nil, err
	}
	path := f.main
	if file != "" {
		path = file
	}
	input := data.inputOf(path, f.cwd)
	if input == 0 {
		return nil, nil
	}
	point, ok := data.forward(input, line)
	if !ok {
		return nil, nil
	}
	return &point, nil
}

// Inverse finds the source line of a point on a page of the compiled PDF,
// in points from the page's top-left corner.
func (t *Tex) Inverse(key string, page int, x, y float64) (*SourceLine, error) {
	f, data, err := t.syncOf(key)
	if err != nil {
		return nil, err
	}
	input, line, ok := data.inverse(page, x, y)
	if !ok {
		return nil, nil
	}
	name := data.inputs[input]
	if !filepath.IsAbs(name) {
		name = filepath.Join(f.cwd, name)
	}
	name = filepath.Clean(name)
	if name == filepath.Clean(f.main) {
		name = ""
	} else if strings.HasPrefix(name, f.dir+string(filepath.Separator)) {
		// Files of the build folder, such as the .bbl file, have no source to show.
		return nil, nil
	}
	return &SourceLine{File: name, Line: line}, nil
}

// PickFolder asks the user for the folder that holds the TeX programs, and
// returns "" when the user cancels.
func (t *Tex) PickFolder(parent *mygo.Window) (string, error) {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent:    parent,
		Title:     "Choose the TeX folder",
		Directory: true,
	})
	if err != nil || len(paths) == 0 {
		return "", err
	}
	return paths[0], nil
}

// Close stops a running compile of the document and deletes its build folder.
func (t *Tex) Close(key string) {
	t.mu.Lock()
	j := t.jobs[key]
	delete(t.jobs, key)
	t.mu.Unlock()
	if j == nil {
		return
	}
	j.mu.Lock()
	if j.cancel != nil {
		j.cancel()
	}
	j.mu.Unlock()
	os.RemoveAll(j.dir)
}
