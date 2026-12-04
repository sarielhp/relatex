//go:build linux

package cli

import (
	"os"
	"syscall"
	"unsafe"
)

// isTerminal is whether the file is a terminal (its terminal attributes can be read).
func isTerminal(file *os.File) bool {
	var termios syscall.Termios
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, file.Fd(), syscall.TCGETS, uintptr(unsafe.Pointer(&termios)))
	return errno == 0
}

// winsize is struct winsize of TIOCGWINSZ: rows, columns, and the pixel size.
type winsize struct{ rows, columns, xpixel, ypixel uint16 }

// terminalColumns is the terminal's width in columns; 0 when it cannot be read.
func terminalColumns(file *os.File) int {
	var size winsize
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, file.Fd(), syscall.TIOCGWINSZ, uintptr(unsafe.Pointer(&size)))
	if errno != 0 {
		return 0
	}
	return int(size.columns)
}
