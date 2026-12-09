//go:build !windows && !js

// Drivie on Linux, Raspberry Pi OS and macOS: the window comes from
// shared/appwindow. Drivie only lists hardware here (driver downloads are
// Windows-only). Part of the nrmluvdev maker suite. Created by nrmluvdev.
package drivie

import (
	"fmt"
	"os"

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
	if os.Getenv("DRIVIE_DEMO") != "" {
		return newDemo()
	}
	return &sysfsBackend{}
}
