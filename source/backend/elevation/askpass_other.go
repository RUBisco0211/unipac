//go:build !darwin

package elevation

import "context"

// PromptSystemPassword is not yet implemented on non-macOS platforms.
func PromptSystemPassword(_ context.Context, _, _ string) (string, error) {
	return "", ErrUnsupported
}
