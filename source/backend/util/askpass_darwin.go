//go:build darwin

package util

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"strings"
)

const macOSPasswordScript = `on run argv
	set msg to item 1 of argv
	set ttl to item 2 of argv
	text returned of (display dialog msg with title ttl default answer "" with hidden answer with icon caution)
end run`

// PromptSystemPassword opens the native macOS password dialog via osascript and
// returns the entered password without trimming meaningful spaces, or
// ErrElevationCancelled when the user dismisses the dialog.
func PromptSystemPassword(ctx context.Context, title, message string) (string, error) {
	cmd := exec.CommandContext(ctx, "osascript", "-e", macOSPasswordScript, "--", message, title)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err := cmd.Run()
	if err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		errText := stderr.String()
		if strings.Contains(errText, "-128") || strings.Contains(strings.ToLower(errText), "cancel") {
			return "", ErrElevationCancelled
		}
		return "", fmt.Errorf("system password prompt failed: %w", err)
	}
	return strings.TrimRight(stdout.String(), "\r\n"), nil
}
