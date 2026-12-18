package inventory

import (
	"errors"
	"slices"
	"testing"

	"github.com/RUBisco0211/unipac/source/backend/core/manager"
	"github.com/egoist/mygo/ui"
)

// inventoryFixture is minimal on purpose: this package cannot import its own
// test fixtures, and these tests only need two packages from two managers.
func inventoryFixture() *Data {
	return &Data{
		Names:   map[string]string{"brew": "Homebrew", "npm": "NPM"},
		Version: 1,
		Managers: []manager.Info{
			{ID: "brew", Name: "Homebrew", Enabled: true},
			{ID: "npm", Name: "NPM", Enabled: true},
		},
		Rows: []manager.Package{
			{Name: "ripgrep", Manager: "brew", Installed: true},
			{Name: "typescript", Manager: "npm", Installed: true, Version: "5.9.3"},
		},
	}
}

// Saving an unrelated setting republishes the same manager list; the settings
// page and search filter must not treat that as a manager change.
func TestSetManagersOnlyBumpsVersionOnChange(t *testing.T) {
	d := inventoryFixture()
	d.SetManagers(d.Managers, d.Overrides)
	version := d.ManagersVersion
	d.SetManagers(d.Managers, d.Overrides)
	if d.ManagersVersion != version {
		t.Fatalf("identical manager list bumped version %d -> %d", version, d.ManagersVersion)
	}
	next := slices.Clone(d.Managers)
	next[0].Enabled = false
	d.SetManagers(next, d.Overrides)
	if d.ManagersVersion == version {
		t.Fatal("a manager change did not bump the version")
	}
}

func TestBeginActionMarksOnlyItsPackages(t *testing.T) {
	d := inventoryFixture()
	npm := d.Rows[1]
	brew := d.Rows[0]

	if !d.BeginTask("update", []manager.Package{npm}) {
		t.Fatal("the task did not start")
	}
	if got := d.Running(npm); got != "update" {
		t.Fatalf("npm task = %q, want update", got)
	}
	if got := d.Running(brew); got != "" {
		t.Fatalf("another package was marked: %q", got)
	}
	if d.BeginTask("remove", []manager.Package{npm}) {
		t.Fatal("a second operation started on the same package")
	}
	if !d.BeginTask("install", []manager.Package{brew}) {
		t.Fatal("an operation on another package was blocked")
	}

	d.EndTask([]manager.Package{npm, brew})
	if d.AnyRunning([]manager.Package{npm, brew}) {
		t.Fatal("finishing did not clear the packages")
	}
	if !d.BeginTask("remove", []manager.Package{npm}) {
		t.Fatal("the package stayed busy after its task finished")
	}
}

// A request that arrives mid-scan must not be dropped: the follow-up scan is
// what stops a task from leaving pre-task rows on screen.
func TestRefreshQueuesOneFollowUp(t *testing.T) {
	d := &Data{}

	if !d.BeginRefresh() {
		t.Fatal("first refresh did not start")
	}
	if d.BeginRefresh() {
		t.Fatal("second refresh started while one was running")
	}
	if !d.refreshPending {
		t.Fatal("the mid-scan request was dropped")
	}
	if !d.FinishRefresh(nil, nil, nil) {
		t.Fatal("finishing did not report the queued scan")
	}
	if d.refreshPending {
		t.Fatal("the queued scan was not cleared")
	}
	if !d.BeginRefresh() {
		t.Fatal("the queued scan did not start")
	}
}

// The inventory answers what it holds, which is how a search result says it is
// already installed, or that a newer version is waiting.
func TestInstalledVersionReportsWhatTheInventoryHolds(t *testing.T) {
	d := inventoryFixture()
	if _, ok := d.InstalledVersion("npm", "typescript"); !ok {
		t.Error("an installed package is reported as missing")
	}
	if _, ok := d.InstalledVersion("npm", "vite"); ok {
		t.Error("a package that is not in the inventory is reported as installed")
	}

	// A scan that drops the package is answered from the new rows.
	d.Rows = nil
	d.Version++
	if _, ok := d.InstalledVersion("npm", "typescript"); ok {
		t.Error("the answer survived the rows it came from")
	}
}

// A mark says whether a search result is installed, has a newer version, or is
// neither; a result without a version can only be said to be installed.
func TestSearchMark(t *testing.T) {
	d := inventoryFixture()
	cases := []struct {
		name string
		pkg  manager.Package
		want Mark
	}{
		{"not installed", manager.Package{Manager: "npm", Name: "vite", Version: "5.0.0"}, MarkNone},
		{"same version", manager.Package{Manager: "npm", Name: "typescript", Version: "5.9.3"}, MarkInstalled},
		{"newer version", manager.Package{Manager: "npm", Name: "typescript", Version: "6.0.0"}, MarkUpdate},
		{"no version in the inventory", manager.Package{Manager: "brew", Name: "ripgrep", Version: "14.1.1"}, MarkInstalled},
		{"no version in the result", manager.Package{Manager: "npm", Name: "typescript"}, MarkInstalled},
	}
	for _, tc := range cases {
		if got := d.SearchMark(tc.pkg); got != tc.want {
			t.Errorf("%s: mark = %v, want %v", tc.name, got, tc.want)
		}
	}
}

// Packages keyed by an adapter-scoped ID (such as mas adamIDs) match installed
// state by ID rather than display name, so two apps with the same name do not
// collide.
func TestSearchMarkUsesPackageID(t *testing.T) {
	d := &Data{
		Rows: []manager.Package{
			{Manager: "mas", ID: "111", Name: "Notes", Fullname: "111", Version: "1.0", Installed: true},
		},
		Version: 1,
	}
	if got := d.SearchMark(manager.Package{Manager: "mas", ID: "111", Name: "Notes", Version: "1.0"}); got != MarkInstalled {
		t.Errorf("same ID same version = %v, want MarkInstalled", got)
	}
	if got := d.SearchMark(manager.Package{Manager: "mas", ID: "111", Name: "Notes", Version: "2.0"}); got != MarkUpdate {
		t.Errorf("same ID newer version = %v, want MarkUpdate", got)
	}
	if got := d.SearchMark(manager.Package{Manager: "mas", ID: "222", Name: "Notes", Version: "1.0"}); got != MarkNone {
		t.Errorf("different ID same name = %v, want MarkNone", got)
	}
}

// Every method that changes the inventory publishes the change to the signals
// a page binds, and Bind makes them for a Data built as a literal.
func TestSignalsFollowTheInventory(t *testing.T) {
	d := inventoryFixture()
	s := d.Bind()
	if got := s.Version.Peek(); got != d.Version {
		t.Fatalf("version signal = %d, want %d", got, d.Version)
	}
	if got := s.ManagersVersion.Peek(); got != d.ManagersVersion {
		t.Errorf("manager version signal = %d, want %d", got, d.ManagersVersion)
	}
	if got := s.Busy.Peek(); got != 0 {
		t.Errorf("busy signal = %d, want 0", got)
	}
	if got := s.Error.Peek(); got != "" {
		t.Errorf("error signal = %q, want none", got)
	}

	// A manager change moves both versions; a scan moves the refreshing flag.
	next := slices.Clone(d.Managers)
	next[0].Enabled = false
	d.SetManagers(next, d.Overrides)
	if s.Version.Peek() != d.Version || s.ManagersVersion.Peek() != d.ManagersVersion {
		t.Errorf("a manager change left version %d and managers %d", s.Version.Peek(), s.ManagersVersion.Peek())
	}

	if !d.BeginRefresh() {
		t.Fatal("the refresh did not start")
	}
	if !s.Refreshing.Peek() {
		t.Error("the refreshing signal stayed false while a scan ran")
	}
	d.FinishRefresh(d.Rows, nil, nil)
	if s.Refreshing.Peek() {
		t.Error("the refreshing signal stayed true after the scan")
	}

	// Running an operation is shown per package, so it moves the version too.
	npm := d.Rows[1]
	d.BeginTask("update", []manager.Package{npm})
	if got := s.Busy.Peek(); got != 1 {
		t.Errorf("busy signal = %d while one package runs, want 1", got)
	}
	d.EndTask([]manager.Package{npm})
	if got := s.Busy.Peek(); got != 0 {
		t.Errorf("busy signal = %d after the task, want 0", got)
	}
}

// A scan's failure reaches the error signal, and a later success clears it.
func TestErrorSignalFollowsTheScan(t *testing.T) {
	d := &Data{}
	s := d.Bind()
	d.applyRefresh(nil, errors.New("scan failed"), nil)
	if got := s.Error.Peek(); got != "scan failed" {
		t.Errorf("error signal = %q, want the scan's failure", got)
	}
	d.applyRefresh(nil, nil, nil)
	if got := s.Error.Peek(); got != "" {
		t.Errorf("error signal = %q after a good scan, want none", got)
	}
	d.applyRefresh(nil, nil, errors.New("cache unreadable"))
	if got := s.Error.Peek(); got != "cache unreadable" {
		t.Errorf("error signal = %q, want the cache's failure", got)
	}
}

// A page binds the signals once and follows a write without being rebuilt: the
// tests of a retained view must find nothing read once, no effect that never
// runs again, and no write from the body.
func TestSignalsDriveAView(t *testing.T) {
	d := inventoryFixture()
	tt := ui.NewTester(func() {
		sig := d.Bind()
		ui.Textf("version %d", sig.Version)
		ui.Textf("busy %d", sig.Busy)
		ui.Text(func() string {
			if sig.Refreshing.Get() {
				return "scanning"
			}
			return "idle"
		})
	}, 320, 120)
	tt.Frame()
	if !tt.HasText("version 1") || !tt.HasText("busy 0") || !tt.HasText("idle") {
		t.Fatalf("the first frame shows %v", tt.Texts())
	}

	d.BeginTask("update", []manager.Package{d.Rows[1]})
	tt.Frame()
	if !tt.HasText("version 2") || !tt.HasText("busy 1") {
		t.Errorf("a running task left the view at %v", tt.Texts())
	}

	d.BeginRefresh()
	tt.Frame()
	if !tt.HasText("scanning") {
		t.Errorf("a scan left the view at %v", tt.Texts())
	}

	if got := tt.Untracked(); len(got) > 0 {
		t.Errorf("signals read once, never followed: %v", got)
	}
	if got := tt.StaticEffects(); len(got) > 0 {
		t.Errorf("effects that read no signal: %v", got)
	}
	if got := tt.OwnedWrites(); len(got) > 0 {
		t.Errorf("signals written from a body: %v", got)
	}
}
