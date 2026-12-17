package util

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestHelperAskpass lets unit tests exercise the real SUDO_ASKPASS wrapper
// script end-to-end by spawning the test binary itself in askpass client mode.
func TestHelperAskpass(t *testing.T) {
	if len(os.Args) >= 3 && os.Args[len(os.Args)-2] == askpassFlag {
		HandleAskpass(os.Args[len(os.Args)-2:])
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
	body := "#!/bin/sh\nexec " + shellSingleQuote(exe) + " -test.run=^TestHelperAskpass$ -- \"$@\"\n"
	if err := os.WriteFile(shim, []byte(body), 0o700); err != nil {
		t.Fatalf("write shim: %v", err)
	}
	prev := askpassExecutable
	askpassExecutable = func() (string, error) { return shim, nil }
	t.Cleanup(func() { askpassExecutable = prev })
}

func TestRunWiresGenericAskpassAndRetries(t *testing.T) {
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("no sh on this machine")
	}
	useTestAskpassHelper(t)

	var got []ElevationRequest
	ctx := WithElevation(context.Background(), ElevationRequest{
		Action:  "install",
		Package: "docker",
		Manager: "Homebrew",
	}, func(_ context.Context, req ElevationRequest) (string, error) {
		got = append(got, req)
		if req.Attempt == 1 {
			return "first-pass", nil
		}
		return "second-pass", nil
	})

	// Simulate a tool invoking $SUDO_ASKPASS twice (e.g. sudo retry after a
	// mistyped password) and printing both secrets.
	res, err := Run(ctx, sh, []string{"-c", `p1=$("$SUDO_ASKPASS" "Password:"); p2=$("$SUDO_ASKPASS" "Sorry, try again:"); printf '%s|%s' "$p1" "$p2"`}, nil)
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
	if got[1].Prompt != "Sorry, try again:" || got[1].Attempt != 2 {
		t.Errorf("second request = %+v", got[1])
	}
}

func TestRunAskpassDeclinedExitsNonZero(t *testing.T) {
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("no sh on this machine")
	}
	useTestAskpassHelper(t)

	ctx := WithElevation(context.Background(), ElevationRequest{
		Action:  "install",
		Package: "docker",
		Manager: "Homebrew",
	}, func(_ context.Context, _ ElevationRequest) (string, error) {
		return "", ErrElevationCancelled
	})

	res, err := Run(ctx, sh, []string{"-c", `"$SUDO_ASKPASS" "Password:"`}, nil)
	if err == nil {
		t.Fatalf("expected error when elevation is cancelled, got stdout=%q", res.Stdout)
	}
	if res.ExitCode == 0 {
		t.Errorf("exit code = 0, want non-zero")
	}
}

func TestWithoutReportingClearsElevation(t *testing.T) {
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("no sh on this machine")
	}
	ctx := WithElevation(context.Background(), ElevationRequest{Package: "docker"}, func(_ context.Context, _ ElevationRequest) (string, error) {
		return "secret", nil
	})
	quiet := WithoutReporting(ctx)
	res, err := Run(quiet, sh, []string{"-c", `printf '%s' "$SUDO_ASKPASS"`}, nil)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if strings.TrimSpace(res.Stdout) != "" {
		t.Errorf("SUDO_ASKPASS = %q, want empty on quiet probe context", res.Stdout)
	}
}

func TestRequestAskpassRejectsWrongToken(t *testing.T) {
	srv, err := startAskpass(context.Background(), elevationConfig{
		base: ElevationRequest{Package: "docker"},
		handler: func(_ context.Context, _ ElevationRequest) (string, error) {
			return "top-secret", nil
		},
	})
	if err != nil {
		t.Fatalf("startAskpass: %v", err)
	}
	defer srv.Close()

	sockPath := filepath.Join(srv.dir, "askpass.sock")
	if _, err := requestAskpass(sockPath, "wrong-token", "Password:"); !errors.Is(err, ErrElevationCancelled) {
		t.Fatalf("err = %v, want ErrElevationCancelled", err)
	}
}
