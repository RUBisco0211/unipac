package search

import (
	"strconv"
	"testing"

	"github.com/RUBisco0211/unipac/source/backend/core/manager"
	"github.com/RUBisco0211/unipac/source/locales"
	"github.com/RUBisco0211/unipac/source/views/flight"
	"github.com/RUBisco0211/unipac/source/views/internal/testui"
	"github.com/RUBisco0211/unipac/source/views/inventory"
	"github.com/RUBisco0211/unipac/source/views/kit"
	"github.com/egoist/mygo/ui"
)

// render builds the page in a headless window of w×h, as the shell does: the
// wash's palette is handed to the page, and the view runs once.
func render(t *testing.T, v *View, w, h float32) *ui.Tester {
	t.Helper()
	return testui.Render(func() { v.Build(kit.PaletteFor(kit.DefaultWash)) }, w, h)
}

// fixture is the shared inventory: brew and npm enabled, cargo turned off.
func fixture() *inventory.Data { return testui.Data() }

// A search can return after a manager was turned off. Its results must not
// reappear just because the page already rebuilt its rows while it was running.
func TestSearchResultsArrivingAfterManagerOffAreFiltered(t *testing.T) {
	d := fixture()
	v := &View{Data: d}
	d.SetManagers([]manager.Info{
		{ID: "brew", Name: "Homebrew", Enabled: true, Available: true},
		{ID: "npm", Name: "NPM", Enabled: false, Available: true},
	}, map[string]manager.Settings{})
	v.syncManagers() // the page reconciled while the search was in flight

	v.apply("typescript", manager.SearchResult{Packages: []manager.Package{
		{Name: "typescript", Manager: "npm"},
		{Name: "ripgrep", Manager: "brew"},
	}}, nil)

	results := v.results.Peek()
	if len(results) != 1 || results[0].Manager != "brew" {
		t.Fatalf("results from the turned-off manager survived: %+v", results)
	}
}

// Results from a manager turned off after the search ran must not linger with
// a working install button.
func TestSearchDropsResultsFromTurnedOffManagers(t *testing.T) {
	d := fixture()
	v := &View{Data: d}
	v.BeginQuery()
	v.Apply(1, "typescript", manager.SearchResult{Packages: []manager.Package{
		{Name: "typescript", Manager: "npm"},
		{Name: "ripgrep", Manager: "brew"},
	}}, nil)

	d.SetManagers([]manager.Info{
		{ID: "brew", Name: "Homebrew", Enabled: true, Available: true},
		{ID: "npm", Name: "NPM", Enabled: false, Available: true},
	}, map[string]manager.Settings{})
	v.syncManagers()

	results := v.results.Peek()
	if len(results) != 1 || results[0].Manager != "brew" {
		t.Fatalf("results after the manager was turned off: %+v", results)
	}
}

// The search page says what is happening: the hint before a search, the results
// after one, the bar while it runs, and whether the answer was cut.
func TestSearchPageSaysWhatItHolds(t *testing.T) {
	cut := locales.SearchTruncated(strconv.Itoa(manager.MaxSearchResults))
	hit := manager.Package{Name: "ripgrep", Version: "14.1.1", LatestVersion: "15.0.0", Manager: "brew"}

	results := func() *View {
		v := &View{Data: fixture()}
		v.BeginQuery()
		v.Apply(1, "rip", manager.SearchResult{Packages: []manager.Package{hit}}, nil)
		return v
	}
	cutAnswer := func() *View {
		v := &View{Data: fixture()}
		v.BeginQuery()
		v.Apply(1, "a", manager.SearchResult{Packages: []manager.Package{hit}, Truncated: true}, nil)
		return v
	}
	searching := func() *View {
		v := &View{Data: fixture()}
		v.BeginQuery()
		return v
	}

	cases := []struct {
		name   string
		view   *View
		want   []string
		absent []string
	}{
		{"before a search", &View{Data: fixture()}, []string{locales.SearchHint()}, nil},
		{
			"results",
			results(),
			[]string{"ripgrep", "15.0.0", "Homebrew"},
			// A search result is not installed, so it has no installed version.
			[]string{"14.1.1"},
		},
		{
			"searching",
			searching(),
			[]string{locales.SearchSearching(), locales.SearchProgress()},
			nil,
		},
		{"a cut answer", cutAnswer(), []string{cut}, nil},
		{"a whole answer", results(), nil, []string{cut}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tt := render(t, tc.view, 900, 500)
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
			testui.Settle(t, tt)
		})
	}
}

// The search page's manager multi-select sends the selection to the backend and
// reruns the current query with it.
func TestSearchManagerFilterGoesToTheBackend(t *testing.T) {
	d := fixture()
	d.Managers[1].Capabilities.Search = true // NPM
	v := &View{Data: d}
	v.BeginQuery()
	v.Apply(1, "query", manager.SearchResult{}, nil)
	var (
		calls int
		gotQ  string
		gotID []string
	)
	v.Submit = func(query string, managerIDs []string) {
		calls++
		gotQ = query
		gotID = managerIDs
	}
	v.syncManagers()
	if ids := v.selectedManagerIDs(); ids != nil {
		t.Fatalf("all managers should send nil, got %v", ids)
	}

	tt := render(t, v, 1000, 500)
	if err := tt.Click(locales.PackagesAllManagers()); err != nil {
		t.Fatalf("open the filter: %v", err)
	}
	tt.Frame()
	if err := tt.Click("Homebrew"); err != nil {
		t.Fatalf("uncheck Homebrew: %v", err)
	}
	tt.Frame()

	if calls != 1 || gotQ != "query" {
		t.Fatalf("search rerun = %d for %q", calls, gotQ)
	}
	if len(gotID) != 1 || gotID[0] != "npm" {
		t.Fatalf("manager IDs sent = %v, want npm only", gotID)
	}
	testui.Settle(t, tt)
}

// A manager change while the first search is still in flight reruns that
// query, even though no results have arrived yet.
func TestSearchRerunUsesInFlightQuery(t *testing.T) {
	d := fixture()
	d.Managers[1].Capabilities.Search = true
	v := &View{Data: d}
	v.BeginQuery() // the answer has not arrived: only the query is known
	v.activeQuery = "bar"
	var got string
	v.Submit = func(query string, _ []string) { got = query }
	v.syncManagers()
	v.rerunSearch()
	if got != "bar" {
		t.Fatalf("reran %q, want the in-flight query", got)
	}
}

// A manager list refresh from an unrelated settings save keeps the user's
// search-manager choices.
func TestSearchManagerFilterSurvivesListRefresh(t *testing.T) {
	d := fixture()
	d.Managers[1].Capabilities.Search = true
	v := &View{Data: d}
	v.syncManagers()
	v.managerFilter["npm"] = false
	v.managerAll = v.allManagersSelected()

	d.ManagersVersion++
	v.syncManagers()
	if v.managerFilter["npm"] {
		t.Fatal("the narrowed search filter was reset")
	}
	if v.managerFilter["brew"] != true {
		t.Fatal("a still-valid selection was dropped")
	}
}

// A search finishing after a manager change must not tell the view that the new
// list was already reconciled.
func TestSearchApplyLeavesManagerReconciliation(t *testing.T) {
	d := fixture()
	d.Managers[1].Capabilities.Search = true
	v := &View{Data: d}
	v.BeginQuery()
	v.syncManagers()

	d.Managers[2].Enabled = true
	d.Managers[2].Capabilities.Search = true
	d.ManagersVersion++
	v.apply("query", manager.SearchResult{}, nil)
	v.syncManagers()

	if !v.managerFilter["cargo"] {
		t.Fatal("the manager list was not reconciled after the search finished")
	}
}

// A newly searchable manager joins an "all" selection but not a narrowed one.
func TestSearchManagerAllIncludesNewManager(t *testing.T) {
	d := fixture()
	d.Managers[1].Capabilities.Search = true
	v := &View{Data: d}
	v.syncManagers()

	d.Managers[2].Enabled = true
	d.Managers[2].Capabilities.Search = true
	d.ManagersVersion++
	v.syncManagers()
	if !v.managerFilter["cargo"] {
		t.Fatal("the new searchable manager did not join the all selection")
	}

	v.managerFilter["cargo"] = false
	v.managerAll = false
	d.ManagersVersion++
	v.syncManagers()
	if v.managerFilter["cargo"] {
		t.Fatal("a narrowed selection gained a manager")
	}
}

// Unchecking every manager is different from "all": the backend is asked for
// nothing, not for everything.
func TestSearchNoManagersIsAnEmptySelection(t *testing.T) {
	d := fixture()
	d.Managers[1].Capabilities.Search = true
	v := &View{Data: d}
	v.syncManagers()
	for id := range v.managerFilter {
		v.managerFilter[id] = false
	}
	ids := v.selectedManagerIDs()
	if ids == nil || len(ids) != 0 {
		t.Fatalf("empty selection = %v, want a non-nil empty slice", ids)
	}
}

// A result the inventory already holds says so; the next one does not.
func TestSearchMarksInstalledResults(t *testing.T) {
	v := &View{Data: fixture()}
	v.BeginQuery()
	v.Apply(1, "type", manager.SearchResult{Packages: []manager.Package{
		{Name: "vite", Manager: "npm"},
		{Name: "typescript", Manager: "npm"},
	}}, nil)
	tt := render(t, v, 900, 500)

	badge, ok := tt.Find(locales.SearchInstalled())
	if !ok {
		t.Fatalf("the installed result is not marked: %v", tt.Texts())
	}
	row, ok := tt.Find("typescript")
	if !ok {
		t.Fatal("the installed row is missing")
	}
	if badge.Y < row.Y-2 || badge.Y > row.Y+row.H {
		t.Errorf("the badge at %v is not on the installed row %v", badge, row)
	}
	seen := 0
	for _, text := range tt.Texts() {
		if text == locales.SearchInstalled() {
			seen++
		}
	}
	if seen != 1 {
		t.Errorf("%d results are marked installed, want 1", seen)
	}
	testui.Settle(t, tt)
}

// The search table ends where the package tables do, and its install button is
// built once, in the actions column rather than in the trailing pad.
func TestSearchTableInsetsAndOneActionButton(t *testing.T) {
	const width = 900
	v := &View{Data: fixture()}
	v.BeginQuery()
	v.Apply(1, "vite", manager.SearchResult{Packages: []manager.Package{
		{Name: "vite", Manager: "npm", Version: "5.0.0"},
	}}, nil)
	tt := render(t, v, width, 500)

	seen := 0
	for _, text := range tt.Texts() {
		if text == locales.ActionsInstall() {
			seen++
		}
	}
	if seen != 1 {
		t.Errorf("%d install buttons, want one", seen)
	}
	button, ok := tt.Find(locales.ActionsInstall())
	if !ok {
		t.Fatal("the install button is missing")
	}
	if right := button.X + button.W; right > width-12 {
		t.Errorf("the install button ends at %.0f, inside the trailing pad of a %d window: %+v", right, width, button)
	}
	testui.Settle(t, tt)
}

// A result the inventory holds at another version offers an update; the version
// it holds is simply installed, which is how a package is reinstalled.
func TestSearchRowMarksTheInventoryVersion(t *testing.T) {
	cases := []struct {
		name    string
		version string
		want    []string
		absent  []string
	}{
		{
			"a newer version",
			"6.0.0",
			[]string{locales.SearchUpdateAvailable(), locales.ActionsUpdate()},
			[]string{locales.SearchInstalled(), locales.ActionsInstall()},
		},
		{
			"the version the inventory holds",
			"5.9.3",
			[]string{locales.SearchInstalled(), locales.ActionsInstall()},
			[]string{locales.SearchUpdateAvailable()},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			v := &View{Data: fixture()}
			v.BeginQuery()
			v.Apply(1, "typescript", manager.SearchResult{Packages: []manager.Package{
				{Name: "typescript", Manager: "npm", Version: tc.version},
			}}, nil)

			tt := render(t, v, 900, 500)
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
			testui.Settle(t, tt)
		})
	}
}

// The update button calls the page's update, not its install.
func TestSearchUpdateCallsOnUpdate(t *testing.T) {
	v := &View{Data: fixture()}
	var installed, updated []string
	v.OnInstall = func(pkg manager.Package, _ flight.Origin) { installed = append(installed, pkg.Name) }
	v.OnUpdate = func(pkg manager.Package, _ flight.Origin) { updated = append(updated, pkg.Name) }
	v.BeginQuery()
	v.Apply(1, "typescript", manager.SearchResult{Packages: []manager.Package{
		{Name: "typescript", Manager: "npm", Version: "6.0.0"},
	}}, nil)

	tt := render(t, v, 900, 500)
	if err := tt.Click(locales.ActionsUpdate()); err != nil {
		t.Fatalf("click: %v", err)
	}
	if len(updated) != 1 || updated[0] != "typescript" {
		t.Errorf("updated = %v, want typescript", updated)
	}
	if len(installed) != 0 {
		t.Errorf("install was called for an update: %v", installed)
	}
	testui.Settle(t, tt)
}

// A row whose package is updating says so on its button, so the action it is
// running is not offered as if nothing were happening.
func TestSearchWorkingRowSaysItIsUpdating(t *testing.T) {
	v := &View{Data: fixture()}
	v.BeginQuery()
	v.Apply(1, "typescript", manager.SearchResult{Packages: []manager.Package{
		{Name: "typescript", Manager: "npm", Version: "6.0.0"},
	}}, nil)
	v.Data.BeginTask("update", []manager.Package{{Manager: "npm", Name: "typescript"}})

	tt := render(t, v, 900, 500)
	if !tt.HasText(locales.ActionsUpdating()) {
		t.Fatalf("the row does not say it is updating: %v", tt.Texts())
	}
	testui.Settle(t, tt)
}
