//go:build !darwin

package util

import "context"

// BiometricsAvailable reports whether native biometric authentication is
// available on this platform.
func BiometricsAvailable() bool { return false }

// AuthenticateBiometrics is unsupported on non-macOS platforms.
func AuthenticateBiometrics(_ context.Context, _ string) error {
	return ErrElevationUnsupported
}

// HasSavedElevationPassword reports whether a saved password exists.
func HasSavedElevationPassword() bool { return false }

// LoadSavedElevationPassword is unsupported on non-macOS platforms.
func LoadSavedElevationPassword() (string, error) { return "", ErrElevationUnsupported }

// SaveElevationPassword is unsupported on non-macOS platforms.
func SaveElevationPassword(_ string) error { return ErrElevationUnsupported }

// DeleteSavedElevationPassword is a no-op on non-macOS platforms.
func DeleteSavedElevationPassword() error { return nil }
