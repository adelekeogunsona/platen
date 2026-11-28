// Package desktop connects Platen to the system: it opens links in the
// browser and files in their default apps, reads the files of a launch,
// lists fonts and printers, prints, and sets the default apps.
package desktop

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/egoist/mygo"
)

// Desktop is what the shell asks of the system.
type Desktop struct {
	mu     sync.Mutex
	launch []string

	readyOnce sync.Once
}

// New returns the desktop service with the files of the launch command
// line.
func New(args []string, wd string) *Desktop {
	return &Desktop{launch: PathArgs(args, wd)}
}

// LaunchPaths returns the files Platen was started with, once.
func (d *Desktop) LaunchPaths() []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	paths := d.launch
	d.launch = []string{}
	if paths == nil {
		paths = []string{}
	}
	return paths
}

// Ready tells that the window shows its first content: the empty screen, or
// the file Platen was started with. Under PLATEN_BENCH it prints a line the
// benchmarks wait for.
func (d *Desktop) Ready() {
	d.readyOnce.Do(func() {
		if os.Getenv("PLATEN_BENCH") != "" {
			fmt.Println(BenchReadyLine)
		}
	})
}

// BenchReadyLine is what Ready prints for the benchmarks.
const BenchReadyLine = "platen-bench: ready"

// OpenExternal opens an http or https URL in the default browser.
func (d *Desktop) OpenExternal(rawURL string) error {
	u, err := url.Parse(rawURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return errors.New("Platen opens only http and https links.")
	}
	return mygo.Shell.OpenExternal(u.String())
}

// OpenPath opens a file with the system's default app for its type.
func (d *Desktop) OpenPath(path string) error {
	if !filepath.IsAbs(path) {
		return errors.New("Platen opens files by their full path.")
	}
	return mygo.Shell.OpenPath(path)
}

// ShowInFolder reveals a file in the file manager.
func (d *Desktop) ShowInFolder(path string) error {
	if !filepath.IsAbs(path) {
		return errors.New("Platen shows files by their full path.")
	}
	mygo.Shell.ShowItemInFolder(path)
	return nil
}

// PathArgs returns the command line arguments that name existing regular
// files, as absolute paths. Relative paths resolve against wd, and file://
// URLs from launchers become paths.
func PathArgs(args []string, wd string) []string {
	paths := []string{}
	for _, a := range args {
		if strings.HasPrefix(a, "-") {
			continue
		}
		p := a
		if u, err := url.Parse(a); err == nil && u.Scheme == "file" {
			p = filepath.FromSlash(u.Path)
		}
		if !filepath.IsAbs(p) {
			p = filepath.Join(wd, p)
		}
		if info, err := os.Stat(p); err == nil && info.Mode().IsRegular() {
			paths = append(paths, filepath.Clean(p))
		}
	}
	return paths
}
