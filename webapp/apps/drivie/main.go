//go:build js && wasm

// The web version of Drivie: its own Main, run inside the page.
package main

import (
	"tinkerie/apps/drivie"
	"tinkerie/webapp/webhost"
)

func main() {
	webhost.Run(webhost.App{Name: "drivie", Main: drivie.Main, Addr: "127.0.0.1:47826",
		Args: []string{"-no-browser"}, Env: map[string]string{"DRIVIE_NO_WINDOW": "1"}})
}
