// Command oat-royalty launches the royalty reporting app or handles an update handoff.
package main

import (
	"log"
	"os"

	"gioui.org/app"
	"github.com/Fepozopo/oat-royalty/internal/desktop"
	"github.com/Fepozopo/oat-royalty/internal/update"
)

// main handles updater arguments before starting Gio, then exits when the window closes.
func main() {
	if update.HandleStartup(os.Args[1:]) {
		return
	}
	go func() {
		if err := desktop.Run(); err != nil {
			log.Fatal(err)
		}
		os.Exit(0)
	}()
	// Gio needs control of the initial OS thread to run the native event loop.
	app.Main()
}
