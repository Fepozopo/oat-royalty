package update

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"golang.org/x/sys/windows"
)

const (
	helperName = "updater.exe"
	applyMode  = "--apply-update"
	finishMode = "--finish-update"
)

// Install downloads and verifies the update, then starts a helper to swap it after the caller quits.
func Install(ctx context.Context, release Release) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	dir, err := release.stage(ctx, client, filepath.Dir(exe))
	if err != nil {
		return err
	}
	helper := filepath.Join(dir, helperName)
	if err := copyHelper(exe, helper); err != nil {
		os.RemoveAll(dir)
		return fmt.Errorf("stage updater: %w", err)
	}
	if err := startAfterExit(helper, applyMode, exe); err != nil {
		os.RemoveAll(dir)
		return fmt.Errorf("start updater: %w", err)
	}
	return nil
}

// HandleStartup dispatches internal update modes before Gio initializes. It returns true when no window should open.
func HandleStartup(args []string) bool {
	if len(args) == 0 || (args[0] != applyMode && args[0] != finishMode) {
		return false
	}
	if len(args) != 3 {
		return true
	}
	if err := waitForExit(args[1]); err != nil {
		showUpdateError(err)
		return true
	}
	exe, err := os.Executable()
	if err != nil {
		showUpdateError(err)
		return true
	}
	if args[0] == finishMode {
		if validStage(args[2], exe) {
			// Remove only the files this updater created, after the helper's image is no longer locked.
			os.Remove(filepath.Join(args[2], helperName))
			os.Remove(filepath.Join(args[2], payloadName))
			os.Remove(args[2])
		}
		return false
	}
	target, stage := args[2], filepath.Dir(exe)
	if filepath.Base(exe) != helperName || !validStage(stage, target) {
		showUpdateError(errors.New("invalid update location"))
		return true
	}
	if err := replaceExecutable(filepath.Join(stage, payloadName), target); err != nil {
		showUpdateError(fmt.Errorf("could not replace %s: %w", target, err))
	}
	// Relaunch the installed path, whether it now contains the update or the untouched original.
	if err := startAfterExit(target, finishMode, stage); err != nil {
		showUpdateError(fmt.Errorf("could not reopen %s: %w", target, err))
	}
	return true
}

// validStage checks that the helper's private directory is directly beside the installed executable.
func validStage(dir, exe string) bool {
	return filepath.IsAbs(exe) && filepath.IsAbs(dir) && dir == filepath.Clean(dir) &&
		filepath.Dir(dir) == filepath.Dir(exe) && strings.HasPrefix(filepath.Base(dir), stagePrefix)
}

// copyHelper copies the running executable so the helper does not keep the installed image locked.
func copyHelper(exe, helper string) error {
	in, err := os.Open(exe)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(helper, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	return errors.Join(err, out.Close())
}

// startAfterExit launches path with a wait-only handle to this process and a single mode-specific path argument.
func startAfterExit(path, mode, pathArg string) error {
	// Inheriting a process handle avoids racing with process exit or PID reuse between launch and wait.
	handle, err := windows.OpenProcess(windows.SYNCHRONIZE, true, uint32(os.Getpid()))
	if err != nil {
		return err
	}
	defer windows.CloseHandle(handle)
	cmd := exec.Command(path, mode, strconv.FormatUint(uint64(handle), 16), pathArg)
	cmd.SysProcAttr = &syscall.SysProcAttr{AdditionalInheritedHandles: []syscall.Handle{syscall.Handle(handle)}}
	if err := cmd.Start(); err != nil {
		return err
	}
	cmd.Process.Release()
	return nil
}

// waitForExit waits on an inherited process handle and releases it before returning.
func waitForExit(arg string) error {
	n, err := strconv.ParseUint(arg, 16, strconv.IntSize)
	if err != nil || n == 0 {
		return errors.New("invalid updater process handle")
	}
	handle := windows.Handle(n)
	defer windows.CloseHandle(handle)
	status, err := windows.WaitForSingleObject(handle, windows.INFINITE)
	if err != nil {
		return err
	}
	if status != windows.WAIT_OBJECT_0 {
		return fmt.Errorf("unexpected updater wait status %d", status)
	}
	return nil
}

// replaceExecutable renames the verified file over the installed one without a copy/delete fallback.
func replaceExecutable(staged, target string) error {
	from, err := windows.UTF16PtrFromString(staged)
	if err != nil {
		return err
	}
	to, err := windows.UTF16PtrFromString(target)
	if err != nil {
		return err
	}
	// MoveFileEx replaces the destination on the same volume without first moving it out of the way.
	return windows.MoveFileEx(from, to, windows.MOVEFILE_REPLACE_EXISTING|windows.MOVEFILE_WRITE_THROUGH)
}

// showUpdateError reports a helper failure when the original Gio window may already be gone.
func showUpdateError(err error) {
	text, textErr := windows.UTF16PtrFromString(err.Error())
	if textErr != nil {
		return
	}
	caption, _ := windows.UTF16PtrFromString("Oat Royalty update")
	// A native message box is visible even though the helper has no console or Gio window.
	windows.MessageBox(0, text, caption, windows.MB_OK|windows.MB_ICONERROR)
}
