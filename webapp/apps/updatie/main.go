//go:build js && wasm

// The web version of Updatie: its own Main, run inside the page.
package main

import (
	"tinkerie/apps/updatie"
	"tinkerie/webapp/webhost"
)

func main() {
	webhost.Run(webhost.App{Name: "updatie", Main: updatie.Main, Addr: "127.0.0.1:47826",
		Args: []string{"-no-browser"}, Env: map[string]string{"UPDATIE_NO_WINDOW": "1"}})
}
