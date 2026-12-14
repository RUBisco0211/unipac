package settings

import (
	"errors"
	"slices"
	"testing"

	"github.com/RUBisco0211/unipac/source/backend/core/manager"
	"github.com/RUBisco0211/unipac/source/locales"
	"github.com/egoist/mygo/ui"
)

// The managers section has one category per manager the registry reported; a
// manager's page names its capabilities, and says when its executable is gone.
func TestManagerPagesSayWhatTheRegistrySays(t *testing.T) {
	capabilities := []string{
		locales.CapabilityInstalled(), locales.CapabilityOutdated(), locales.CapabilityPackageInfo(),
		locales.CapabilitySearch(), locales.CapabilityInstall(), locales.CapabilityUninstall(),
		locales.CapabilityUpdate(), locales.CapabilityVersions(),
	}

	cases := []struct {
		name   string
		choose string
		want   []string
		absent []string
		// ids are manager IDs, which belong to the backend and not the page.
		ids []string
	}{
		{
			"one category per manager",
			"",
			[]string{"Homebrew", "NPM", "Cargo"},
			[]string{locales.SettingsManagerStatus()},
			[]string{"brew", "cargo"},
		},
		{
			"an available manager",
			"Homebrew",
			append([]string{locales.SettingsCapabilities()}, capabilities...),
			[]string{locales.SettingsNotFound()},
			nil,
		},
		{
			"a manager whose executable is missing",
			"Cargo",
			[]string{locales.SettingsNotFound()},
			[]string{locales.SettingsManagerAvailable()},
			nil,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tt := render(t, settingsFixture(), 1200, 900)
			if tc.choose != "" {
				choose(t, tt, tc.choose)
			}
			for _, want := range tc.want {
				if !tt.HasText(want) {
					t.Errorf("missing %q in %v", want, tt.Texts())
				}
			}
			for _, absent := range tc.absent {
				if tt.HasText(absent) {
					t.Errorf("%q is shown in %v", absent, tt.Texts())
				}
			}
			for _, text := range tt.Texts() {
				if slices.Contains(tc.ids, text) {
					t.Errorf("the page exposes the manager ID %q: %v", text, tt.Texts())
				}
			}
		})
	}
}

// A manager's page has two areas: what can be changed about it, then what the
// page reports about it, each under its own heading. The editable one comes
// first, because it is what a user opened the page to do.
func TestManagerPageListsItsTwoAreas(t *testing.T) {
	tt := render(t, settingsFixture(), 1200, 900)
	choose(t, tt, "Homebrew")

	if !tt.HasText(locales.SettingsEnableManager("Homebrew")) {
		t.Fatalf("the chosen manager's page is not showing: %v", tt.Texts())
	}
	if !tt.HasText(locales.SettingsManagersConfigure()) || !tt.HasText(locales.SettingsManagersInfo()) {
		t.Fatalf("the page does not name its two areas: %v", tt.Texts())
	}
	ordered := make([]ui.Rect, 0, 8)
	for _, label := range []string{
		locales.SettingsManagersConfigure(),
		locales.SettingsManagerEnabled(),
		locales.SettingsManagerExecutable(),
		locales.SettingsManagersInfo(),
		locales.SettingsManagerStatus(),
		locales.SettingsManagerVersion(),
		locales.SettingsManagerPackages(),
		locales.SettingsManagerWebsite(),
		locales.SettingsCapabilities(),
	} {
		rect, ok := tt.Find(label)
		if !ok {
			t.Fatalf("the %q row is missing: %v", label, tt.Texts())
		}
		ordered = append(ordered, rect)
	}
	for i := 1; i < len(ordered); i++ {
		if ordered[i].Y <= ordered[i-1].Y {
			t.Fatalf("row %d at y=%.0f is not below row %d at y=%.0f", i, ordered[i].Y, i-1, ordered[i-1].Y)
		}
	}

	// The path field and its apply button live in the executable row, inside the
	// editable area.
	apply, ok := tt.Find(locales.SettingsApply())
	if !ok {
		t.Fatal("the path field's apply button is missing")
	}
	executable, _ := tt.Find(locales.SettingsManagerExecutable())
	details, _ := tt.Find(locales.SettingsManagersInfo())
	if apply.Y < executable.Y-20 || apply.Y > details.Y {
		t.Errorf("the apply button at y=%.0f is not in the executable row, between %.0f and %.0f",
			apply.Y, executable.Y, details.Y)
	}
}

// Each manager says where its own documentation is, and the row opens it in the
// browser: the address is the adapter's, not the page's.
func TestManagerPageShowsItsWebsite(t *testing.T) {
	s := settingsFixture()
	var opened []string
	s.OnOpenURL = func(url string) { opened = append(opened, url) }

	tt := render(t, s, 1200, 900)
	choose(t, tt, "Homebrew")
	if !tt.HasText("https://brew.sh") {
		t.Fatalf("the website is missing: %v", tt.Texts())
	}
	// The address is the link itself.
	if err := tt.Click("https://brew.sh"); err != nil {
		t.Fatalf("click: %v", err)
	}
	tt.Frame()
	if len(opened) != 1 || opened[0] != "https://brew.sh" {
		t.Fatalf("opened %v, want the manager's website", opened)
	}

	// Another manager's page carries its own address.
	choose(t, tt, "NPM")
	if !tt.HasText("https://www.npmjs.com") {
		t.Errorf("NPM's website is missing: %v", tt.Texts())
	}
}

// The page names the version in use, because "this manager is too old for that"
// is a question it should answer before the user asks it.
func TestManagerPageShowsTheVersion(t *testing.T) {
	tt := render(t, settingsFixture(), 1200, 900)
	choose(t, tt, "Homebrew")
	if !tt.HasText("4.6.1") {
		t.Errorf("Homebrew's version is missing: %v", tt.Texts())
	}

	choose(t, tt, "NPM")
	if !tt.HasText("11.17.0") {
		t.Errorf("NPM's version is missing: %v", tt.Texts())
	}

	// A manager that could not be probed shows a dash rather than a zero, and
	// only that one fact is a dash.
	d := fixture()
	d.Managers[0].Version = ""
	tt = render(t, &View{Data: d}, 1200, 900)
	choose(t, tt, "Homebrew")
	if tt.HasText("4.6.1") {
		t.Errorf("a version survived a rebuild without one: %v", tt.Texts())
	}
	dashes := 0
	for _, text := range tt.Texts() {
		if text == "-" {
			dashes++
		}
	}
	if dashes != 1 {
		t.Errorf("the page draws %d dashes, want the missing version's alone: %v", dashes, tt.Texts())
	}
}

// A manager says how many installed packages it contributes, and the number
// follows the inventory rather than being computed once.
func TestManagerPageShowsItsPackageCount(t *testing.T) {
	d := fixture()
	tt := render(t, &View{Data: d}, 1200, 900)
	choose(t, tt, "Homebrew")
	if !tt.HasText(locales.SettingsPackageCount(1)) {
		t.Errorf("the count is missing: %v", tt.Texts())
	}

	// A manager with nothing to its name says so, on its own page.
	choose(t, tt, "Cargo")
	if !tt.HasText(locales.SettingsPackageCount(0)) {
		t.Errorf("a manager with no packages does not say so: %v", tt.Texts())
	}

	// A refresh moves the number with the inventory.
	choose(t, tt, "Homebrew")
	d.Rows = []manager.Package{{Name: "ripgrep", Manager: "brew"}, {Name: "fd", Manager: "brew"}}
	d.FinishRefresh(d.Rows, nil, nil)
	tt.Frame()
	if !tt.HasText(locales.SettingsPackageCount(2)) {
		t.Errorf("the count did not follow the inventory: %v", tt.Texts())
	}
}

// The switch on a manager's page carries that manager's ID to the backend.
func TestManagerSwitchReachesBackend(t *testing.T) {
	s := settingsFixture()
	var gotID string
	var gotOn bool
	s.OnSetManagerEnabled = func(id string, on bool) { gotID, gotOn = id, on }

	tt := render(t, s, 1200, 900)
	choose(t, tt, "Homebrew")
	if err := tt.Click(locales.SettingsEnableManager("Homebrew")); err != nil {
		t.Fatalf("click: %v", err)
	}
	tt.Frame()
	if gotID != "brew" || gotOn {
		t.Fatalf("switch sent %q %v, want brew false", gotID, gotOn)
	}
}

// A save that refused the change puts the switch back on what the backend kept,
// rather than leaving a manager off that UniPac is still using.
func TestManagerSwitchGoesBackOnARefusedSave(t *testing.T) {
	s := settingsFixture()
	s.OnSetManagerEnabled = func(string, bool) {}

	tt := render(t, s, 1200, 900)
	choose(t, tt, "Homebrew")
	if err := tt.Click(locales.SettingsEnableManager("Homebrew")); err != nil {
		t.Fatalf("click: %v", err)
	}
	tt.Frame()
	if s.managers.rows[0].on.Peek() {
		t.Fatal("the switch did not move")
	}

	s.EndSave(errors.New("permission denied"), Snapshot{})
	tt.Frame()
	if !s.managers.rows[0].on.Peek() {
		t.Error("the switch stayed off after the save was refused")
	}
}

// The chosen category follows the manager rather than its position, so a rescan
// that adds one keeps the page the user was on.
func TestChosenManagerSurvivesARescan(t *testing.T) {
	s := settingsFixture()
	tt := render(t, s, 1200, 900)
	choose(t, tt, "NPM")

	managers := append(slices.Clone(s.Data.Managers), manager.Info{ID: "uv", Name: "UV Tool", Enabled: true})
	s.Data.SetManagers(managers, s.Data.Overrides)
	tt.Frame()
	if !tt.HasText(locales.SettingsEnableManager("NPM")) {
		t.Fatalf("a rescan moved the page away from NPM: %v", tt.Texts())
	}
	if !tt.HasText("UV Tool") {
		t.Errorf("the registry's new manager has no category: %v", tt.Texts())
	}
}

// A path typed into a manager's field is sent when its Apply is pressed, and a
// frame in between must not rebuild the row and lose the draft.
func TestApplySendsPath(t *testing.T) {
	s := settingsFixture()
	var gotID, gotPath string
	s.OnSetManagerPath = func(id, path string) { gotID, gotPath = id, path }

	tt := render(t, s, 1200, 900)
	choose(t, tt, "Homebrew")
	s.managers.rows[0].draft.Set("/usr/local/bin/brew")
	tt.Frame()
	if got := s.managers.rows[0].draft.Peek(); got != "/usr/local/bin/brew" {
		t.Fatalf("a rebuild discarded the draft: %q", got)
	}

	if err := tt.Click(locales.SettingsApply()); err != nil {
		t.Fatalf("click: %v", err)
	}
	tt.Frame()
	if gotID != "brew" || gotPath != "/usr/local/bin/brew" {
		t.Fatalf("apply sent %q %q, want brew /usr/local/bin/brew", gotID, gotPath)
	}

	// The save's answer installs the path the backend kept, and the Apply beside
	// the field goes back to reading as nothing to do.
	s.Data.Overrides = map[string]manager.Settings{"brew": {ExecPath: "/usr/local/bin/brew"}}
	s.Data.SetManagers(slices.Clone(s.Data.Managers), s.Data.Overrides)
	tt.Frame()
	if got := s.managers.rows[0].draft.Peek(); got != "/usr/local/bin/brew" {
		t.Errorf("the saved path is not in the field: %q", got)
	}
	if got := s.managers.rows[0].savedPath.Peek(); got != "/usr/local/bin/brew" {
		t.Errorf("the Apply button still reads as unsaved: saved %q", got)
	}
}

// The saved settings are what the page shows, and a rebuild puts them back:
// nothing the backend did not report stays on screen.
func TestManagerPageShowsTheSavedState(t *testing.T) {
	s := settingsFixture()
	s.Data.Overrides = map[string]manager.Settings{
		"brew":  {Disabled: true},
		"npm":   {},
		"cargo": {Disabled: true},
	}
	tt := render(t, s, 1200, 900)
	choose(t, tt, "Homebrew")
	if s.managers.rows[0].enabled {
		t.Fatal("Homebrew's switch ignored the saved state")
	}
	if s.managers.rows[0].draft.Peek() != "" {
		t.Fatalf("an unsaved path was invented: %q", s.managers.rows[0].draft.Peek())
	}

	// A rescan reports the same overrides again, and an edit that was never
	// applied is still the user's.
	s.managers.rows[0].draft.Set("/tmp/draft")
	s.Data.SetManagers(slices.Clone(s.Data.Managers), s.Data.Overrides)
	tt.Frame()
	if s.managers.rows[0].enabled {
		t.Fatal("the rebuild did not restore the saved state")
	}
	if got := s.managers.rows[0].draft.Peek(); got != "/tmp/draft" {
		t.Fatalf("the rebuild ate the draft: %q", got)
	}
}

// Detect again sits beside the managers section's heading: it is about the
// managers as a whole, not about the app's own settings.
func TestDetectAgainReachesBackend(t *testing.T) {
	s := settingsFixture()
	reloaded := 0
	s.OnReloadManagers = func() { reloaded++ }

	tt := render(t, s, 1200, 900)
	if err := tt.Click(locales.SettingsRedetect()); err != nil {
		t.Fatalf("click: %v", err)
	}
	tt.Frame()
	if reloaded != 1 {
		t.Fatalf("reloaded %d times, want 1", reloaded)
	}
	if !tt.HasText(locales.SettingsDetecting()) {
		t.Errorf("the action does not say it is working: %v", tt.Texts())
	}

	// The save's outcome ends it, so the action reads as idle again.
	s.EndSave(nil, Snapshot{})
	tt.Frame()
	if !tt.HasText(locales.SettingsRedetect()) {
		t.Errorf("the action did not go back to idle: %v", tt.Texts())
	}
}

// A failed save leaves the draft where it was and says so: the typing is the
// user's, and the error line is what says it was not saved.
func TestFailedManagerSaveSaysSo(t *testing.T) {
	s := settingsFixture()
	tt := render(t, s, 1200, 900)
	choose(t, tt, "Homebrew")

	s.BeginSave()
	s.managers.rows[0].draft.Set("/tmp/draft")
	tt.Frame()
	s.EndSave(errors.New("permission denied"), Snapshot{})
	tt.Frame()
	if !tt.HasText(locales.SettingsSaveError("permission denied")) {
		t.Errorf("the failure is not shown: %v", tt.Texts())
	}
	if got := s.managers.rows[0].draft.Peek(); got != "/tmp/draft" {
		t.Errorf("the draft was thrown away: %q", got)
	}
}

// A manager's category carries its brand mark, which is what names it in the
// sidebar faster than its name does.
func TestManagerCategoryCarriesItsMark(t *testing.T) {
	v := settingsFixture()
	v.ensure()
	v.managers.sync(v.Data)

	categories := v.managerCategories(v.pal)
	if len(categories) != len(v.Data.Managers) {
		t.Fatalf("%d categories for %d managers", len(categories), len(v.Data.Managers))
	}
	for _, cat := range categories {
		if cat.Image == nil {
			t.Errorf("%q has no mark", cat.Label)
		}
		if cat.ID != "manager:"+cat.Keywords[0] {
			t.Errorf("%q is not keyed by its manager ID: %q", cat.Label, cat.ID)
		}
	}
}

// Applying a manager path while another write is already in flight queues the
// path write: the earlier write's completion must neither overwrite the queued
// path draft nor consume its pending state before the path write runs.
func TestQueuedManagerPathSurvivesEarlierWriteCompletion(t *testing.T) {
	s := settingsFixture()
	var submitted string
	s.OnSetManagerPath = func(_ string, path string) { submitted = path }

	tt := render(t, s, 1200, 900)
	choose(t, tt, "Homebrew")

	// Start an unrelated write A.
	s.BeginSave()

	// While A is in flight, apply path B.
	row := &s.managers.rows[0]
	row.draft.Set("/opt/custom/brew")
	tt.Frame()
	s.applyPath(row)
	if submitted != "/opt/custom/brew" {
		t.Fatalf("submitted = %q, want /opt/custom/brew", submitted)
	}

	// Write A finishes with the old overrides: B's draft and pending state stay.
	s.EndSave(nil, Snapshot{})
	tt.Frame()
	if got := row.draft.Peek(); got != "/opt/custom/brew" {
		t.Fatalf("draft after earlier write = %q, want /opt/custom/brew", got)
	}
	if !row.pending {
		t.Fatal("earlier write consumed queued path's pending state")
	}

	// Now write B runs and fails: its own completion reverts the draft and clears pending.
	s.BeginSave()
	s.EndSave(errors.New("not executable"), Snapshot{})
	tt.Frame()
	if got := row.draft.Peek(); got != "" {
		t.Errorf("draft after failed path write = %q, want empty", got)
	}
	if row.pending {
		t.Error("pending state stayed set after path write finished")
	}
}
