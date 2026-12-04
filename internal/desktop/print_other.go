//go:build !linux && !darwin

package desktop

import "errors"

// PrintsToPrinters is false: on this system Platen saves PDF files, which
// print from a PDF reader.
const PrintsToPrinters = false

func listPrinters() []Printer { return []Printer{} }

func printFile(string, string, string, map[string]string) error {
	return errors.New("Platen prints to printers on Linux and macOS. Save as PDF, then print the file.")
}
