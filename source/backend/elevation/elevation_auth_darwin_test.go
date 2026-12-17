//go:build darwin

package elevation

import (
	"testing"
)

// BiometricsAvailable queries LocalAuthentication without presenting a prompt;
// it must succeed cleanly regardless of whether a Touch ID sensor is active.
func TestBiometricsAvailableDoesNotPanic(t *testing.T) {
	_ = BiometricsAvailable()
}

// Keychain helpers round-trip a secret under a test-only service name and clean
// it up afterwards.
func TestKeychainRoundTrip(t *testing.T) {
	const testService = "com.rubisco.unipac.test.elevation"
	const testAccount = "unit-test"

	t.Cleanup(func() {
		_ = deleteKeychainPassword(testService, testAccount)
	})
	_ = deleteKeychainPassword(testService, testAccount)

	if hasKeychainPassword(testService, testAccount) {
		t.Fatal("test keychain item already exists after cleanup")
	}
	if err := saveKeychainPassword(testService, testAccount, "first-secret"); err != nil {
		// Headless CI or locked keychains cannot write to the login keychain.
		t.Skipf("login keychain unavailable: %v", err)
	}
	if !hasKeychainPassword(testService, testAccount) {
		t.Fatal("saved keychain item was not found")
	}
	got, err := loadKeychainPassword(testService, testAccount)
	if err != nil {
		t.Fatalf("loadKeychainPassword: %v", err)
	}
	if got != "first-secret" {
		t.Fatalf("password = %q, want %q", got, "first-secret")
	}

	// Updating replaces the existing item in place.
	if err := saveKeychainPassword(testService, testAccount, "updated-secret"); err != nil {
		t.Fatalf("update keychain password: %v", err)
	}
	got, err = loadKeychainPassword(testService, testAccount)
	if err != nil {
		t.Fatalf("load updated password: %v", err)
	}
	if got != "updated-secret" {
		t.Fatalf("updated password = %q, want %q", got, "updated-secret")
	}

	if err := deleteKeychainPassword(testService, testAccount); err != nil {
		t.Fatalf("deleteKeychainPassword: %v", err)
	}
	if hasKeychainPassword(testService, testAccount) {
		t.Fatal("deleted keychain item still exists")
	}
}
