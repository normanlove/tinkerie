//go:build js

// Drivie in Tinkerie web: the page is the window, and a web page can't see the
// computer's devices or install drivers, so it always shows the demo PC.
// Part of the nrmluvdev maker suite. Created by nrmluvdev.
package drivie

import (
	"fmt"
	"os"
)

func fatal(msg string) { fmt.Fprintln(os.Stderr, msg) }

func openAppWindow(url, profile string) error { return nil }

func relaunchElevated() bool { return false }

func newBackend(dir string) backend { return newDemo() }
