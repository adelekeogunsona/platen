//go:build !windows

package files

import "syscall"

func writable(path string) bool {
	return syscall.Access(path, 0x2) == nil
}
