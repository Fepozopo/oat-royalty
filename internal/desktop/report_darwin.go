package desktop

import (
	"fmt"
	"os/exec"
	"strings"
)

// showSavedReport opens the workbook at path in its default app, or selects it in Finder when reveal is true.
// It returns an error if macOS rejects the request.
func showSavedReport(path string, reveal bool) error {
	args := []string{path}
	if reveal {
		args = []string{"-R", path}
	}
	// macOS open delegates to Launch Services; pass the absolute path as a single argument without a shell.
	output, err := exec.Command("/usr/bin/open", args...).CombinedOutput()
	if err != nil {
		if message := strings.TrimSpace(string(output)); message != "" {
			return fmt.Errorf("%s: %w", message, err)
		}
	}
	return err
}
