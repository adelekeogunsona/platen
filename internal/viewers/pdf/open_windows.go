package pdf

import "syscall"

// openPDFium loads PDFium from the app's resources.
func openPDFium() (uintptr, error) {
	path, err := libraryPath()
	if err != nil {
		return 0, err
	}
	h, err := syscall.LoadLibrary(path)
	return uintptr(h), err
}
