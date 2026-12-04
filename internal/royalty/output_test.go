package royalty

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
)

// TestPublishFailedWrite verifies that even a partially written workbook is never published.
func TestPublishFailedWrite(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "result.xlsx")
	err := publish(path, func(w io.Writer) error {
		if _, err := io.WriteString(w, "partial workbook"); err != nil {
			t.Fatal(err)
		}
		return io.ErrUnexpectedEOF
	})
	if !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Errorf("publish(%q) after partial write returned %v; want ErrUnexpectedEOF", path, err)
	}
	entries, readErr := os.ReadDir(dir)
	if readErr != nil || len(entries) != 0 {
		t.Errorf("directory after partial write = %v, %v; want no files", entries, readErr)
	}
}
