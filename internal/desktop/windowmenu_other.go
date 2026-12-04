//go:build !linux

package desktop

import "github.com/egoist/mygo"

// WatchWindowMenu does nothing: these systems keep a window above others
// on the app's request.
func WatchWindowMenu(*mygo.Window) {}

// ShowWindowMenu reports false: Platen shows its own window menu.
func ShowWindowMenu() bool { return false }
