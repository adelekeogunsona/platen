//go:build !linux

package desktop

import "errors"

func listPrinters() []Printer { return []Printer{} }

func printFile(string, string, string, map[string]string) error {
	return errors.New("Platen prints on Linux.")
}
