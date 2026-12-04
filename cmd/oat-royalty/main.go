// Command oat-royalty runs monthly royalty processing from native desktop dialogs.
package main

import (
	"fmt"

	"github.com/Fepozopo/oat-royalty/internal/royalty"
)

// main starts the dialogs and shows the resulting path or error; cancellation exits quietly.
func main() {
	initializeDialogs()
	path, err := run(selectFile, royalty.Generate)
	if err != nil {
		notify("Royalty workbook not created", err.Error(), true)
	} else if path != "" {
		notify("Royalty workbook created", path, false)
	}
}

// run collects all three inputs before generating the workbook. A canceled picker returns an empty path and no error.
func run(pick func(title, extension string) (string, error), generate func(roster, template, report string) (string, error)) (string, error) {
	steps := [...]struct{ title, extension string }{
		{"Select the artists text file", "txt"},
		{"Select the royalty workbook", "xlsx"},
		{"Select the Sage report workbook", "xlsx"},
	}
	var paths [len(steps)]string
	for i, step := range steps {
		path, err := pick(step.title, step.extension)
		if err != nil {
			return "", fmt.Errorf("%s: %w", step.title, err)
		}
		if path == "" {
			return "", nil
		}
		paths[i] = path
	}
	return generate(paths[0], paths[1], paths[2])
}
