package util

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/RUBisco0211/unipac/source/backend/elevation"
)

// TestHelperAskpass lets unit tests exercise the real SUDO_ASKPASS wrapper
// script end-to-end by spawning the test binary itself in askpass client mode.
func TestHelperAskpass(t *testing.T) {
	if len(os.Args) >= 3 && os.Args[len(os.Args)-2] == elevation.AskpassFlag {
		elevation.HandleAskpass(os.Args[len(os.Args)-2:])
	}
}

func useTestAskpassHelper(t *testing.T) {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatalf("os.Executable: %v", err)
	}
	dir := t.TempDir()
	// Wrap the test binary so it runs only TestHelperAskpass instead of the full
	// test suite when invoked by the SUDO_ASKPASS script.
	shim := filepath.Join(dir, "askpass-shim.sh")
	quotedExe := "'" + strings.ReplaceAll(exe, "'", `'\''`) + "'"
	body := "#!/bin/sh\nexec " + quotedExe + " -test.run=^TestHelperAskpass$ -- \"$@\"\n"
	if err := os.WriteFile(shim, []byte(body), 0o700); err != nil {
		t.Fatalf("write shim: %v", err)
	}
	restore := elevation.SetAskpassExecutable(func() (string, error) { return shim, nil })
	t.Cleanup(restore)
}

func TestRunWiresGenericAskpassAndRetries(t *testing.T) {
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("no sh on this machine")
	}
	useTestAskpassHelper(t)

	var got []elevation.Request
	ctx := elevation.With(context.Background(), elevation.Request{
		Action:  "install",
		Package: "docker",
		Manager: "Homebrew",
	}, func(_ context.Context, req elevation.Request) (string, error) {
		got = append(got, req)
		if req.Attempt == 1 {
			return "first-pass", nil
		}
		return "second-pass", nil
	})

	// Simulate a tool invoking $SUDO_ASKPASS twice in one command.
	res, err := Run(ctx, sh, []string{"-c", `p1=$("$SUDO_ASKPASS" "Password:"); p2=$("$SUDO_ASKPASS" "Password:"); printf '%s|%s' "$p1" "$p2"`}, nil)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if res.Stdout != "first-pass|second-pass" {
		t.Fatalf("stdout = %q, want %q", res.Stdout, "first-pass|second-pass")
	}
	if len(got) != 2 {
		t.Fatalf("requests = %d, want 2: %+v", len(got), got)
	}
	if got[0].Action != "install" || got[0].Package != "docker" || got[0].Manager != "Homebrew" ||
		got[0].Prompt != "Password:" || got[0].Attempt != 1 {
		t.Errorf("first request = %+v", got[0])
	}
	if got[1].Prompt != "Password:" || got[1].Attempt != 2 {
		t.Errorf("second request = %+v, want Attempt=2", got[1])
	}
}

func TestRunAskpassDeclinedExitsNonZero(t *testing.T) {
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("no sh on this machine")
	}
	useTestAskpassHelper(t)

	called := false
	ctx := elevation.With(context.Background(), elevation.Request{
		Action:  "install",
		Package: "docker",
		Manager: "Homebrew",
	}, func(_ context.Context, _ elevation.Request) (string, error) {
		called = true
		return "", elevation.ErrCancelled
	})

	res, err := Run(ctx, sh, []string{"-c", `"$SUDO_ASKPASS" "Password:"`}, nil)
	if err == nil {
		t.Fatalf("expected error when elevation is cancelled, got stdout=%q", res.Stdout)
	}
	if !called {
		t.Fatal("elevation handler was not invoked")
	}
	if res.ExitCode != 1 {
		t.Errorf("exit code = %d, want 1", res.ExitCode)
	}
}

func TestWithoutReportingClearsElevation(t *testing.T) {
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("no sh on this machine")
	}
	const ambient = "/ambient/custom-askpass"
	t.Setenv("SUDO_ASKPASS", ambient)

	ctx := elevation.With(context.Background(), elevation.Request{Package: "docker"}, func(_ context.Context, _ elevation.Request) (string, error) {
		return "secret", nil
	})
	quiet := WithoutReporting(ctx)
	res, err := Run(quiet, sh, []string{"-c", `printf '%s' "$SUDO_ASKPASS"`}, nil)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if strings.TrimSpace(res.Stdout) != ambient {
		t.Errorf("SUDO_ASKPASS = %q, want preserved ambient %q", res.Stdout, ambient)
	}
}
