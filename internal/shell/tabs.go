package shell

import (
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"slices"

	"platen/internal/files"
	"platen/internal/ui/kit"
	"platen/internal/viewers/view"
)

// Tab is one open file.
type Tab struct {
	id          int
	path, name  string
	untitled    bool
	initialText string
	info        files.FileInfo
	err         string
	// conflict is "changed" or "deleted" when the file changed on disk
	// while the tab holds unsaved edits.
	conflict string
	viewer   view.Viewer
	// menuOpen shows the tab's context menu; middle is a middle press that
	// closes the tab when released over it.
	menuOpen, middle bool
}

func (t *Tab) dirty() bool {
	if e, ok := t.viewer.(view.Editor); ok {
		return e.Dirty()
	}
	return t.untitled && t.initialText != ""
}

func (t *Tab) editor() view.Editor {
	e, _ := t.viewer.(view.Editor)
	return e
}

func untitledKind(name string) files.Kind {
	switch view.Extension(name) {
	case "md", "markdown", "mdown", "mkd":
		return files.KindMarkdown
	case "svg":
		return files.KindSVG
	case "tex", "ltx", "latex":
		return files.KindTeX
	}
	return files.KindText
}

func (a *App) newTab(path string) *Tab {
	a.nextID++
	return &Tab{id: a.nextID, path: path, name: filepath.Base(path)}
}

func (a *App) activate(t *Tab) {
	a.active = t
	a.win.Invalidate()
}

func (a *App) nextUntitledName() string {
	used := map[string]bool{}
	for _, t := range a.tabs {
		used[t.name] = true
	}
	if !used["Untitled.txt"] {
		return "Untitled.txt"
	}
	for n := 2; ; n++ {
		if name := fmt.Sprintf("Untitled %d.txt", n); !used[name] {
			return name
		}
	}
}

// createUntitled opens a new unsaved file.
func (a *App) createUntitled(name, text string) *Tab {
	if name == "" {
		name = a.nextUntitledName()
	}
	t := a.newTab("")
	t.name, t.untitled, t.initialText = name, true, text
	t.info = files.FileInfo{Name: name, Kind: untitledKind(name), Size: int64(len(text)), Writable: true}
	a.tabs = append(a.tabs, t)
	a.activate(t)
	return t
}

func (a *App) load(t *Tab) bool {
	if t.untitled {
		return true
	}
	info, err := a.files.Open(t.path)
	if err := a.watchFailed(err); err != nil {
		t.err = err.Error()
		return false
	}
	t.info, t.err = info, ""
	return true
}

// watchFailed shows a toast when err is a *files.WatchError, and returns
// any other error.
func (a *App) watchFailed(err error) error {
	var watchErr *files.WatchError
	if errors.As(err, &watchErr) {
		a.Toast(watchErr.Error())
		return nil
	}
	return err
}

// OpenPaths opens each file in a tab, or selects its tab when it is open.
func (a *App) OpenPaths(paths []string) {
	var last *Tab
	for _, path := range paths {
		if path == "" {
			continue
		}
		i := slices.IndexFunc(a.tabs, func(t *Tab) bool { return !t.untitled && t.path == path })
		var t *Tab
		if i >= 0 {
			t = a.tabs[i]
			if t.err != "" {
				a.reload(t)
			}
		} else {
			t = a.newTab(path)
			a.load(t)
			a.tabs = append(a.tabs, t)
		}
		last = t
		if err := a.prefs.AddRecent(path); err != nil {
			log.Printf("platen: recent files: %v", err)
		}
	}
	if last != nil {
		a.refreshRecent()
		a.activate(last)
	}
}

// closeTab closes t, asking first about unsaved edits. done gets false when
// the user keeps the tab open.
func (a *App) closeTab(t *Tab, done func(bool)) {
	if done == nil {
		done = func(bool) {}
	}
	if !t.dirty() {
		a.removeTab(t)
		done(true)
		return
	}
	a.activate(t)
	a.ask(&question{
		title:   fmt.Sprintf("Save changes to %s?", t.name),
		text:    "Discard closes the tab and loses your edits.",
		actions: []kit.Action{{Label: "Cancel", Tone: kit.Ghost}, {Label: "Discard", Tone: kit.Danger}, {Label: "Save", Tone: kit.Primary}},
		cancel:  0,
		done: func(choice int) {
			switch choice {
			case 1:
				a.removeTab(t)
				done(true)
			case 2:
				a.save(t, func(ok bool) {
					if ok {
						a.removeTab(t)
					}
					done(ok)
				})
			default:
				done(false)
			}
		},
	})
}

func (a *App) removeTab(t *Tab) {
	i := slices.Index(a.tabs, t)
	if i < 0 {
		return
	}
	a.tabs = slices.Delete(a.tabs, i, i+1)
	if a.active == t {
		switch {
		case i < len(a.tabs):
			a.active = a.tabs[i]
		case i > 0:
			a.active = a.tabs[i-1]
		default:
			a.active = nil
		}
	}
	if t.viewer != nil {
		t.viewer.Close()
	}
	if t.path != "" {
		a.files.Close(t.path)
	}
	a.win.Invalidate()
	if len(a.tabs) == 0 && a.state.View.CloseWithLastTab {
		a.closing = true
		a.win.Close()
	}
}

// closeTabs closes tabs in order, asking about each with unsaved edits.
// done gets false when the user keeps one open.
func (a *App) closeTabs(list []*Tab, done func(bool)) {
	if len(list) == 0 {
		done(true)
		return
	}
	a.closeTab(list[0], func(ok bool) {
		if !ok {
			done(false)
			return
		}
		a.closeTabs(list[1:], done)
	})
}

func (a *App) moveTab(t *Tab, to int) {
	i := slices.Index(a.tabs, t)
	if i < 0 {
		return
	}
	a.tabs = slices.Delete(a.tabs, i, i+1)
	to = max(0, min(to, len(a.tabs)))
	a.tabs = slices.Insert(a.tabs, to, t)
}

func (a *App) cycleTab(step int) {
	if len(a.tabs) == 0 {
		return
	}
	i := slices.Index(a.tabs, a.active)
	a.activate(a.tabs[(i+step+len(a.tabs))%len(a.tabs)])
}

// reload reads the file again, dropping unsaved edits.
func (a *App) reload(t *Tab) {
	if t.untitled {
		return
	}
	kind := t.info.Kind
	if !a.load(t) {
		a.dropViewer(t)
		return
	}
	t.conflict = ""
	if r, ok := t.viewer.(view.Reloader); ok && t.info.Kind == kind {
		r.Reload(t.info)
	} else {
		a.dropViewer(t)
	}
	a.win.Invalidate()
}

func (a *App) dropViewer(t *Tab) {
	if t.viewer != nil {
		t.viewer.Close()
		t.viewer = nil
	}
}

// confirmReload reloads from disk, asking first about unsaved edits.
func (a *App) confirmReload(t *Tab) {
	if t.untitled {
		return
	}
	if !t.dirty() {
		a.reload(t)
		return
	}
	a.ask(&question{
		title:   fmt.Sprintf("Reload %s from disk?", t.name),
		text:    "Reloading discards your unsaved edits.",
		actions: []kit.Action{{Label: "Cancel", Tone: kit.Ghost}, {Label: "Reload", Tone: kit.Danger}},
		done: func(choice int) {
			if choice == 1 {
				a.reload(t)
			}
		},
	})
}

// save writes the tab's edits, picking a path first for a new file.
func (a *App) save(t *Tab, done func(bool)) {
	if done == nil {
		done = func(bool) {}
	}
	e := t.editor()
	if e == nil {
		done(false)
		return
	}
	if t.untitled || !t.info.Writable {
		a.saveAs(t, done)
		return
	}
	info, err := a.files.Save(t.path, string(e.Text()))
	if err != nil {
		a.saveFailed(t, err)
		done(false)
		return
	}
	t.info, t.conflict = info, ""
	e.Saved(info)
	a.win.Invalidate()
	done(true)
}

// saveAs asks where to write the tab's text and writes it there.
func (a *App) saveAs(t *Tab, done func(bool)) {
	if done == nil {
		done = func(bool) {}
	}
	e := t.editor()
	if e == nil {
		done(false)
		return
	}
	suggest := t.path
	if t.untitled {
		if home, err := os.UserHomeDir(); err == nil {
			suggest = filepath.Join(home, t.name)
		}
	}
	text := string(e.Text())
	go func() {
		target, err := a.files.PickSave(a.win, suggest)
		a.win.Update(func() {
			if err != nil || target == "" {
				done(false)
				return
			}
			info, err := a.files.SaveAs(t.path, target, text)
			if err := a.watchFailed(err); err != nil {
				a.saveFailed(t, err)
				done(false)
				return
			}
			a.savedAs(t, info)
			done(true)
		})
	}()
}

func (a *App) savedAs(t *Tab, info files.FileInfo) {
	// The tab of the file that the save overwrote closes, and the saved tab
	// takes its place when it was the active one.
	a.tabs = slices.DeleteFunc(a.tabs, func(o *Tab) bool {
		dup := o != t && !o.untitled && o.path == info.Path
		if dup {
			if o.viewer != nil {
				o.viewer.Close()
			}
			if a.active == o {
				a.active = t
			}
		}
		return dup
	})
	kind := t.info.Kind
	t.path, t.name, t.untitled, t.info = info.Path, info.Name, false, info
	t.conflict, t.err = "", ""
	if kind != info.Kind {
		a.dropViewer(t)
	} else if e := t.editor(); e != nil {
		e.Saved(info)
	}
	if err := a.prefs.AddRecent(info.Path); err == nil {
		a.refreshRecent()
	}
	a.win.Invalidate()
}

func (a *App) saveFailed(t *Tab, err error) {
	a.ask(&question{
		title:   fmt.Sprintf("Cannot save %s", t.name),
		text:    err.Error(),
		actions: []kit.Action{{Label: "OK", Tone: kit.Primary}},
		done:    func(int) {},
	})
}

func (a *App) fileChanged(change files.FileChange) {
	for _, t := range a.tabs {
		if t.untitled || t.path != change.Path {
			continue
		}
		if !change.Exists {
			if t.dirty() {
				t.conflict = "deleted"
			} else {
				t.err = "The file was moved or deleted."
				a.dropViewer(t)
			}
			continue
		}
		if t.info.ModTime == change.ModTime && t.info.Size == change.Size && t.err == "" {
			continue
		}
		if t.dirty() {
			t.conflict = "changed"
		} else {
			a.reload(t)
		}
	}
}
