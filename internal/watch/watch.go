// Package watch reports changes to the files that open tabs show, so a view
// can reload when another process or an AI agent writes the file.
package watch

import (
	"context"
	"sync"

	"github.com/egoist/mygo"
)

// Watcher watches files by path. Each path has one watch, however often it
// is added.
type Watcher struct {
	mu       sync.Mutex
	files    map[string]context.CancelFunc
	onChange func(path string)
}

// New returns a Watcher that calls onChange, on a goroutine of its own, with
// the path of a file that was written, replaced or removed.
func New(onChange func(path string)) *Watcher {
	return &Watcher{files: map[string]context.CancelFunc{}, onChange: onChange}
}

// Add starts watching path unless it is watched already.
func (w *Watcher) Add(path string) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if _, ok := w.files[path]; ok {
		return nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	fw, err := mygo.WatchFiles(ctx, path, mygo.FileWatchOptions{})
	if err != nil {
		cancel()
		return err
	}
	w.files[path] = cancel
	go w.run(ctx, path, fw)
	return nil
}

// Remove stops watching path.
func (w *Watcher) Remove(path string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if cancel, ok := w.files[path]; ok {
		cancel()
		delete(w.files, path)
	}
}

func (w *Watcher) run(ctx context.Context, path string, fw *mygo.FileWatcher) {
	defer fw.Close()
	for {
		events, err := fw.Next(ctx)
		if len(events) > 0 {
			w.onChange(path)
		}
		if err != nil {
			// The watch was stopped, or the file's folder went away: the
			// next Add watches the path again.
			w.mu.Lock()
			if cancel, ok := w.files[path]; ok && ctx.Err() == nil {
				cancel()
				delete(w.files, path)
			}
			w.mu.Unlock()
			return
		}
	}
}
