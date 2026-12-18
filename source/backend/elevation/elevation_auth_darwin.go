//go:build darwin

package elevation

import (
	"context"
	"errors"
	"fmt"
	"os/user"
	"runtime"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

const (
	laPolicyBiometrics  = 1 // LAPolicyDeviceOwnerAuthenticationWithBiometrics
	laErrorUserCancel   = -2
	laErrorSystemCancel = -4
	keychainServiceName = "com.rubisco.unipac.sudo"
	errSecItemNotFound  = -25300
	errSecSuccess       = 0
)

var (
	laInitOnce sync.Once
	laInitErr  error

	secInitOnce sync.Once
	secInitErr  error
	keychainMu  sync.Mutex

	secAddGenericPassword        func(keychain uintptr, serviceLen uint32, service *byte, accountLen uint32, account *byte, passLen uint32, pass *byte, itemRef *uintptr) int32
	secFindGenericPassword       func(keychain uintptr, serviceLen uint32, service *byte, accountLen uint32, account *byte, passLen *uint32, passData *unsafe.Pointer, itemRef *uintptr) int32
	secModifyAttributesData      func(itemRef uintptr, attrList uintptr, length uint32, data *byte) int32
	secItemDelete                func(itemRef uintptr) int32
	secItemFreeContent           func(attrList uintptr, data unsafe.Pointer) int32
	secGetUserInteractionAllowed func(state *uint8) int32
	secSetUserInteractionAllowed func(state uint8) int32
	cfRelease                    func(ref uintptr)

	selAlloc              objc.SEL
	selInit               objc.SEL
	selRelease            objc.SEL
	selInvalidate         objc.SEL
	selCanEvaluatePolicy  objc.SEL
	selEvaluatePolicy     objc.SEL
	selStringWithUTF8     objc.SEL
	selAutoreleasePoolNew objc.SEL
	selDrain              objc.SEL
	selCode               objc.SEL
)

func initLocalAuth() error {
	laInitOnce.Do(func() {
		if _, err := purego.Dlopen("/System/Library/Frameworks/LocalAuthentication.framework/LocalAuthentication", purego.RTLD_LAZY|purego.RTLD_GLOBAL); err != nil {
			laInitErr = fmt.Errorf("load LocalAuthentication: %w", err)
			return
		}
		if _, err := purego.Dlopen("/System/Library/Frameworks/Foundation.framework/Foundation", purego.RTLD_LAZY|purego.RTLD_GLOBAL); err != nil {
			laInitErr = fmt.Errorf("load Foundation: %w", err)
			return
		}
		selAlloc = objc.RegisterName("alloc")
		selInit = objc.RegisterName("init")
		selRelease = objc.RegisterName("release")
		selInvalidate = objc.RegisterName("invalidate")
		selCanEvaluatePolicy = objc.RegisterName("canEvaluatePolicy:error:")
		selEvaluatePolicy = objc.RegisterName("evaluatePolicy:localizedReason:reply:")
		selStringWithUTF8 = objc.RegisterName("stringWithUTF8String:")
		selAutoreleasePoolNew = objc.RegisterName("new")
		selDrain = objc.RegisterName("drain")
		selCode = objc.RegisterName("code")
	})
	return laInitErr
}

func initSecurity() error {
	secInitOnce.Do(func() {
		secLib, err := purego.Dlopen("/System/Library/Frameworks/Security.framework/Security", purego.RTLD_LAZY|purego.RTLD_GLOBAL)
		if err != nil {
			secInitErr = fmt.Errorf("load Security: %w", err)
			return
		}
		cfLib, err := purego.Dlopen("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation", purego.RTLD_LAZY|purego.RTLD_GLOBAL)
		if err != nil {
			secInitErr = fmt.Errorf("load CoreFoundation: %w", err)
			return
		}
		purego.RegisterLibFunc(&secAddGenericPassword, secLib, "SecKeychainAddGenericPassword")
		purego.RegisterLibFunc(&secFindGenericPassword, secLib, "SecKeychainFindGenericPassword")
		purego.RegisterLibFunc(&secModifyAttributesData, secLib, "SecKeychainItemModifyAttributesAndData")
		purego.RegisterLibFunc(&secItemDelete, secLib, "SecKeychainItemDelete")
		purego.RegisterLibFunc(&secItemFreeContent, secLib, "SecKeychainItemFreeContent")
		purego.RegisterLibFunc(&secGetUserInteractionAllowed, secLib, "SecKeychainGetUserInteractionAllowed")
		purego.RegisterLibFunc(&secSetUserInteractionAllowed, secLib, "SecKeychainSetUserInteractionAllowed")
		purego.RegisterLibFunc(&cfRelease, cfLib, "CFRelease")
	})
	return secInitErr
}

func withAutoreleasePool(fn func()) {
	// Cocoa autorelease pools are thread-local; pin the goroutine to one OS
	// thread across creation and drain (LIFO defers drain before unlocking).
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	pool := objc.ID(objc.GetClass("NSAutoreleasePool")).Send(selAutoreleasePoolNew)
	defer pool.Send(selDrain)
	fn()
}

// withNonInteractiveKeychain runs fn with Keychain user interaction disabled so
// a locked login Keychain fails fast instead of blocking task cancellation on
// an uninterruptible system unlock dialog.
func withNonInteractiveKeychain(fn func() error) error {
	if err := initSecurity(); err != nil {
		return err
	}
	keychainMu.Lock()
	defer keychainMu.Unlock()

	var prev uint8 = 1
	havePrev := secGetUserInteractionAllowed(&prev) == errSecSuccess
	_ = secSetUserInteractionAllowed(0)
	if havePrev {
		defer func() { _ = secSetUserInteractionAllowed(prev) }()
	} else {
		defer func() { _ = secSetUserInteractionAllowed(1) }()
	}
	return fn()
}

// BiometricsAvailable reports whether Touch ID (or another macOS biometric
// sensor) is enrolled and currently usable on this machine.
func BiometricsAvailable() bool {
	if err := initLocalAuth(); err != nil {
		return false
	}
	var available bool
	withAutoreleasePool(func() {
		cls := objc.GetClass("LAContext")
		if cls == 0 {
			return
		}
		laCtx := objc.ID(cls).Send(selAlloc).Send(selInit)
		if laCtx == 0 {
			return
		}
		defer laCtx.Send(selRelease)
		available = objc.Send[bool](laCtx, selCanEvaluatePolicy, uintptr(laPolicyBiometrics), uintptr(0))
	})
	return available
}

// AuthenticateBiometrics prompts the user with the native macOS Touch ID sheet.
// Cancelling ctx dismisses the sheet via LAContext.invalidate.
func AuthenticateBiometrics(ctx context.Context, reason string) error {
	if err := initLocalAuth(); err != nil {
		return ErrUnsupported
	}
	cls := objc.GetClass("LAContext")
	nsStrCls := objc.GetClass("NSString")
	if cls == 0 || nsStrCls == 0 {
		return ErrUnsupported
	}

	var (
		laCtx   objc.ID
		started bool
	)
	type laResult struct {
		ok   bool
		code int
	}
	resCh := make(chan laResult, 1)
	blk := objc.NewBlock(func(_ objc.Block, success bool, nsErr objc.ID) {
		var code int
		if !success && nsErr != 0 {
			code = objc.Send[int](nsErr, selCode)
		}
		select {
		case resCh <- laResult{ok: success, code: code}:
		default:
		}
	})
	defer blk.Release()

	withAutoreleasePool(func() {
		laCtx = objc.ID(cls).Send(selAlloc).Send(selInit)
		if laCtx == 0 {
			return
		}
		if !objc.Send[bool](laCtx, selCanEvaluatePolicy, uintptr(laPolicyBiometrics), uintptr(0)) {
			laCtx.Send(selRelease)
			laCtx = 0
			return
		}
		reasonNS := objc.ID(nsStrCls).Send(selStringWithUTF8, reason)
		laCtx.Send(selEvaluatePolicy, uintptr(laPolicyBiometrics), reasonNS, blk)
		started = true
	})
	if !started {
		return ErrUnsupported
	}
	defer laCtx.Send(selRelease)

	select {
	case res := <-resCh:
		if !res.ok {
			if res.code == laErrorUserCancel || res.code == laErrorSystemCancel {
				return ErrCancelled
			}
			return fmt.Errorf("biometric authentication failed (code %d)", res.code)
		}
		return nil
	case <-ctx.Done():
		laCtx.Send(selInvalidate)
		return ctx.Err()
	}
}

func currentAccountName() string {
	if u, err := user.Current(); err == nil && u.Username != "" {
		return u.Username
	}
	return "default"
}

// HasSavedPassword reports whether a saved administrator password exists in the
// user's macOS login Keychain without reading its secret bytes.
func HasSavedPassword() bool {
	return hasKeychainPassword(keychainServiceName, currentAccountName())
}

// LoadSavedPassword reads the saved administrator password from the user's
// macOS login Keychain. Callers must gate this behind biometric auth.
func LoadSavedPassword() (string, error) {
	return loadKeychainPassword(keychainServiceName, currentAccountName())
}

// SavePassword stores or updates the administrator password in the user's macOS
// login Keychain.
func SavePassword(password string) error {
	return saveKeychainPassword(keychainServiceName, currentAccountName(), password)
}

// DeleteSavedPassword removes any saved administrator password from the user's
// macOS login Keychain.
func DeleteSavedPassword() error {
	return deleteKeychainPassword(keychainServiceName, currentAccountName())
}

func bytesPtr(b []byte) *byte {
	if len(b) == 0 {
		return nil
	}
	return &b[0]
}

func hasKeychainPassword(service, account string) bool {
	var found bool
	_ = withNonInteractiveKeychain(func() error {
		svcBytes := []byte(service)
		accBytes := []byte(account)
		var itemRef uintptr
		status := secFindGenericPassword(
			0,
			uint32(len(svcBytes)), bytesPtr(svcBytes),
			uint32(len(accBytes)), bytesPtr(accBytes),
			nil, nil, &itemRef,
		)
		if itemRef != 0 {
			cfRelease(itemRef)
		}
		found = status == errSecSuccess
		return nil
	})
	return found
}

func loadKeychainPassword(service, account string) (string, error) {
	var secret string
	err := withNonInteractiveKeychain(func() error {
		svcBytes := []byte(service)
		accBytes := []byte(account)
		var (
			passLen  uint32
			passData unsafe.Pointer
			itemRef  uintptr
		)
		status := secFindGenericPassword(
			0,
			uint32(len(svcBytes)), bytesPtr(svcBytes),
			uint32(len(accBytes)), bytesPtr(accBytes),
			&passLen, &passData, &itemRef,
		)
		if itemRef != 0 {
			defer cfRelease(itemRef)
		}
		if status != errSecSuccess {
			return fmt.Errorf("keychain lookup failed (status %d)", status)
		}
		if passData != nil {
			defer secItemFreeContent(0, passData)
		}
		if passLen == 0 || passData == nil {
			return nil
		}
		// Copy the C buffer into a Go string before freeing it.
		raw := unsafe.Slice((*byte)(passData), int(passLen))
		secret = string(raw)
		return nil
	})
	return secret, err
}

func saveKeychainPassword(service, account, password string) error {
	return withNonInteractiveKeychain(func() error {
		svcBytes := []byte(service)
		accBytes := []byte(account)
		passBytes := []byte(password)

		var itemRef uintptr
		findStatus := secFindGenericPassword(
			0,
			uint32(len(svcBytes)), bytesPtr(svcBytes),
			uint32(len(accBytes)), bytesPtr(accBytes),
			nil, nil, &itemRef,
		)
		if findStatus == errSecSuccess && itemRef != 0 {
			defer cfRelease(itemRef)
			status := secModifyAttributesData(itemRef, 0, uint32(len(passBytes)), bytesPtr(passBytes))
			if status != errSecSuccess {
				return fmt.Errorf("keychain update failed (status %d)", status)
			}
			return nil
		}
		if itemRef != 0 {
			cfRelease(itemRef)
		}

		status := secAddGenericPassword(
			0,
			uint32(len(svcBytes)), bytesPtr(svcBytes),
			uint32(len(accBytes)), bytesPtr(accBytes),
			uint32(len(passBytes)), bytesPtr(passBytes),
			nil,
		)
		if status != errSecSuccess {
			return fmt.Errorf("keychain add failed (status %d)", status)
		}
		return nil
	})
}

func deleteKeychainPassword(service, account string) error {
	return withNonInteractiveKeychain(func() error {
		svcBytes := []byte(service)
		accBytes := []byte(account)
		var itemRef uintptr
		status := secFindGenericPassword(
			0,
			uint32(len(svcBytes)), bytesPtr(svcBytes),
			uint32(len(accBytes)), bytesPtr(accBytes),
			nil, nil, &itemRef,
		)
		if status == errSecItemNotFound {
			return nil
		}
		if status != errSecSuccess {
			return fmt.Errorf("keychain lookup for delete failed (status %d)", status)
		}
		if itemRef == 0 {
			return errors.New("keychain returned empty item ref")
		}
		defer cfRelease(itemRef)
		if delStatus := secItemDelete(itemRef); delStatus != errSecSuccess {
			return fmt.Errorf("keychain delete failed (status %d)", delStatus)
		}
		return nil
	})
}
