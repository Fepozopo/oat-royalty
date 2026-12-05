// Command oat-royalty launches the desktop app for generating monthly royalty reports.
package main

import (
	"log"
	"os"

	"gioui.org/app"
	"github.com/Fepozopo/oat-royalty/internal/desktop"
)

// main starts the desktop window and exits when it closes or Gio reports a window error.
func main() {
	go func() {
		if err := desktop.Run(); err != nil {
			log.Fatal(err)
		}
		os.Exit(0)
	}()
	// Gio needs control of the initial OS thread to run the native event loop.
	app.Main()
}
