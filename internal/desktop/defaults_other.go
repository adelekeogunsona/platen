//go:build !linux

package desktop

import "errors"

func defaultApps() (DefaultApps, error) {
	return DefaultApps{Types: []FileType{}}, nil
}

func setDefaultApp([]string) error {
	return errors.New("Platen sets itself as the default app on Linux.")
}

func restoreDefaultApp([]string) error {
	return errors.New("Platen sets itself as the default app on Linux.")
}
