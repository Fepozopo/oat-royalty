package update

import (
	"io"
	"os"
	"os/exec"
	"testing"

	"golang.org/x/sys/windows"
)

// TestWaitForAppExit verifies normal exit and automatic termination using real
// process handles and a zero-length grace period.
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
		name          string
		alreadyExited bool
		wantExitCode  uint32
	}{
		{name: "normal exit", alreadyExited: true, wantExitCode: 0},
		{name: "automatic force quit", wantExitCode: 1},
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
			// Add query access to the updater's wait and terminate rights so the test can verify the child's exit code.
			handle, err := windows.OpenProcess(windows.SYNCHRONIZE|windows.PROCESS_TERMINATE|windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(cmd.Process.Pid))
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { windows.CloseHandle(handle) })
			if tc.alreadyExited {
				stdin.Close()
				// Wait for Windows to signal normal exit before testing the already-exited path.
				if status, err := windows.WaitForSingleObject(handle, windows.INFINITE); err != nil || status != windows.WAIT_OBJECT_0 {
					t.Fatalf("normal fixture exit: got status %d, error %v; want WAIT_OBJECT_0 and no error", status, err)
				}
			}
			if exited, err := waitForAppExit(handle, 0); !exited || err != nil {
				t.Fatalf("already exited=%t, grace=0: got exited=%t, error=%v; want exited=true and no error", tc.alreadyExited, exited, err)
			}
			// Read the OS exit code without blocking; a child that is still running also fails this check.
			var code uint32
			if err := windows.GetExitCodeProcess(handle, &code); err != nil || code != tc.wantExitCode {
				t.Errorf("already exited=%t, grace=0: got exit code %d, error=%v; want %d and no error", tc.alreadyExited, code, err, tc.wantExitCode)
			}
		})
	}
}
