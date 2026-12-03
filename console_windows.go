//go:build windows

package main

import "golang.org/x/sys/windows"

var (
	kernel32          = windows.NewLazySystemDLL("kernel32.dll")
	user32            = windows.NewLazySystemDLL("user32.dll")
	pGetConsoleWindow = kernel32.NewProc("GetConsoleWindow")
	pAllocConsole     = kernel32.NewProc("AllocConsole")
	pShowWindow       = user32.NewProc("ShowWindow")
)

// allocConsole gives the process a console when the binary is built
// with -H windowsgui. No-op when the console already exists (plain
// console-mode build).
func allocConsole() {
	pAllocConsole.Call()
}

// hideConsole hides the console window when the app runs as a GUI app.
func hideConsole() {
	hwnd, _, _ := pGetConsoleWindow.Call()
	if hwnd == 0 {
		return
	}
	pShowWindow.Call(hwnd, uintptr(windows.SW_HIDE))
}
