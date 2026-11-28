package desktop

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sync"

	"github.com/ebitengine/purego"
	"github.com/egoist/mygo"

	"platen/internal/files"
)

// gio holds the GIO functions that read and write the default apps of the
// XDG MIME associations in mimeapps.list.
var gio struct {
	once sync.Once
	err  error

	desktopAppInfo func(id string) uintptr
	defaultForType func(mime string, mustSupportURIs bool) uintptr
	appID          func(app uintptr) string
	displayName    func(app uintptr) string
	setDefault     func(app uintptr, mime string, gerr uintptr) bool
	resetType      func(mime string)
	unref          func(object uintptr)
}

func loadGIO() error {
	gio.once.Do(func() {
		lib, err := purego.Dlopen("libgio-2.0.so.0", purego.RTLD_NOW|purego.RTLD_LOCAL)
		if err != nil {
			gio.err = err
			return
		}
		purego.RegisterLibFunc(&gio.desktopAppInfo, lib, "g_desktop_app_info_new")
		purego.RegisterLibFunc(&gio.defaultForType, lib, "g_app_info_get_default_for_type")
		purego.RegisterLibFunc(&gio.appID, lib, "g_app_info_get_id")
		purego.RegisterLibFunc(&gio.displayName, lib, "g_app_info_get_display_name")
		purego.RegisterLibFunc(&gio.setDefault, lib, "g_app_info_set_as_default_for_type")
		purego.RegisterLibFunc(&gio.resetType, lib, "g_app_info_reset_type_associations")
		purego.RegisterLibFunc(&gio.unref, lib, "g_object_unref")
	})
	return gio.err
}

// desktopID is the name of Platen's desktop entry: the executable's name, as
// the package writes it.
func desktopID() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	return filepath.Base(exe) + ".desktop"
}

// previousApps maps each MIME type that Platen became the default of to the
// desktop entry that opened it before, or "" when none did. It lives in
// default-apps.json in the app's data folder.
type previousApps map[string]string

var previousMu sync.Mutex

func previousPath() (string, error) {
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "default-apps.json"), nil
}

func readPrevious() previousApps {
	prev := previousApps{}
	if path, err := previousPath(); err == nil {
		if data, err := os.ReadFile(path); err == nil {
			_ = json.Unmarshal(data, &prev)
		}
	}
	return prev
}

func writePrevious(prev previousApps) error {
	path, err := previousPath()
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(prev, "", "  ")
	if err != nil {
		return err
	}
	return files.WriteFileAtomic(path, data)
}

// appName returns the display name of the desktop entry id, or "" when the
// system has no such entry.
func appName(id string) string {
	if id == "" {
		return ""
	}
	app := gio.desktopAppInfo(id)
	if app == 0 {
		return ""
	}
	defer gio.unref(app)
	return gio.displayName(app)
}

// defaultID returns the desktop entry of the app that opens mime, or "".
func defaultID(mime string) string {
	app := gio.defaultForType(mime, false)
	if app == 0 {
		return ""
	}
	defer gio.unref(app)
	return gio.appID(app)
}

func defaultApps() (DefaultApps, error) {
	if err := loadGIO(); err != nil {
		return DefaultApps{Types: []FileType{}}, err
	}
	id := desktopID()
	self := gio.desktopAppInfo(id)
	if self != 0 {
		gio.unref(self)
	}
	apps := DefaultApps{Installed: self != 0, Types: make([]FileType, 0, len(fileTypes))}
	previousMu.Lock()
	prev := readPrevious()
	previousMu.Unlock()
	for _, t := range fileTypes {
		entry := FileType{ID: t.id, Label: t.label, Platen: true}
		if before, ok := prev[t.mimes[0]]; ok {
			entry.Restorable = true
			entry.Previous = appName(before)
		}
		for i, mime := range t.mimes {
			app := gio.defaultForType(mime, false)
			if app == 0 {
				entry.Platen = false
				continue
			}
			if gio.appID(app) != id {
				entry.Platen = false
			}
			if i == 0 {
				entry.App = gio.displayName(app)
			}
			gio.unref(app)
		}
		apps.Types = append(apps.Types, entry)
	}
	return apps, nil
}

func setDefaultApp(ids []string) error {
	if err := loadGIO(); err != nil {
		return err
	}
	self := gio.desktopAppInfo(desktopID())
	if self == 0 {
		return errors.New("Install Platen from its package to make it the default app.")
	}
	defer gio.unref(self)
	id := desktopID()
	previousMu.Lock()
	defer previousMu.Unlock()
	prev := readPrevious()
	for _, t := range fileTypes {
		if !slices.Contains(ids, t.id) {
			continue
		}
		for _, mime := range t.mimes {
			// The first app Platen took the type from is the one to restore.
			if before := defaultID(mime); before != id {
				if _, ok := prev[mime]; !ok {
					prev[mime] = before
				}
			}
			if !gio.setDefault(self, mime, 0) {
				_ = writePrevious(prev)
				return errors.New("Platen could not change the default app for " + t.label + ".")
			}
		}
	}
	return writePrevious(prev)
}

func restoreDefaultApp(ids []string) error {
	if err := loadGIO(); err != nil {
		return err
	}
	previousMu.Lock()
	defer previousMu.Unlock()
	prev := readPrevious()
	for _, t := range fileTypes {
		if !slices.Contains(ids, t.id) {
			continue
		}
		for _, mime := range t.mimes {
			before, ok := prev[mime]
			if !ok {
				continue
			}
			// Dropping the user's associations for the type brings back the
			// system default. The earlier app becomes the default again when
			// the system default is another one.
			gio.resetType(mime)
			if before != "" && defaultID(mime) != before {
				if app := gio.desktopAppInfo(before); app != 0 {
					gio.setDefault(app, mime, 0)
					gio.unref(app)
				}
			}
			delete(prev, mime)
		}
	}
	return writePrevious(prev)
}
