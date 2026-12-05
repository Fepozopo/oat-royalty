package update

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestUnpackBundle checks that a release archive preserves executability without writing outside the app bundle.
func TestUnpackBundle(t *testing.T) {
	const executable = "oat_royalty.app/Contents/MacOS/oat-royalty"
	for _, tc := range []struct {
		name, entry, wantError string
		mode                   os.FileMode
	}{
		{name: "executable", entry: executable, mode: 0755},
		{name: "outside bundle", entry: "oat_royalty.app/../outside", mode: 0644, wantError: "path"},
		{name: "symbolic link", entry: executable, mode: os.ModeSymlink | 0777, wantError: "entry"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			parent := t.TempDir()
			archive := filepath.Join(parent, "archive.zip")
			writeBundleZIP(t, archive, tc.entry, tc.mode)
			err := unpackBundle(archive, parent)
			if tc.wantError != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantError) {
					t.Fatalf("unpacking %q (mode %v): got %v, want error containing %q", tc.entry, tc.mode, err, tc.wantError)
				}
				if _, err := os.Lstat(filepath.Join(parent, tc.entry)); !os.IsNotExist(err) {
					t.Errorf("unpacking %q (mode %v): got stat error %v, want file not found", tc.entry, tc.mode, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("unpacking %q (mode %v): got %v, want success", tc.entry, tc.mode, err)
			}
			info, err := os.Stat(filepath.Join(parent, executable))
			if err != nil {
				t.Fatalf("stat %q: got %v, want an executable file", executable, err)
			}
			if !info.Mode().IsRegular() || info.Mode()&0100 == 0 {
				t.Errorf("unpacking %q: got mode %v, want an executable regular file", executable, info.Mode())
			}
		})
	}
}

// writeBundleZIP creates a ZIP with one entry using the supplied filename and Unix mode.
func writeBundleZIP(t *testing.T, archive, entry string, mode os.FileMode) {
	t.Helper()
	file, err := os.Create(archive)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { file.Close() })
	writer := zip.NewWriter(file)
	header := &zip.FileHeader{Name: entry}
	header.SetMode(mode)
	out, err := writer.CreateHeader(header)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := out.Write([]byte("fixture")); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
}
