package kit_test

import (
	"slices"
	"testing"
	"time"

	"github.com/RUBisco0211/unipac/source/views/kit"
	"github.com/RUBisco0211/unipac/source/views/uiassets/icons"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// settle checks that a view read nothing it will not follow, ran no effect
// that never runs again, and wrote no signal from a body: the three ways a
// retained view goes wrong without failing to build.
func settle(t *testing.T, tt *ui.Tester) {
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

// The five washes each have their gradient stops, a palette of set tokens, and
// a theme pair that carries the palette's accent, light and dark apart.
func TestWashesAndThemes(t *testing.T) {
	ids := kit.WashIDs()
	if len(ids) != 5 {
		t.Fatalf("%d washes, want 5: %v", len(ids), ids)
	}
	for _, want := range []string{"amber", "mist", "sand", "slate", "paper"} {
		if !slices.Contains(ids, want) {
			t.Errorf("%q is not one of the washes: %v", want, ids)
		}
	}
	for _, id := range ids {
		w := kit.WashByID(id)
		if w.ID != id {
			t.Errorf("WashByID(%q) is %q", id, w.ID)
		}
		if !w.Light[0].IsSet() || !w.Dark[0].IsSet() {
			t.Errorf("%s has an unset gradient stop", id)
		}
	}
	if got := kit.WashByID("no-such-wash").ID; got != kit.DefaultWash {
		t.Errorf("an unknown wash is %q, want the default", got)
	}

	p := kit.PaletteFor("amber")
	for name, c := range map[string]s.Color{
		"Accent": p.Accent, "Card": p.Card, "CardBorder": p.CardBorder,
		"RowSelTop": p.RowSelTop, "RowSelBottom": p.RowSelBottom, "Control": p.Control,
		"Text": p.Text, "TextMuted": p.TextMuted, "Popover": p.Popover,
	} {
		if !c.IsSet() {
			t.Errorf("%s is not set", name)
		}
	}
	light, dark := kit.ThemesFor("amber")
	if light.Dark || !dark.Dark {
		t.Errorf("themes are light=%v dark=%v", light.Dark, dark.Dark)
	}
	if light.Accent != p.Accent || dark.Accent != p.Accent {
		t.Error("the themes do not carry the palette's accent")
	}

	tt := ui.NewTester(func() {
		ui.ZStack().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			kit.Backdrop("mist")
			ui.Text("over the wash")
		})
	}, 400, 300)
	if !tt.HasText("over the wash") {
		t.Error("the content over the wash does not show")
	}
	settle(t, tt)
}

// A button runs what it was given when it is clicked, whatever its variant,
// and a disabled one does not.
func TestButton(t *testing.T) {
	p := kit.PaletteFor("amber")
	clicks := ui.NewSignal(0)
	off := ui.NewSignal(true)
	tt := ui.NewTester(func() {
		ui.Column().Style(s.Padding(12), s.Gap(8)).Children(func() {
			kit.PrimaryButton(p, "Save", func() { clicks.Update(func(n int) int { return n + 1 }) })
			kit.OutlineButton(p, "Cancel", nil)
			kit.Button(kit.ButtonOptions{
				Palette: p, Label: "Delete", Variant: kit.ButtonDanger,
				OnClick: func() { clicks.Update(func(n int) int { return n + 10 }) },
			})
			kit.Button(kit.ButtonOptions{
				Palette: p, Label: "Later", Disabled: off,
				OnClick: func() { clicks.Update(func(n int) int { return n + 100 }) },
			})
		})
	}, 320, 240)
	if err := tt.Click("Save"); err != nil {
		t.Fatal(err)
	}
	if got := clicks.Peek(); got != 1 {
		t.Errorf("clicks %d after Save, want 1", got)
	}
	if err := tt.Click("Delete"); err != nil {
		t.Fatal(err)
	}
	if got := clicks.Peek(); got != 11 {
		t.Errorf("clicks %d after Delete, want 11", got)
	}
	// A disabled button takes no click: the count stays as it was.
	if err := tt.Click("Later"); err != nil {
		t.Fatal(err)
	}
	if got := clicks.Peek(); got != 11 {
		t.Errorf("a disabled button ran: clicks %d", got)
	}
	// Enabling it lets the same callback run.
	off.Set(false)
	tt.Frame()
	if err := tt.Click("Later"); err != nil {
		t.Fatal(err)
	}
	if got := clicks.Peek(); got != 111 {
		t.Errorf("clicks %d after enabling Later, want 111", got)
	}
	settle(t, tt)
}

// A field shows what is typed into it and reports its submission.
func TestTextField(t *testing.T) {
	p := kit.PaletteFor("amber")
	value := ui.NewSignal("")
	submits := ui.NewSignal(0)
	tt := ui.NewTester(func() {
		ui.Column().Style(s.Padding(12)).Children(func() {
			kit.TextField(kit.TextFieldOptions{
				Palette: p, Value: value, Placeholder: "Name", Label: "Name",
				OnSubmit: func() { submits.Update(func(n int) int { return n + 1 }) },
			})
		})
	}, 320, 200)
	if err := tt.Click("Name"); err != nil {
		t.Fatal(err)
	}
	tt.Type("brew")
	if got := value.Peek(); got != "brew" {
		t.Errorf("the field holds %q, want %q", got, "brew")
	}
	tt.Key(0, ui.KeyEnter)
	if got := submits.Peek(); got != 1 {
		t.Errorf("submits %d, want 1", got)
	}
	settle(t, tt)
}

// A select opens its options and lands the chosen one in its signal.
func TestSelect(t *testing.T) {
	p := kit.PaletteFor("amber")
	choice := ui.NewSignal("all")
	tt := ui.NewTester(func() {
		ui.Column().Style(s.Padding(12)).Children(func() {
			kit.Select(kit.SelectOptions[string]{
				Palette: p, Value: choice, Title: "Filter", Width: 160,
				Options: []string{"all", "outdated", "recent"},
				Label:   func(v string) string { return v },
			})
		})
	}, 360, 260)
	if err := tt.Click("Filter"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("recent") {
		t.Fatalf("the options did not open: %q", tt.Texts())
	}
	if err := tt.Click("recent"); err != nil {
		t.Fatal(err)
	}
	if got := choice.Peek(); got != "recent" {
		t.Errorf("the choice is %q, want recent", got)
	}
	settle(t, tt)
}

// A dialog shows over the window while its signal is true, and closes on
// Escape, which puts the signal back.
func TestDialog(t *testing.T) {
	p := kit.PaletteFor("amber")
	open := ui.NewSignal(false)
	tt := ui.NewTester(func() {
		ui.Column().Style(s.Padding(12)).Children(func() {
			ui.Text("behind")
			kit.Dialog(p, open, func(panel ui.Element) {
				kit.DialogTitle(p, "Remove brew?")
				ui.Text("This cannot be undone.")
				kit.DialogActions(func() {
					kit.DangerButton(p, "Remove", func() { open.Set(false) })
				})
			})
		})
	}, 480, 360)
	if tt.HasText("Remove brew?") {
		t.Fatal("the dialog shows before it opened")
	}
	open.Set(true)
	tt.Frame()
	if !tt.HasText("Remove brew?") {
		t.Fatalf("the dialog did not open: %q", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	if open.Peek() {
		t.Error("Escape left the dialog open")
	}
	tt.Frame()
	if tt.HasText("Remove brew?") {
		t.Error("the dialog stays after it closed")
	}
	settle(t, tt)
}

// A toast added through the window's context shows at the kit's viewport, and
// goes with its type.
func TestToast(t *testing.T) {
	p := kit.PaletteFor("amber")
	tt := ui.NewTester(func() {
		kit.ToastViewport(p)
		ui.Column().Style(s.Padding(12)).Children(func() {
			kit.PrimaryButton(p, "Save", func() {
				kit.ToastSuccess(ui.Current(), "Saved")
			})
			kit.OutlineButton(p, "Fail", func() {
				kit.ToastError(ui.Current(), "Could not save")
			})
		})
	}, 480, 360)
	if err := tt.Click("Save"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("Saved") {
		t.Fatalf("the toast did not show: %q", tt.Texts())
	}
	if err := tt.Click("Fail"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("Could not save") {
		t.Errorf("the error toast did not show: %q", tt.Texts())
	}
	// A toast's time passes with the window's clock.
	tt.Advance(10_000_000_000)
	settle(t, tt)
}

// A table shows its rows and its headers, and a chosen row lands in the
// signal it was given.
func TestTable(t *testing.T) {
	p := kit.PaletteFor("amber")
	type row struct {
		ID   int
		Name string
	}
	rows := []row{{1, "alpha"}, {2, "beta"}, {3, "gamma"}}
	chosen := ui.NewSignal(0)
	tt := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(8)).Children(func() {
			kit.Table(rows, func(r row) int { return r.ID }, kit.TableOptions[row, int]{
				Palette: p,
				Columns: []ui.TableColumn{{Title: "Name", Sortable: true}},
				Cell:    func(r row, col int) { ui.Text(r.Name) },
				Label:   "Packages",
				Round:   true,
			}).Select(chosen)
		})
	}, 420, 320)
	for _, name := range []string{"Name", "alpha", "beta", "gamma"} {
		if !tt.HasText(name) {
			t.Errorf("%q does not show: %q", name, tt.Texts())
		}
	}
	if err := tt.Click("beta"); err != nil {
		t.Fatal(err)
	}
	if got := chosen.Peek(); got != 2 {
		t.Errorf("the chosen row is %d, want 2", got)
	}
	settle(t, tt)
}

// settings are the surface of the app's settings window, built here for the
// tests.
func settingsSections(p kit.Palette) []kit.SettingsSection {
	return []kit.SettingsSection{
		{
			Title: "App",
			Categories: []kit.SettingsCategory{
				{
					ID: "general", Label: "General", Icon: icons.Settings(),
					Groups: []kit.SettingsGroup{
						{
							Title: "Appearance",
							Rows: []kit.SettingsRow{
								{
									Label: "Language", Description: "What the app speaks",
									Keywords: []string{"locale", "translation"},
								},
							},
						},
						{
							Title: "Startup",
							Rows: []kit.SettingsRow{
								{Label: "Scan at launch", Description: "Look for packages as the app opens"},
							},
						},
					},
				},
				{
					ID: "about", Label: "About", Icon: icons.Info(),
					Groups: []kit.SettingsGroup{
						{Title: "UniPac", Rows: []kit.SettingsRow{{Label: "Version", Description: "1.0"}}},
					},
				},
			},
		},
		{
			Title: "Managers",
			Action: func() {
				kit.IconButton(kit.IconButtonOptions{Palette: p, Icon: icons.RefreshCw(), Label: "Detect again", Variant: kit.IconButtonCompact})
			},
			Categories: []kit.SettingsCategory{
				{
					ID: "brew", Label: "Homebrew", Icon: icons.Package(),
					Groups: []kit.SettingsGroup{
						{Title: "Homebrew", Rows: []kit.SettingsRow{{Label: "Shell environment", Description: "Where brew installs"}}},
					},
				},
			},
		},
	}
}

// A settings surface shows the first category, switches on a click, and its
// search narrows both the sidebar and the rows shown.
func TestSettings(t *testing.T) {
	p := kit.PaletteFor("amber")
	active := ui.NewSignal("general")
	tt := ui.NewTester(func() {
		kit.Settings(kit.SettingsOptions{
			Palette:           p,
			Sections:          settingsSections(p),
			Active:            active,
			SearchPlaceholder: "Search",
			SearchLabel:       "Search settings",
			EmptyText:         "Nothing matches",
		})
	}, 760, 600)
	if !tt.HasText("General") || !tt.HasText("Language") {
		t.Fatalf("the surface did not show: %q", tt.Texts())
	}
	if tt.HasText("Shell environment") {
		t.Error("a category not chosen shows its rows")
	}
	if err := tt.Click("About"); err != nil {
		t.Fatal(err)
	}
	if got := active.Peek(); got != "about" {
		t.Errorf("the chosen category is %q, want about", got)
	}
	if !tt.HasText("Version") {
		t.Errorf("the About rows did not show: %q", tt.Texts())
	}
	// The search finds a row by a word that is not in its label, and the
	// categories with nothing to find leave the sidebar.
	if err := tt.Click("Search settings"); err != nil {
		t.Fatal(err)
	}
	tt.Type("locale")
	if !tt.HasText("Language") {
		t.Fatalf("search did not find Language: %q", tt.Texts())
	}
	if tt.HasText("Scan at launch") {
		t.Error("a row that does not match stays")
	}
	if tt.HasText("About") {
		t.Error("a category with nothing to find stays in the sidebar")
	}
	// Escape clears the search, the categories come back, and so does the
	// category the user chose before searching.
	tt.Key(0, ui.KeyEscape)
	if !tt.HasText("About") || !tt.HasText("Homebrew") {
		t.Errorf("the search was not cleared: %q", tt.Texts())
	}
	if !tt.HasText("Version") {
		t.Errorf("the chosen category did not come back: %q", tt.Texts())
	}
	settle(t, tt)
}

// The main window's shell shows the sidebar on the wash and the page in its
// card, and a navigation row switches the page.
func TestSidebarShell(t *testing.T) {
	p := kit.PaletteFor("amber")
	page := ui.NewSignal("packages")
	width := ui.NewSignal[float32](kit.SidebarDefault)
	nav := func(id, label string, icon *ui.SVG, onClick func()) {
		kit.SidebarItem(kit.SidebarItemOptions{
			Palette: p, Key: id, Icon: icon, Label: label,
			Active:  func() bool { return page.Get() == id },
			OnClick: onClick,
			Badge:   func() { kit.Badge(p, kit.BadgeNeutral, "3") },
		})
	}
	tt := ui.NewTester(func() {
		kit.NewSidebarShell(kit.SidebarShellOptions{
			Wash:    "amber",
			Width:   width,
			Leading: func(header ui.Element) { ui.Text("lead") },
			Title:   func() string { return page.Get() },
			Sidebar: func() {
				kit.Sidebar(func() {
					kit.SidebarSection(kit.SidebarSectionOptions{
						Palette: p,
						Contents: func() {
							nav("packages", "Packages", icons.Package(), func() { page.Set("packages") })
							nav("tasks", "Tasks", icons.ListTodo(), func() { page.Set("tasks") })
						},
					})
				})
			},
			Footer:  func() { nav("settings", "Settings", icons.Settings(), func() {}) },
			Content: func() { ui.Text("page body") },
		})
	}, 900, 600)
	for _, want := range []string{"lead", "Packages", "Tasks", "Settings", "page body", "3"} {
		if !tt.HasText(want) {
			t.Errorf("%q does not show: %q", want, tt.Texts())
		}
	}
	if err := tt.Click("Tasks"); err != nil {
		t.Fatal(err)
	}
	if got := page.Peek(); got != "tasks" {
		t.Errorf("the page is %q, want tasks", got)
	}
	settle(t, tt)
}

// Cmd+B, and the button the sidebar carries, put the sidebar away and bring
// it back: the card takes the whole window and carries the way back itself.
func TestSidebarTogglesAway(t *testing.T) {
	hidden := ui.NewSignal(false)
	tt := ui.NewTester(func() {
		kit.NewSidebarShell(kit.SidebarShellOptions{
			Wash:          "amber",
			SidebarHidden: hidden,
			ToggleLabel:   "Toggle sidebar",
			Sidebar:       func() { ui.Text("navigation") },
			Title:         func() string { return "page" },
			Content:       func() { ui.Text("page body") },
		})
	}, 900, 600)
	if !tt.HasText("navigation") {
		t.Fatalf("the sidebar does not show: %q", tt.Texts())
	}

	tt.Key(ui.Cmd, ui.KeyB)
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if !hidden.Peek() {
		t.Fatal("Cmd+B left the sidebar showing")
	}
	if tt.HasText("navigation") {
		t.Errorf("the sidebar stayed: %q", tt.Texts())
	}
	if !tt.HasText("page body") {
		t.Errorf("the page went with the sidebar: %q", tt.Texts())
	}

	// The card's own button, at its leading edge, is the way back.
	if err := tt.Click("Toggle sidebar"); err != nil {
		t.Fatalf("bring the sidebar back: %v", err)
	}
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if hidden.Peek() {
		t.Error("the button left the sidebar hidden")
	}
	if !tt.HasText("navigation") {
		t.Errorf("the sidebar did not come back: %q", tt.Texts())
	}
	settle(t, tt)
}

// The window options a shell hands to mygo open the window without a title
// bar band, with the controls inset over the wash, and keep its place under
// the shell's key.
func TestWindowOptions(t *testing.T) {
	main := kit.MainWindowOptions("UniPac", 980, 680, kit.SidebarShellOptions{Wash: "amber", Vibrancy: true, StateKey: "main"})
	if main.TitleBarStyle != mygo.TitleBarHiddenInset {
		t.Errorf("the main window keeps a title bar band: %q", main.TitleBarStyle)
	}
	if main.Vibrancy != mygo.VibrancySidebar {
		t.Errorf("the main window has vibrancy %q", main.Vibrancy)
	}
	if main.StateKey != "main" || main.Width != 980 || main.Height != 680 {
		t.Errorf("the main window opens at %dx%d under %q", main.Width, main.Height, main.StateKey)
	}
	settings := kit.SettingsWindowOptions("Settings", kit.WindowShellOptions{Wash: "mist", StateKey: "settings"})
	if settings.Width != 760 || settings.Height != 600 || settings.MinWidth != 560 || settings.MinHeight != 440 {
		t.Errorf("the settings window opens at %dx%d, no smaller than %dx%d",
			settings.Width, settings.Height, settings.MinWidth, settings.MinHeight)
	}
	if settings.StateKey != "settings" {
		t.Errorf("the settings window keeps its place under %q", settings.StateKey)
	}
	if settings.Content == nil || main.Content == nil {
		t.Error("a window opens without its view")
	}
}

// A standalone window's shell shows its title in its header and its view
// under it.
func TestWindowShell(t *testing.T) {
	tt := ui.NewTester(func() {
		kit.NewWindowShell(kit.WindowShellOptions{
			Wash:    "mist",
			Title:   func() string { return "Settings" },
			Content: func() { ui.Text("settings body") },
		})
	}, 600, 500)
	if !tt.HasText("Settings") || !tt.HasText("settings body") {
		t.Errorf("the window does not show: %q", tt.Texts())
	}
	settle(t, tt)

	// AtTop leaves out the shell's header band, for a view that draws its own
	// title bar and keeps the window controls' room itself.
	atTop := ui.NewTester(func() {
		kit.NewWindowShell(kit.WindowShellOptions{
			Wash:    "mist",
			AtTop:   true,
			Title:   func() string { return "Settings" },
			Content: func() { ui.Text("settings body") },
		})
	}, 600, 500)
	if !atTop.HasText("settings body") {
		t.Errorf("the view at the top does not show: %q", atTop.Texts())
	}
	if atTop.HasText("Settings") {
		t.Errorf("AtTop kept the shell header title: %q", atTop.Texts())
	}
	settle(t, atTop)
}

// Alternating table rows show a subtle zebra stripe so wide rows stay easy to
// scan across columns.
func TestTableZebraStripes(t *testing.T) {
	type row struct {
		ID   int
		Name string
	}
	rows := ui.NewSignalFunc([]row{{1, "alpha"}, {2, "beta"}, {3, "gamma"}}, nil)
	tt := ui.NewTester(func() {
		p := kit.Use("paper")
		ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(p.Card)).Children(func() {
			kit.Table(rows, func(r row) int { return r.ID }, kit.TableOptions[row, int]{
				Palette:   p,
				Columns:   []ui.TableColumn{{Title: "Name", Width: 200}},
				Cell:      func(r row, col int) { ui.Text(r.Name) },
				RowHeight: 40,
				Round:     true,
			})
		})
	}, 360, 260)
	tt.Frame()
	r0, ok0 := tt.Find("alpha")
	r1, ok1 := tt.Find("beta")
	if !ok0 || !ok1 {
		t.Fatalf("rows missing: %v", tt.Texts())
	}
	img := tt.Image()
	// Sample open background pixels inside the column to the right of the text.
	c0 := img.RGBAAt(150, int(r0.Y+r0.H/2))
	c1 := img.RGBAAt(150, int(r1.Y+r1.H/2))
	if c0 == c1 {
		t.Errorf("odd row (%v) has the same background as even row (%v); want zebra striping", c1, c0)
	}
	settle(t, tt)
}

// An open dialog dims the backdrop behind its panel in addition to blurring it.
func TestDialogBackdropDarkens(t *testing.T) {
	open := ui.NewSignal(true)
	tt := ui.NewTester(func() {
		p := kit.Use("paper")
		ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.RGB(255, 255, 255)))
		kit.Dialog(p, open, func(panel ui.Element) {
			kit.DialogTitle(p, "Confirm")
		})
	}, 640, 480)
	tt.Frame()
	img := tt.Image()
	// Top-left corner is outside the centered panel and over the pure-white page.
	px := img.RGBAAt(12, 12)
	if px.R > 230 && px.G > 230 && px.B > 230 {
		t.Errorf("dialog backdrop corner is %v; want a darkened scrim over white", px)
	}
	settle(t, tt)
}

// Actionable sidebar items are keyboard-focusable buttons; non-interactive ones
// stay out of the Tab order.
func TestSidebarItemKeyboardFocus(t *testing.T) {
	clicked := false
	tt := ui.NewTester(func() {
		p := kit.Use("amber")
		kit.Sidebar(func() {
			kit.SidebarItem(kit.SidebarItemOptions{
				Palette: p,
				Label:   "Packages",
				OnClick: func() { clicked = true },
			})
			kit.SidebarItem(kit.SidebarItemOptions{
				Palette: p,
				Label:   "Static",
			})
		})
	}, 260, 200)
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleButton, "Packages"); !ok {
		t.Fatal("actionable SidebarItem does not have RoleButton")
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "Static"); ok {
		t.Fatal("non-interactive SidebarItem should not have RoleButton")
	}
	if err := tt.Click("Packages"); err != nil {
		t.Fatal(err)
	}
	if !clicked {
		t.Error("clicking SidebarItem did not run OnClick")
	}
	settle(t, tt)
}
