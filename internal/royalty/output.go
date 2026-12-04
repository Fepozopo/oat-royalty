package royalty

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// publish writes a complete workbook to a sibling temporary file, then publishes it without clobbering an existing file.
func publish(path string, write func(io.Writer) error) error {
	temp, err := os.CreateTemp(filepath.Dir(path), ".oat-royalty-*.tmp")
	if err != nil {
		return fmt.Errorf("create temporary workbook beside %q: %w", path, err)
	}
	defer os.Remove(temp.Name())
	writeErr := write(temp)
	if writeErr == nil {
		writeErr = temp.Sync()
	}
	if err := errors.Join(writeErr, temp.Close()); err != nil {
		return fmt.Errorf("write workbook %q: %w", path, err)
	}
	// A hard link publishes a complete file under its final name in one step and cannot replace a file or symlink.
	// Checking existence and then renaming would leave a race in which another run could create an output.
	if err := os.Link(temp.Name(), path); err != nil {
		if errors.Is(err, os.ErrExist) {
			return fmt.Errorf("output %q already exists; it was not replaced: %w", path, os.ErrExist)
		}
		return fmt.Errorf("publish %q (destination must support hard links): %w", path, err)
	}
	return nil
}
