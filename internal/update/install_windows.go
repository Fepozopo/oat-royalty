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
	helperName         = "updater.exe"
	applyMode          = "--apply-update"
	finishMode         = "--finish-update"
	shutdownGraceMS    = 5_000
	forceQuitTimeoutMS = 30_000 // Windows may still be canceling pending I/O after termination is requested.
	updateCaption      = "Oat Royalty update"
)

// Install downloads and verifies the update, then starts a helper to wait for the caller and swap the executable.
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
	process, err := startAfterExit(helper, applyMode, exe)
	if err != nil {
		os.RemoveAll(dir)
		return fmt.Errorf("start updater: %w", err)
	}
	go func() {
		// If the old app is still alive after cancellation, it can delete the now-unlocked helper.
		if _, err := process.Wait(); err == nil {
			os.RemoveAll(dir)
		}
	}()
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
	exe, err := os.Executable()
	if err != nil {
		showUpdateError(err)
		return true
	}
	if args[0] == finishMode {
		if validStage(args[2], exe) {
			if _, err := waitForExit(args[1], finishMode); err != nil {
				showUpdateError(err)
				return true
			}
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
	payload := filepath.Join(stage, payloadName)
	defer os.Remove(payload)
	exited, err := waitForExit(args[1], applyMode)
	if err != nil {
		showUpdateError(err)
	}
	if !exited {
		return true
	}
	if err := replaceExecutable(payload, target); err != nil {
		showUpdateError(fmt.Errorf("could not replace %s: %w", target, err))
	}
	// Relaunch the installed path, whether it now contains the update or the untouched original.
	process, err := startAfterExit(target, finishMode, stage)
	if err != nil {
		showUpdateError(fmt.Errorf("could not reopen %s: %w", target, err))
	} else {
		process.Release()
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

// startAfterExit launches path with an inherited handle to this process and returns the child process.
// Only the apply helper receives permission to terminate the process it is waiting on.
func startAfterExit(path, mode, pathArg string) (*os.Process, error) {
	access := uint32(windows.SYNCHRONIZE)
	if mode == applyMode {
		access |= windows.PROCESS_TERMINATE
	}
	// Inheriting a process handle avoids racing with process exit or PID reuse between launch and wait.
	handle, err := windows.OpenProcess(access, true, uint32(os.Getpid()))
	if err != nil {
		return nil, err
	}
	defer windows.CloseHandle(handle)
	cmd := exec.Command(path, mode, strconv.FormatUint(uint64(handle), 16), pathArg)
	cmd.SysProcAttr = &syscall.SysProcAttr{AdditionalInheritedHandles: []syscall.Handle{syscall.Handle(handle)}}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return cmd.Process, nil
}

// waitForExit waits on and releases the inherited handle. It reports false if the process did not exit.
func waitForExit(arg, mode string) (bool, error) {
	n, err := strconv.ParseUint(arg, 16, strconv.IntSize)
	if err != nil || n == 0 {
		return false, errors.New("invalid updater process handle")
	}
	handle := windows.Handle(n)
	defer windows.CloseHandle(handle)
	if mode == applyMode {
		return waitForAppExit(handle, shutdownGraceMS, confirmForceQuit)
	}
	return processExited(handle, windows.INFINITE)
}

// waitForAppExit gives the app timeoutMS to exit, then asks confirm before terminating it.
// It returns true only after Windows has signaled that the process is gone.
func waitForAppExit(handle windows.Handle, timeoutMS uint32, confirm func() (bool, error)) (bool, error) {
	exited, err := processExited(handle, timeoutMS)
	if exited || err != nil {
		return exited, err
	}
	confirmed, err := confirm()
	if !confirmed || err != nil {
		return false, err
	}
	// TerminateProcess only initiates termination; Windows may still be releasing the executable.
	if err := windows.TerminateProcess(handle, 1); err != nil {
		// The app may have finished its normal shutdown while the prompt was open.
		if exited, _ := processExited(handle, 0); exited {
			return true, nil
		}
		return false, fmt.Errorf("force quit Oat Royalty: %w", err)
	}
	exited, err = processExited(handle, forceQuitTimeoutMS)
	if !exited && err == nil {
		err = errors.New("Oat Royalty did not exit after force quit; the update was not installed")
	}
	return exited, err
}

// processExited waits up to timeoutMS for Windows to signal the process handle, distinguishing timeout from errors.
func processExited(handle windows.Handle, timeoutMS uint32) (bool, error) {
	status, err := windows.WaitForSingleObject(handle, timeoutMS)
	if err != nil {
		return false, fmt.Errorf("wait for process exit: %w", err)
	}
	switch status {
	case windows.WAIT_OBJECT_0:
		return true, nil
	case uint32(windows.WAIT_TIMEOUT):
		return false, nil
	default:
		return false, fmt.Errorf("unexpected updater wait status %d", status)
	}
}

// confirmForceQuit asks for explicit approval to force quit and install. Cancel is the default.
func confirmForceQuit() (bool, error) {
	const idOK = 1 // Win32 MessageBox result for the OK button.
	message := fmt.Sprintf("Oat Royalty did not exit within %d seconds.\n\nSelect OK to force quit and install the update, or Cancel to leave the installed app unchanged.", shutdownGraceMS/1000)
	text, _ := windows.UTF16PtrFromString(message)
	caption, _ := windows.UTF16PtrFromString(updateCaption)
	// The helper owns no Gio window and may be prompting while the old window is unresponsive.
	choice, err := windows.MessageBox(0, text, caption, windows.MB_OKCANCEL|windows.MB_DEFBUTTON2|windows.MB_ICONWARNING|windows.MB_SETFOREGROUND)
	if err != nil {
		return false, fmt.Errorf("show force-quit prompt: %w", err)
	}
	return choice == idOK, nil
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
	caption, _ := windows.UTF16PtrFromString(updateCaption)
	// A native message box is visible even though the helper has no console or Gio window.
	windows.MessageBox(0, text, caption, windows.MB_OK|windows.MB_ICONERROR)
}
