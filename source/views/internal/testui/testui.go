// Package testui builds the fixtures the view tests share: a package
// inventory, a task list and a headless window. It is a normal package rather
// than a _test.go file because the pages are separate packages and each one's
// tests need the same fixtures, without any of them importing another page.
package testui

import (
	"testing"
	"time"

	"github.com/RUBisco0211/unipac/source/backend/core/manager"
	"github.com/RUBisco0211/unipac/source/backend/tasks"
	"github.com/RUBisco0211/unipac/source/views/inventory"
	"github.com/RUBisco0211/unipac/source/views/kit"
	"github.com/egoist/mygo/ui"
)

// Service is an inventory.Service that answers nothing: a test embeds it in
// its own stub and overrides the methods it needs, so that the interface can
// grow without every test stub following.
type Service struct{ inventory.Service }

// Data is a small inventory: brew and npm enabled, cargo turned off, one
// outdated package and one current one.
func Data() *inventory.Data {
	return &inventory.Data{
		Names:   map[string]string{"brew": "Homebrew", "npm": "NPM"},
		Version: 1,
		Managers: []manager.Info{
			{ID: "brew", Name: "Homebrew", Enabled: true, Available: true, ExecPath: "/opt/homebrew/bin/brew", Version: "4.6.1", Website: "https://brew.sh",
				Capabilities: manager.Capabilities{ListInstalled: true, ListOutdated: true, Search: true, Update: true, Uninstall: true}},
			{ID: "npm", Name: "NPM", Enabled: true, Available: true, ExecPath: "/opt/homebrew/bin/npm", Version: "11.17.0", Website: "https://www.npmjs.com",
				Capabilities: manager.Capabilities{ListInstalled: true, Update: true, Uninstall: true}},
			{ID: "cargo", Name: "Cargo", Enabled: false, Website: "https://doc.rust-lang.org/cargo",
				Capabilities: manager.Capabilities{ListInstalled: true, Search: true, Install: true, Uninstall: true}},
		},
		Rows: []manager.Package{
			{Name: "ripgrep", Version: "14.1.1", Manager: "brew", Installed: true, Description: "Line-oriented search tool"},
			{Name: "typescript", Version: "5.9.3", LatestVersion: "6.0.0", Manager: "npm", Installed: true, Outdated: true},
		},
	}
}

// Tasks is one task of each state: running, queued and failed.
func Tasks() []tasks.Snapshot {
	base := time.Date(2026, 11, 2, 14, 3, 22, 0, time.UTC)
	return []tasks.Snapshot{
		{
			ID:          "3",
			Kind:        tasks.KindUpdate,
			State:       tasks.StateRunning,
			ManagerID:   "brew",
			ManagerName: "Homebrew",
			Package:     "typescript",
			Version:     "14.1.1",
			NewVersion:  "15.0.0",
			StartedAt:   base,
			Command:     "brew upgrade typescript",
			ExecPath:    "/opt/homebrew/bin/brew",
			OutputSeq:   2,
		},
		{
			ID:          "2",
			Kind:        tasks.KindInstall,
			State:       tasks.StateQueued,
			ManagerID:   "npm",
			ManagerName: "NPM",
			Package:     "eslint",
			NewVersion:  "9.9.0",
			StartedAt:   base.Add(-time.Second),
		},
		{
			ID:          "1",
			Kind:        tasks.KindUninstall,
			State:       tasks.StateFailed,
			ManagerID:   "pip",
			ManagerName: "Pip",
			Package:     "requests",
			Version:     "2.31.0",
			StartedAt:   base.Add(-time.Minute),
			FinishedAt:  base,
			Message:     "pip failed",
			Command:     "pip uninstall requests",
			ExecPath:    "/usr/bin/pip3",
		},
	}
}

// Render builds a headless window over build, in the default wash's light
// appearance. The view runs once, as it does in a window.
func Render(build func(), w, h float32) *ui.Tester {
	return ui.NewTester(func() {
		kit.Use(kit.DefaultWash)
		build()
	}, w, h)
}

// Settle checks the three ways a retained view goes wrong without failing to
// build: it read a signal once and will never follow it, it ran an effect that
// read no signal and so never runs again, or it wrote a signal from a body.
func Settle(t *testing.T, tt *ui.Tester) {
	t.Helper()
	if got := tt.Untracked(); len(got) > 0 {
		t.Errorf("signals read once, never followed: %v", got)
	}
	if got := tt.StaticEffects(); len(got) > 0 {
		t.Errorf("effects that read no signal, so never run again: %v", got)
	}
	if got := tt.OwnedWrites(); len(got) > 0 {
		t.Errorf("signals written from a body: %v", got)
	}
}
