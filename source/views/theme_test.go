package views

import (
	"testing"

	"github.com/RUBisco0211/unipac/source/views/internal/testui"
	"github.com/RUBisco0211/unipac/source/views/kit"
)

// The wash the settings page holds is both windows' background: choosing another
// one repaints each window's wash from the settings page's own signal, with no
// window being told and nothing asked for a frame.
func TestBothWindowsFollowTheChosenWash(t *testing.T) {
	u := testWindow(t)
	main := testui.Render(u.mainView, 900, 600)
	settings := testui.Render(u.settingsView, 760, 600)
	main.Frame()
	settings.Frame()

	mainBefore := main.Image().At(2, 2)
	settingsBefore := settings.Image().At(2, 2)

	u.wash.Set("mist")
	main.Frame()
	settings.Frame()

	if got := main.Image().At(2, 2); got == mainBefore {
		t.Error("the main window kept the old wash")
	}
	if got := settings.Image().At(2, 2); got == settingsBefore {
		t.Error("the settings window kept the old wash")
	}
	testui.Settle(t, main)
	testui.Settle(t, settings)
}

// A settings page that names no wash opens both windows in the default one, and
// one that names a wash this build does not have opens them in it as well.
func TestUnknownWashFallsBackToTheDefault(t *testing.T) {
	u := testWindow(t)
	u.wash.Set("no-such-wash")
	tt := testui.Render(u.mainView, 900, 600)
	tt.Frame()
	if !tt.HasText(pageTitle(PagePackages)) {
		t.Fatalf("the window did not draw: %v", tt.Texts())
	}

	defaults := kit.PaletteFor(kit.DefaultWash)
	unknown := kit.PaletteFor("no-such-wash")
	if unknown.Accent != defaults.Accent || unknown.Card != defaults.Card {
		t.Error("an unknown wash does not draw the default one")
	}
	testui.Settle(t, tt)
}
