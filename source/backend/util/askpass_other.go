//go:build !darwin

package util

import "context"

// PromptSystemPassword is not yet implemented on non-macOS platforms.
func PromptSystemPassword(_ context.Context, _, _ string) (string, error) {
	return "", ErrElevationUnsupported
}
