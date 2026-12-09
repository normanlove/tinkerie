//go:build windows

package updatie

import (
	"os"
	"syscall"
	"unsafe"
)

var (
	procShellExecuteW = syscall.NewLazyDLL("shell32.dll").NewProc("ShellExecuteW")
	procIsUserAnAdmin = syscall.NewLazyDLL("shell32.dll").NewProc("IsUserAnAdmin")
)

func isAdmin() bool {
	r, _, _ := procIsUserAnAdmin.Call()
	return r != 0
}

// relaunchElevated starts this same program again with "Run as administrator"
// (one Windows prompt) and returns true, so this copy can quit. If the person
// says No, or Updatie is already elevated, it returns false and carries on:
// scanning works without it, and installing explains what is needed.
func relaunchElevated() bool {
	if os.Getenv("UPDATIE_DEMO") != "" || os.Getenv("UPDATIE_NO_ELEVATE") != "" || isAdmin() {
		return false
	}
	exe, err := os.Executable()
	if err != nil {
		return false
	}
	args := "--app updatie"
	for _, a := range os.Args[1:] {
		args += ` "` + a + `"`
	}
	verb, _ := syscall.UTF16PtrFromString("runas")
	file, _ := syscall.UTF16PtrFromString(exe)
	params, _ := syscall.UTF16PtrFromString(args)
	r, _, _ := procShellExecuteW.Call(0, uintptr(unsafe.Pointer(verb)), uintptr(unsafe.Pointer(file)), uintptr(unsafe.Pointer(params)), 0, 1)
	return r > 32 // 32 or less: refused or failed
}
