//go:build windows
// +build windows

package main

import (
	"golang.org/x/sys/windows"
)

var (
	kernel32             = windows.NewLazySystemDLL("kernel32.dll")
	procGetConsoleWindow = kernel32.NewProc("GetConsoleWindow")
	procAttachConsole    = kernel32.NewProc("AttachConsole")
	procAllocConsole     = kernel32.NewProc("AllocConsole")
)

// consoleAttach makes sure diagnostic output has somewhere to go. It returns
// true when os.Stdout is usable by the logger. A development build launched
// from a terminal already owns a console; the windowsgui release build has
// none unless force (--console) attaches the parent's console or allocates a
// new one. No log window and no Windows Event Log source are created.
func consoleAttach(force bool) bool {
	if hasConsole() {
		return true
	}
	if !force {
		return false
	}
	// ATTACH_PARENT_PROCESS is -1 on both 32- and 64-bit Windows.
	if r, _, _ := procAttachConsole.Call(^uintptr(0)); r != 0 {
		return true
	}
	if r, _, _ := procAllocConsole.Call(); r != 0 {
		return true
	}
	return false
}

func hasConsole() bool {
	h, _, _ := procGetConsoleWindow.Call()
	return h != 0
}
