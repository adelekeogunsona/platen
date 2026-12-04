package desktop

import (
	"errors"
	"sync"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/egoist/mygo"
)

// Offsets of x and y in GTK 3's GdkEventButton on 64-bit systems: the
// event type, the window, send_event and the time come before them.
const (
	eventButtonX = 24
	eventButtonY = 32
	// gdkButtonPress is GDK_BUTTON_PRESS, and secondaryButton the right
	// button in GDK's numbering.
	gdkButtonPress  = 4
	secondaryButton = 3
	// gValueSize is the size of a GValue: its GType and two 8-byte words.
	gValueSize = 24
)

var errNoPressSignal = errors.New("GTK has no button-press-event signal")

// windowMenu holds the GTK functions that show the window manager's menu
// of the window, and a copy of the last right-button press in the window,
// which that menu opens from. Use them on the main thread.
var windowMenu struct {
	once sync.Once
	err  error

	widgetType     func() uintptr
	lookup         func(name string, itype uintptr) uint32
	addHook        func(signal uint32, detail uint32, hook, data, destroy uintptr) uint64
	valueBoxed     func(value uintptr) uintptr
	valueObject    func(value uintptr) uintptr
	toplevel       func(widget uintptr) uintptr
	child          func(bin uintptr) uintptr
	allocation     func(widget uintptr, alloc *[4]int32)
	widgetWindow   func(widget uintptr) uintptr
	eventType      func(event uintptr) int32
	eventButton    func(event uintptr, button *uint32) bool
	eventCopy      func(event uintptr) unsafe.Pointer
	eventFree      func(event unsafe.Pointer)
	eventWindow    func(event unsafe.Pointer) uintptr
	eventCoords    func(event unsafe.Pointer, x, y *float64) bool
	windowParent   func(window uintptr) uintptr
	coordsToParent func(window uintptr, x, y float64, parentX, parentY *float64)
	showMenu       func(window uintptr, event unsafe.Pointer) bool

	window    uintptr // the GtkWindow whose presses are watched
	press     unsafe.Pointer
	pressedAt time.Time
}

func loadWindowMenu() error {
	m := &windowMenu
	m.once.Do(func() {
		// GTK is loaded already: the handle also finds the GDK, GLib and
		// GObject functions GTK links to.
		lib, err := purego.Dlopen("libgtk-3.so.0", purego.RTLD_NOW|purego.RTLD_LOCAL)
		if err != nil {
			m.err = err
			return
		}
		purego.RegisterLibFunc(&m.widgetType, lib, "gtk_widget_get_type")
		purego.RegisterLibFunc(&m.lookup, lib, "g_signal_lookup")
		purego.RegisterLibFunc(&m.addHook, lib, "g_signal_add_emission_hook")
		purego.RegisterLibFunc(&m.valueBoxed, lib, "g_value_get_boxed")
		purego.RegisterLibFunc(&m.valueObject, lib, "g_value_get_object")
		purego.RegisterLibFunc(&m.toplevel, lib, "gtk_widget_get_toplevel")
		purego.RegisterLibFunc(&m.child, lib, "gtk_bin_get_child")
		purego.RegisterLibFunc(&m.allocation, lib, "gtk_widget_get_allocation")
		purego.RegisterLibFunc(&m.widgetWindow, lib, "gtk_widget_get_window")
		purego.RegisterLibFunc(&m.eventType, lib, "gdk_event_get_event_type")
		purego.RegisterLibFunc(&m.eventButton, lib, "gdk_event_get_button")
		purego.RegisterLibFunc(&m.eventCopy, lib, "gdk_event_copy")
		purego.RegisterLibFunc(&m.eventFree, lib, "gdk_event_free")
		purego.RegisterLibFunc(&m.eventWindow, lib, "gdk_event_get_window")
		purego.RegisterLibFunc(&m.eventCoords, lib, "gdk_event_get_coords")
		purego.RegisterLibFunc(&m.windowParent, lib, "gdk_window_get_parent")
		purego.RegisterLibFunc(&m.coordsToParent, lib, "gdk_window_coords_to_parent")
		purego.RegisterLibFunc(&m.showMenu, lib, "gdk_window_show_window_menu")
		// An emission hook sees each button-press-event of every widget
		// before its handlers, which may stop the event: the press goes to
		// the widget MyGo draws in, a child of the window.
		signal := m.lookup("button-press-event", m.widgetType())
		if signal == 0 {
			m.err = errNoPressSignal
			return
		}
		hook := purego.NewCallback(func(_, _, params, _ uintptr) uintptr {
			// params holds the widget, then the event, each a GValue of
			// 24 bytes.
			widget, event := m.valueObject(params), m.valueBoxed(params+gValueSize)
			var button uint32
			if event != 0 && m.toplevel(widget) == m.window && m.eventType(event) == gdkButtonPress &&
				m.eventButton(event, &button) && button == secondaryButton {
				if m.press != nil {
					m.eventFree(m.press)
				}
				m.press, m.pressedAt = m.eventCopy(event), time.Now()
			}
			return 1
		})
		m.addHook(signal, 0, hook, 0, 0)
	})
	return m.err
}

// WatchWindowMenu keeps the right-button presses in win, from which
// ShowWindowMenu opens the window manager's menu. Call it on the main
// thread once the window shows.
func WatchWindowMenu(win *mygo.Window) {
	m := &windowMenu
	if !waylandSession() || loadWindowMenu() != nil {
		return
	}
	if handle := win.NativeHandle(); handle != 0 {
		m.window = handle
	}
}

// ShowWindowMenu opens the window manager's menu of the window at the
// right-button press that just came, and reports whether it did. It does
// on Wayland only, where the window manager keeps a window above others
// from that menu alone. Call it on the main thread.
func ShowWindowMenu() bool {
	m := &windowMenu
	ev := m.press
	if ev == nil {
		return false
	}
	m.press = nil
	defer m.eventFree(ev)
	if time.Since(m.pressedAt) > time.Second {
		return false
	}
	top := m.widgetWindow(m.window)
	var x, y float64
	if top == 0 || !m.eventCoords(ev, &x, &y) {
		return false
	}
	// GDK hands the compositor the press's coordinates as they are, so
	// they become coordinates of the window itself.
	w := m.eventWindow(ev)
	for ; w != 0 && w != top; w = m.windowParent(w) {
		m.coordsToParent(w, x, y, &x, &y)
	}
	if w != top {
		return false
	}
	// The compositor counts from the window's content, inside the margin
	// where GTK draws the window's shadow.
	if content := m.child(m.window); content != 0 {
		var alloc [4]int32
		m.allocation(content, &alloc)
		x, y = x-float64(alloc[0]), y-float64(alloc[1])
	}
	*(*float64)(unsafe.Add(ev, eventButtonX)) = x
	*(*float64)(unsafe.Add(ev, eventButtonY)) = y
	return m.showMenu(top, ev)
}
