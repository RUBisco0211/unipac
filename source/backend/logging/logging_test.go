package logging

import (
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/RUBisco0211/unipac/source/backend/util"
)

// restoreLogger puts the default logger back on a discard handler, so a test
// that opened the app's log file does not leave the package writing to a closed
// one.
func restoreLogger(t *testing.T) {
	t.Helper()
	t.Cleanup(func() {
		_ = Close()
		logWriter = nil
		slog.SetDefault(slog.New(slog.NewTextHandler(io.Discard, nil)))
	})
}

// Init opens the app's log file under the app root and installs a logger that
// writes to it, which is what a bug report reads; Close is safe twice.
func TestInitWritesTheLog(t *testing.T) {
	util.AppRoot = t.TempDir()
	restoreLogger(t)

	if err := Init(DefaultConfig()); err != nil {
		t.Fatalf("init: %v", err)
	}
	slog.Info("the app started")

	if err := Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	if err := Close(); err != nil {
		t.Fatalf("a second close: %v", err)
	}

	path := filepath.Join(AppLogDir, "app.log")
	if want := filepath.Join(util.AppRoot, "logs"); AppLogDir != want {
		t.Errorf("log dir = %q, want %q", AppLogDir, want)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read the log: %v", err)
	}
	if !strings.Contains(string(data), "the app started") {
		t.Errorf("the log holds %q, want the message", data)
	}
}

// An unknown level is rejected with the value named, so a hand-edited config
// says which word it did not understand instead of silently logging at info.
func TestSetLevelRejectsAnUnknownLevel(t *testing.T) {
	err := SetLevel("verbose")
	if err == nil {
		t.Fatal("an unknown level was accepted")
	}
	if !strings.Contains(err.Error(), "verbose") {
		t.Errorf("error = %v, want the value it refused", err)
	}
	for _, level := range Levels() {
		if err := SetLevel(level); err != nil {
			t.Errorf("%s: %v", level, err)
		}
	}
}

// The levels are listed from the most talkative to the quietest, which is the
// order the settings select shows and the one a user reads as increasing
// severity.
func TestLevels(t *testing.T) {
	if want := []string{"debug", "info", "warn", "error"}; !slices.Equal(Levels(), want) {
		t.Errorf("levels = %v, want %v", Levels(), want)
	}
}

// A level set before the logger exists is remembered by the config and applied
// on the next start rather than failing the save.
func TestSetLevelBeforeInit(t *testing.T) {
	old := logWriter
	logWriter = nil
	t.Cleanup(func() { logWriter = old })

	if err := SetLevel(LevelDebug); err != nil {
		t.Fatalf("set level before init: %v", err)
	}
	// It still refuses a word it does not know, which has nothing to apply.
	if err := SetLevel("trace"); err == nil {
		t.Fatal("an unknown level was accepted before init")
	}
}
