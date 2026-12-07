package main

import (
	"syscall"
	"unsafe"
)

// isTerminal reports whether the descriptor is a terminal (ioctl TCGETS).
// Checking os.ModeCharDevice is not enough: /dev/null is a character device too.
func isTerminal(fd uintptr) bool {
	var t syscall.Termios
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, fd, uintptr(syscall.TCGETS), uintptr(unsafe.Pointer(&t)))
	return errno == 0
}
