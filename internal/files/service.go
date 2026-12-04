// Package files reads, saves, searches and watches the files that Platen
// shows.
package files

import (
	"context"
	"errors"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"

	"platen/internal/watch"
)

// FileInfo describes a file that a tab shows.
type FileInfo struct {
	Path string
	Name string
	// Dir is the folder of the file, with the home folder written as ~.
	Dir  string
	Kind Kind
	Size int64
	// ModTime is the last modification time in Unix milliseconds.
	ModTime  int64
	Writable bool
}

// FileChange tells that a watched file changed on disk. Exists is false
// once the file was removed.
type FileChange struct {
	Path    string
	Exists  bool
	Size    int64
	ModTime int64
}

// Files opens, watches and saves the files that the tabs show.
type Files struct {
	watcher *watch.Watcher
}

// New returns the file service. It calls onChange, on the watcher's
// goroutine, when a file opened with Open changes on disk.
func New(onChange func(FileChange)) *Files {
	return &Files{watcher: watch.New(func(path string) {
		change := FileChange{Path: path}
		if info, err := os.Stat(path); err == nil {
			change = FileChange{Path: path, Exists: true, Size: info.Size(), ModTime: info.ModTime().UnixMilli()}
		}
		onChange(change)
	})}
}

// WatchError is the error of Open and SaveAs when the file opened or saved
// but Platen cannot watch it, so its tab misses changes on disk.
type WatchError struct {
	Name string
	Err  error
}

func (e *WatchError) Error() string {
	return "Platen cannot watch " + e.Name + ", so its tab does not reload when the file changes on disk."
}

func (e *WatchError) Unwrap() error { return e.Err }

// Open describes the file at path and watches it for changes until Close.
// When the watch fails, it returns the file's info with a *WatchError.
func (s *Files) Open(path string) (FileInfo, error) {
	info, err := s.Info(path)
	if err != nil {
		return info, err
	}
	if err := s.watcher.Add(info.Path); err != nil {
		log.Printf("platen: watch %s: %v", info.Path, err)
		return info, &WatchError{Name: info.Name, Err: err}
	}
	return info, nil
}

// Close stops watching a file that Open watched.
func (s *Files) Close(path string) {
	s.watcher.Remove(filepath.Clean(path))
}

// Info describes the file at path.
func (s *Files) Info(path string) (FileInfo, error) {
	path, err := cleanPath(path)
	if err != nil {
		return FileInfo{}, err
	}
	f, err := os.Open(path)
	if err != nil {
		return FileInfo{}, describe(err)
	}
	defer f.Close()
	stat, err := f.Stat()
	if err != nil {
		return FileInfo{}, describe(err)
	}
	if stat.IsDir() {
		return FileInfo{}, errors.New("This path is a folder.")
	}
	head := make([]byte, 8192)
	n, _ := f.Read(head)
	return FileInfo{
		Path:     path,
		Name:     filepath.Base(path),
		Dir:      DisplayDir(filepath.Dir(path)),
		Kind:     detectKind(path, head[:n]),
		Size:     stat.Size(),
		ModTime:  stat.ModTime().UnixMilli(),
		Writable: writable(path),
	}, nil
}

// Save writes text to path atomically and returns the saved file.
func (s *Files) Save(path, text string) (FileInfo, error) {
	path, err := cleanPath(path)
	if err != nil {
		return FileInfo{}, err
	}
	if err := WriteFileAtomic(path, []byte(text)); err != nil {
		return FileInfo{}, describe(err)
	}
	return s.Info(path)
}

// SaveAs writes text to newPath atomically, watches newPath, and stops
// watching oldPath when it differs. When the watch fails, it returns the
// saved file's info with a *WatchError.
func (s *Files) SaveAs(oldPath, newPath, text string) (FileInfo, error) {
	target, err := cleanPath(newPath)
	if err != nil {
		return FileInfo{}, err
	}
	if err := WriteFileAtomic(target, []byte(text)); err != nil {
		return FileInfo{}, describe(err)
	}
	if oldPath != "" {
		if old := filepath.Clean(oldPath); old != target {
			s.watcher.Remove(old)
		}
	}
	return s.Open(target)
}

// Search finds every occurrence of query in a text file of any size.
func (s *Files) Search(ctx context.Context, path, query string, matchCase bool) (SearchResult, error) {
	return search(ctx, path, query, matchCase)
}

// Pick asks the user for files to open, starting in folder, and returns
// their paths, or none when the user cancels.
func (s *Files) Pick(parent *mygo.Window, folder string) ([]string, error) {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent:      parent,
		Title:       "Open file",
		DefaultPath: folder,
		Multiple:    true,
	})
	if paths == nil {
		paths = []string{}
	}
	return paths, err
}

// PickSave asks the user where to save a file and returns the chosen path, or
// empty string when the user cancels.
func (s *Files) PickSave(parent *mygo.Window, defaultPath string) (string, error) {
	return mygo.Dialog.Save(mygo.SaveDialogOptions{
		Parent:            parent,
		Title:             "Save file",
		DefaultPath:       defaultPath,
		CreateDirectories: true,
	})
}

func cleanPath(path string) (string, error) {
	if !filepath.IsAbs(path) {
		return "", errors.New("Platen opens files by their full path.")
	}
	return filepath.Clean(path), nil
}

// describe turns file system errors into sentences the shell shows as they
// are.
func describe(err error) error {
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return errors.New("The file was moved or deleted.")
	case errors.Is(err, fs.ErrPermission):
		return errors.New("You do not have permission to open this file.")
	}
	var pathErr *fs.PathError
	if errors.As(err, &pathErr) {
		return pathErr.Err
	}
	return err
}

// DisplayDir writes dir with the home folder as ~.
func DisplayDir(dir string) string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return dir
	}
	if dir == home {
		return "~"
	}
	if rest, ok := strings.CutPrefix(dir, home+string(filepath.Separator)); ok {
		return "~" + string(filepath.Separator) + rest
	}
	return dir
}
