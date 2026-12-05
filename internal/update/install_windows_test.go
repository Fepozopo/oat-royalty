package update

import (
	"io"
	"os"
	"os/exec"
	"testing"

	"golang.org/x/sys/windows"
)

// TestWaitForAppExit checks the shutdown policy against real process handles without waiting out the grace period.
func TestWaitForAppExit(t *testing.T) {
	const fixture = "OAT_ROYALTY_TEST_SHUTDOWN_CHILD"
	if os.Getenv(fixture) == "1" {
		// The parent can trigger a normal exit by closing stdin, or exercise force quit while it stays open.
		if _, err := io.Copy(io.Discard, os.Stdin); err != nil {
			t.Fatal(err)
		}
		return
	}

	for _, tc := range []struct {
		name                   string
		alreadyExited, confirm bool
		wantPrompt, wantExited bool
	}{
		{name: "normal exit", alreadyExited: true, wantExited: true},
		{name: "cancel", wantPrompt: true},
		{name: "force quit", confirm: true, wantPrompt: true, wantExited: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			exe, err := os.Executable()
			if err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command(exe, "-test.run=^TestWaitForAppExit$")
			cmd.Env = append(cmd.Environ(), fixture+"=1")
			stdin, err := cmd.StdinPipe()
			if err != nil {
				t.Fatal(err)
			}
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				stdin.Close()
				cmd.Wait()
			})
			// Use the same wait and terminate rights as the updater, but point the handle at the fixture only.
			handle, err := windows.OpenProcess(windows.SYNCHRONIZE|windows.PROCESS_TERMINATE, false, uint32(cmd.Process.Pid))
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { windows.CloseHandle(handle) })
			if tc.alreadyExited {
				stdin.Close()
				if status, err := windows.WaitForSingleObject(handle, windows.INFINITE); err != nil || status != windows.WAIT_OBJECT_0 {
					t.Fatalf("normal fixture exit: got status %d, error %v; want WAIT_OBJECT_0 and no error", status, err)
				}
			}
			prompted := false
			exited, err := waitForAppExit(handle, 0, func() (bool, error) {
				prompted = true
				return tc.confirm, nil
			})
			if exited != tc.wantExited || prompted != tc.wantPrompt || err != nil {
				t.Errorf("already exited=%t, confirm=%t: got exited=%t, prompted=%t, error=%v; want exited=%t, prompted=%t, no error", tc.alreadyExited, tc.confirm, exited, prompted, err, tc.wantExited, tc.wantPrompt)
			}
			wantStatus := uint32(windows.WAIT_TIMEOUT)
			if tc.wantExited {
				wantStatus = windows.WAIT_OBJECT_0
			}
			// Poll the kernel separately to ensure cancellation left the fixture alive and force quit did not.
			if status, err := windows.WaitForSingleObject(handle, 0); status != wantStatus || err != nil {
				t.Errorf("already exited=%t, confirm=%t: got kernel status %d, error %v; want %d and no error", tc.alreadyExited, tc.confirm, status, err, wantStatus)
			}
		})
	}
}
