package update

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"golang.org/x/sys/unix"
)

const macExecutable = "oat-royalty"

// HandleStartup reports that macOS always starts the main app; bundle swaps need no helper.
func HandleStartup(_ []string) bool { return false }

// Install verifies, swaps, and reopens the installed macOS bundle. The caller should quit on success.
func Install(ctx context.Context, release Release) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	exe, err = filepath.EvalSymlinks(exe)
	if err != nil {
		return err
	}
	bundle := filepath.Dir(filepath.Dir(filepath.Dir(exe)))
	if !strings.HasSuffix(filepath.Base(bundle), ".app") || exe != filepath.Join(bundle, "Contents", "MacOS", macExecutable) {
		return errors.New("open Oat Royalty from its installed .app bundle to update it")
	}
	dir, err := release.stage(ctx, client, filepath.Dir(bundle))
	if err != nil {
		return err
	}
	keepBackup := false
	defer func() {
		if !keepBackup {
			os.RemoveAll(dir)
		}
	}()
	staged := filepath.Join(dir, macBundleName)
	if err := unpackBundle(filepath.Join(dir, payloadName), dir); err != nil {
		return fmt.Errorf("unpack macOS update: %w", err)
	}
	// Verify the bundle seal and app identity. This accepts our ad-hoc signature; it is not notarization.
	if output, err := exec.CommandContext(ctx, "/usr/bin/codesign", "--verify", "--strict", "-R", `=identifier "com.github.fepozopo.oat-royalty"`, staged).CombinedOutput(); err != nil {
		return fmt.Errorf("verify macOS bundle: %w: %s", err, strings.TrimSpace(string(output)))
	}
	// RENAME_SWAP exchanges whole bundles in one filesystem operation and leaves the old one available for rollback.
	if err := unix.RenameatxNp(unix.AT_FDCWD, staged, unix.AT_FDCWD, bundle, unix.RENAME_SWAP); err != nil {
		return fmt.Errorf("swap macOS bundles: %w", err)
	}
	// Launch a new instance instead of having Launch Services activate the still-running old one.
	if output, err := exec.Command("/usr/bin/open", "-n", bundle).CombinedOutput(); err != nil {
		if rollback := unix.RenameatxNp(unix.AT_FDCWD, staged, unix.AT_FDCWD, bundle, unix.RENAME_SWAP); rollback != nil {
			keepBackup = true
			return fmt.Errorf("could not reopen or restore the app; the previous copy is at %s: %w", staged, rollback)
		}
		return fmt.Errorf("could not reopen the update; restored the previous app: %w: %s", err, strings.TrimSpace(string(output)))
	}
	return nil
}

// unpackBundle extracts one regular app bundle into parent, preserving executable permissions.
func unpackBundle(archive, parent string) error {
	reader, err := zip.OpenReader(archive)
	if err != nil {
		return err
	}
	defer reader.Close()
	root, err := os.OpenRoot(parent)
	if err != nil {
		return err
	}
	defer root.Close()
	var size uint64
	for _, entry := range reader.File {
		name := strings.TrimSuffix(entry.Name, "/")
		if !filepath.IsLocal(name) || filepath.Clean(name) != name || (name != macBundleName && !strings.HasPrefix(name, macBundleName+"/")) {
			return fmt.Errorf("unexpected archive path %q", entry.Name)
		}
		mode := entry.Mode()
		if mode.IsDir() {
			if err := root.MkdirAll(name, 0755); err != nil {
				return err
			}
			continue
		}
		if !mode.IsRegular() || entry.UncompressedSize64 > maxAssetBytes-size {
			return fmt.Errorf("unsupported archive entry %q", entry.Name)
		}
		size += entry.UncompressedSize64
		if err := root.MkdirAll(filepath.Dir(name), 0755); err != nil {
			return err
		}
		if err := unpackFile(root, entry, name); err != nil {
			return err
		}
	}
	return nil
}

// unpackFile copies one ZIP entry without following archive links or overwriting another entry.
func unpackFile(root *os.Root, entry *zip.File, name string) error {
	in, err := entry.Open()
	if err != nil {
		return err
	}
	defer in.Close()
	// Keep only read/write permissions and the executable bit, not special Unix mode bits.
	out, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644|(entry.Mode()&0111))
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	return errors.Join(err, out.Close())
}
