// The settings window: the settings surface in a window of its own, beside the
// window that lists packages.
//
// Settings are a config file the user changes now and then, not a place to
// browse packages from, so they do not take a page in the main window. A window
// of their own can also stay open while a manager's path is applied and the
// lists in the other window answer, which is the one thing the two share.
package views

import (
	"github.com/RUBisco0211/unipac/source/locales"
	"github.com/RUBisco0211/unipac/source/views/kit"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// showSettings brings up the settings window, creating it the first time it is
// asked for.
//
// The window is built on demand and destroyed when it is closed, rather than
// created hidden and shown: MyGo asks every window to close when the app quits,
// so a window that hides instead of closing would have to tell a quit from a
// click and answer both. MyGo remembers its bounds under StateKey either way;
// the surface's own state, such as the chosen category, lives on the page and
// survives the window.
func (u *UI) showSettings() {
	if u.settings == nil {
		return
	}
	if u.settingsWin == nil {
		// SettingsWindowOptions hands the shell the wash it is given; the wash
		// is a setting the user changes in this very window, so the view is made
		// here instead, following the page's signal.
		options := kit.SettingsWindowOptions(locales.NavSettings(), kit.WindowShellOptions{
			Vibrancy: true,
			StateKey: "settings",
		})
		options.Content = ui.View(u.settingsView)
		win := mygo.NewWindow(options)
		win.OnClosed(func() { u.settingsWin = nil })
		u.settingsWin = win
	}
	win := u.settingsWin
	win.Show()
	win.Focus()
}

// settingsView makes the settings window as the wash changes: the shell in that
// wash, with the page's own surface under it. The surface draws the title of the
// category showing in its card, so the shell leaves out its header band and the
// surface keeps the room the window controls need.
func (u *UI) settingsView() {
	ui.DynamicOn(u.wash.Get, func(wash string) {
		kit.NewWindowShell(kit.WindowShellOptions{
			Wash:     wash,
			Vibrancy: true,
			StateKey: "settings",
			AtTop:    true,
			Content: func() {
				u.settings.Build(kit.PaletteFor(wash))
			},
		})
	})
}
