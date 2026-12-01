package ui

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	kernel32                  = windows.NewLazySystemDLL("kernel32.dll")
	procGetConsoleProcessList = kernel32.NewProc("GetConsoleProcessList")
)

// ConsoleIsPrivate reports whether this process is the only one attached to the
// console. That is the case when the user double-clicks the .exe and Windows
// creates a console just for it, so the window would vanish on exit.
func ConsoleIsPrivate() bool {
	var processes [4]uint32
	count, _, _ := procGetConsoleProcessList.Call(
		uintptr(unsafe.Pointer(&processes[0])),
		uintptr(len(processes)),
	)
	return count == 1
}
