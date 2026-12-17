//go:build !darwin

package elevation

import "context"

// BiometricsAvailable reports whether native biometric authentication is
// available on this platform.
func BiometricsAvailable() bool { return false }

// AuthenticateBiometrics is unsupported on non-macOS platforms.
func AuthenticateBiometrics(_ context.Context, _ string) error {
	return ErrUnsupported
}

// HasSavedPassword reports whether a saved password exists.
func HasSavedPassword() bool { return false }

// LoadSavedPassword is unsupported on non-macOS platforms.
func LoadSavedPassword() (string, error) { return "", ErrUnsupported }

// SavePassword is unsupported on non-macOS platforms.
func SavePassword(_ string) error { return ErrUnsupported }

// DeleteSavedPassword is a no-op on non-macOS platforms.
func DeleteSavedPassword() error { return nil }
