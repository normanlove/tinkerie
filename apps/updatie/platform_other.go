//go:build !windows && !js

// Updatie on Linux, Raspberry Pi OS and macOS: the window comes from
// shared/appwindow. Updatie only lists hardware here (driver downloads are
// Windows-only). Part of the nrmluvdev maker suite. Created by nrmluvdev.
package updatie

import (
	"fmt"
	"os"
	"runtime"

	"tinkerie/shared/appwindow"
)

func fatal(msg string) {
	fmt.Fprintln(os.Stderr, msg)
	os.Exit(1)
}

func openAppWindow(url, profile string) error { return appwindow.Open(url, profile) }

// relaunchElevated: nothing to do off Windows.
func relaunchElevated() bool { return false }

func newBackend(dir string) backend {
	if os.Getenv("UPDATIE_DEMO") != "" {
		return newDemo()
	}
	return &sysfsBackend{}
}

func newOSBackend(dir string) osBackend {
	if os.Getenv("UPDATIE_DEMO") != "" {
		return newDemoOS(os.Getenv("UPDATIE_DEMO_OS"))
	}
	if runtime.GOOS == "darwin" {
		return newMacOS()
	}
	return newLinuxOS()
}
