package main

import (
	"syscall"
	"unsafe"
)

// isTerminal сообщает, является ли дескриптор терминалом (ioctl TCGETS).
// Проверка os.ModeCharDevice не подходит: /dev/null тоже символьное устройство.
func isTerminal(fd uintptr) bool {
	var t syscall.Termios
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, fd, uintptr(syscall.TCGETS), uintptr(unsafe.Pointer(&t)))
	return errno == 0
}
