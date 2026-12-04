//go:build !windows

package pdf

import "github.com/ebitengine/purego"

// openPDFium loads PDFium from the app's resources.
func openPDFium() (uintptr, error) {
	path, err := libraryPath()
	if err != nil {
		return 0, err
	}
	return purego.Dlopen(path, purego.RTLD_NOW|purego.RTLD_LOCAL)
}
