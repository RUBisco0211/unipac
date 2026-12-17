package list

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/RUBisco0211/unipac/source/backend/core/manager"
	"github.com/RUBisco0211/unipac/source/locales"
	"github.com/RUBisco0211/unipac/source/views/flight"
	"github.com/RUBisco0211/unipac/source/views/internal/testui"
	"github.com/RUBisco0211/unipac/source/views/inventory"
	"github.com/RUBisco0211/unipac/source/views/kit"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// render builds a page in a headless window, in the default wash, and checks
// when the test ends that the page left nothing reading a signal once, running
// an effect that never runs again, or writing one from a body.
func render(t *testing.T, l *View, w, h float32) *ui.Tester {
	t.Helper()
	tt := testui.Render(func() { l.Build(kit.PaletteFor(kit.DefaultWash)) }, w, h)
	t.Cleanup(func() { testui.Settle(t, tt) })
	return tt
}

// openRow opens the package whose row shows text: a click on a row reads it,
// and the dialog fades in.
func openRow(t *testing.T, tt *ui.Tester, text string) {
	t.Helper()
	row, ok := tt.Find(text)
	if !ok {
		t.Fatalf("%q is not on screen: %v", text, tt.Texts())
	}
	tt.ClickAt(row.Center())
	tt.Frame()
	settle(tt)
}

// settle runs the frames a dialog's transition takes.
func settle(tt *ui.Tester) { tt.Advance(300 * time.Millisecond) }

// closePage closes the package page and lets the dialog go.
func closePage(t *testing.T, tt *ui.Tester) {
	t.Helper()
	if err := tt.Click(locales.DetailClose()); err != nil {
		t.Fatalf("close: %v", err)
	}
	settle(tt)
}

func fixture() *inventory.Data { return testui.Data() }

// The installed and outdated pages say what they hold: the rows the scan found,
// the cache that stays on screen while a scan runs, and how an inventory with
// nothing in it reads.
func TestListViewSaysWhatItHolds(t *testing.T) {
	cases := []struct {
		name   string
		build  func() *View
		want   []string
		absent []string
	}{
		{
			"rows",
			func() *View { return &View{Data: fixture()} },
			[]string{"ripgrep", "14.1.1", "Line-oriented search tool", "Homebrew", "typescript", "6.0.0"},
			nil,
		},
		{
			// The window opens on the cached rows; only the thin bar says a scan
			// is running.
			"cached rows while refreshing",
			func() *View { d := fixture(); d.Refreshing = true; return &View{Data: d} },
			[]string{"ripgrep", "typescript"},
			nil,
		},
		{
			"empty inventory",
			func() *View { d := fixture(); d.Rows = nil; return &View{Data: d} },
			[]string{locales.PackagesEmpty()},
			nil,
		},
		{
			"outdated page with nothing outdated",
			func() *View {
				d := fixture()
				for i := range d.Rows {
					d.Rows[i].Outdated = false
				}
				return &View{Data: d, OutdatedOnly: true}
			},
			[]string{locales.OutdatedEmpty()},
			nil,
		},
		{
			// The first scan is not an empty inventory: it says it is looking.
			"first scan",
			func() *View { d := fixture(); d.Rows = nil; d.Refreshing = true; return &View{Data: d} },
			[]string{locales.PackagesScanning()},
			[]string{locales.PackagesEmpty()},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tt := render(t, tc.build(), 900, 500)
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
		})
	}
}

// The page is retained: it asks for no frame while nothing moves, and the only
// thing that sweeps on its own is the scan's bar, for as long as the scan runs.
func TestThePageIsAtRestWhenNothingRuns(t *testing.T) {
	d := fixture()
	l := &View{Data: d}
	tt := render(t, l, 900, 500)
	settle(tt)
	if tt.FrameRequested() {
		t.Fatal("an idle page asks for frames")
	}

	d.BeginRefresh()
	tt.Frame()
	tt.Advance(100 * time.Millisecond)
	if !tt.FrameRequested() {
		t.Error("the scan's bar is not sweeping")
	}

	d.FinishRefresh(d.Rows, nil, nil)
	tt.Frame()
	tt.Advance(time.Second)
	if tt.FrameRequested() {
		t.Error("the page asks for frames once the scan is done")
	}
}

func TestUpdateActionRespectsCapability(t *testing.T) {
	d := fixture()
	d.Managers[1].Capabilities.Update = false // npm
	d.Rows = d.Rows[1:]                       // typescript is outdated
	called := 0
	l := &View{Data: d, OnUpdate: func(manager.Package, flight.Origin) { called++ }}

	tt := render(t, l, 1000, 500)
	if err := tt.Click(locales.ActionsUpdate()); err != nil {
		t.Fatalf("click: %v", err)
	}
	tt.Frame()
	if called != 0 {
		t.Fatalf("update fired for a manager without the capability")
	}
}

func TestBulkUpdateSendsOnlyUpdatablePackages(t *testing.T) {
	d := fixture()
	// A manager that cannot update, holding an outdated package: sending it
	// along would fail the batch after earlier groups had run.
	d.Managers = append(d.Managers, manager.Info{
		ID: "cargo", Name: "Cargo", Enabled: true,
		Capabilities: manager.Capabilities{ListInstalled: true, Update: false},
	})
	d.Names["cargo"] = "Cargo"
	d.Rows = append(d.Rows,
		manager.Package{Name: "stale-crate", Version: "1.0.0", Manager: "cargo", Outdated: true})

	var got []manager.Package
	l := &View{Data: d, AllowRemove: true, OnBulkUpdate: func(pkgs []manager.Package, _ flight.Origin) { got = pkgs }}
	tt := render(t, l, 1000, 500)
	for _, pkg := range l.rows.Peek() {
		l.chosen.Add(inventory.Key(pkg))
	}
	tt.Frame()

	if err := tt.Click(locales.PackagesBulkUpdate()); err != nil {
		t.Fatalf("click: %v", err)
	}
	tt.Frame()
	if len(got) != 1 || got[0].Name != "typescript" {
		t.Fatalf("bulk update sent %+v, want only the updatable package", got)
	}
}

func TestDisabledActionExplainsItself(t *testing.T) {
	d := fixture()
	d.Managers[1].Capabilities.Update = false // npm
	d.Rows = d.Rows[1:]                       // typescript, outdated
	l := &View{Data: d}

	tt := render(t, l, 1000, 500)
	if err := tt.Hover(locales.ActionsUpdate()); err != nil {
		t.Fatalf("hover the update control: %v", err)
	}
	tt.Advance(2 * time.Second)

	if !tt.HasText(locales.ActionUnsupported()) {
		t.Fatalf("disabled action gave no reason: %v", tt.Texts())
	}
}

func TestFirstScanSaysScanning(t *testing.T) {
	d := fixture()
	d.Rows = nil
	d.Refreshing = true
	l := &View{Data: d}
	tt := render(t, l, 900, 500)

	if !tt.HasText(locales.PackagesScanning()) {
		t.Fatalf("first scan shows no progress text: %v", tt.Texts())
	}
	if tt.HasText(locales.PackagesEmpty()) {
		t.Fatalf("first scan claims the inventory is empty: %v", tt.Texts())
	}
}

func TestOutdatedViewFiltersRows(t *testing.T) {
	l := &View{Data: fixture(), OutdatedOnly: true}
	tt := render(t, l, 900, 500)

	if !tt.HasText("typescript") {
		t.Errorf("outdated row missing: %v", tt.Texts())
	}
	if tt.HasText("ripgrep") {
		t.Errorf("up-to-date row should be filtered out: %v", tt.Texts())
	}
}

func TestListViewManagerFilter(t *testing.T) {
	l := &View{Data: fixture()}
	tt := render(t, l, 900, 500)
	l.managers.Set([]string{"brew"})
	tt.Frame()

	rows := l.rows.Peek()
	if len(rows) != 1 || rows[0].Name != "ripgrep" {
		t.Fatalf("manager filter kept %d rows: %+v", len(rows), rows)
	}
}

func TestListViewQueryFilter(t *testing.T) {
	l := &View{Data: fixture()}
	tt := render(t, l, 900, 500)

	l.query.Set("line-oriented")
	tt.Frame()
	if rows := l.rows.Peek(); len(rows) != 1 || rows[0].Name != "ripgrep" {
		t.Fatalf("query filter kept %d rows: %+v", len(rows), rows)
	}

	l.query.Set("nothing matches this")
	tt.Frame()
	if rows := l.rows.Peek(); len(rows) != 0 {
		t.Fatalf("query filter kept %d rows", len(rows))
	}
}

func TestManagerCountsFollowThePage(t *testing.T) {
	d := fixture()

	installed := &View{Data: d}
	tt := render(t, installed, 900, 500)
	if count := installed.counts.Peek(); count.by["brew"] != 1 || count.by["npm"] != 1 || count.total != 2 {
		t.Fatalf("installed counts = %+v", count)
	}

	// The outdated page counts only what it can show.
	outdated := &View{Data: d, OutdatedOnly: true}
	render(t, outdated, 900, 500)
	if count := outdated.counts.Peek(); count.by["brew"] != 0 || count.by["npm"] != 1 || count.total != 1 {
		t.Fatalf("outdated counts = %+v", count)
	}

	// The query narrows them too, and the manager filter does not.
	outdated.query.Set("ripgrep")
	tt.Frame()
	if count := outdated.counts.Peek(); count.total != 0 {
		t.Fatalf("outdated total after query = %d, want 0", count.total)
	}
	outdated.query.Set("")
	outdated.managers.Set([]string{"brew"})
	tt.Frame()
	if count := outdated.counts.Peek(); count.total != 1 {
		t.Fatalf("manager filter changed the counts: total %d", count.total)
	}

	d.Rows = append(d.Rows, manager.Package{Name: "git", Manager: "brew", Outdated: true})
	d.FinishRefresh(d.Rows, nil, nil)
	tt.Frame()
	if count := outdated.counts.Peek(); count.by["brew"] != 1 || count.total != 2 {
		t.Fatalf("counts after a new row = %+v", count)
	}
}

func TestManagerSelectListsManagersWithCounts(t *testing.T) {
	l := &View{Data: fixture()}
	tt := render(t, l, 1000, 500)

	exact := func(want string) bool {
		for _, text := range tt.Texts() {
			if text == want {
				return true
			}
		}
		return false
	}
	if exact("Homebrew (1)") || exact("NPM (1)") {
		t.Fatalf("counts shown before opening: %v", tt.Texts())
	}
	if err := tt.Click(locales.PackagesAllManagers()); err != nil {
		t.Fatalf("click: %v", err)
	}
	tt.Frame()
	// Two packages overall, one in each manager.
	if !exact(locales.PackagesAllManagers() + " (2)") {
		t.Errorf("total count missing: %v", tt.Texts())
	}
	if !exact("Homebrew (1)") || !exact("NPM (1)") {
		t.Errorf("per-manager counts missing: %v", tt.Texts())
	}
}

func TestListViewSortsByName(t *testing.T) {
	l := &View{Data: fixture()}
	tt := render(t, l, 900, 500)

	l.sortOrder.Set(ui.SortOrder{Column: "name"})
	tt.Frame()
	rows := l.rows.Peek()
	if rows[0].Name != "ripgrep" || rows[1].Name != "typescript" {
		t.Fatalf("ascending order wrong: %q, %q", rows[0].Name, rows[1].Name)
	}

	l.sortOrder.Set(ui.SortOrder{Column: "name", Descending: true})
	tt.Frame()
	rows = l.rows.Peek()
	if rows[0].Name != "typescript" || rows[1].Name != "ripgrep" {
		t.Fatalf("descending order wrong: %q, %q", rows[0].Name, rows[1].Name)
	}
}

func TestSelectionTracksVisibleRowsOnly(t *testing.T) {
	l := &View{Data: fixture()}
	tt := render(t, l, 900, 500)

	l.chosen.Add(inventory.Key(l.rows.Peek()[0]))
	l.chosen.Add("brew:gone")
	tt.Frame()
	if selected := l.chosenRows(l.rows.Peek()); len(selected) != 1 || selected[0].Name != "ripgrep" {
		t.Fatalf("chosenRows = %+v", selected)
	}

	l.managers.Set([]string{"npm"})
	tt.Frame()
	if l.chosen.Len() != 0 {
		t.Fatalf("selection kept %d hidden rows", l.chosen.Len())
	}
}

// The bulk actions keep their place in the bar without a selection, disabled,
// so choosing a row does not move everything beside them.
func TestBulkActionsStayDisabledWithoutASelection(t *testing.T) {
	d := fixture()
	l := &View{Data: d, AllowRemove: true}
	ran := 0
	l.OnBulkUpdate = func([]manager.Package, flight.Origin) { ran++ }
	l.OnBulkRemove = func([]manager.Package, flight.Origin) { ran++ }
	tt := render(t, l, 1000, 500)

	for _, label := range []string{locales.PackagesBulkUpdate(), locales.PackagesBulkUninstall()} {
		if !tt.HasText(label) {
			t.Fatalf("%q is missing from the bar: %v", label, tt.Texts())
		}
		if err := tt.Click(label); err != nil {
			t.Fatalf("click %q: %v", label, err)
		}
		tt.Frame()
	}
	if ran != 0 {
		t.Errorf("a disabled bulk action ran %d times", ran)
	}
}

// A row's box is what chooses it for the bulk actions: ticking it changes the
// choice and leaves the page closed, and the header's box ticks every row
// shown.
func TestCheckboxesChooseRowsForTheBulkActions(t *testing.T) {
	asked := 0
	l := &View{Data: fixture(), AllowRemove: true, OnDetail: func(manager.Package) { asked++ }}
	tt := render(t, l, 900, 500)

	box, ok := tt.AccessByRole(ui.RoleCheckBox, "ripgrep")
	if !ok {
		t.Fatalf("ripgrep has no box: %v", tt.Texts())
	}
	tt.ClickAt(box.Bounds.Center())
	tt.Frame()
	if !l.chosen.PeekHas("brew:ripgrep") {
		t.Fatalf("ticking a box chose %v, want ripgrep", l.chosen.PeekKeys())
	}
	if asked != 0 || l.Page.Open.Peek() {
		t.Error("ticking a box read the package")
	}

	all, ok := tt.AccessByRole(ui.RoleCheckBox, locales.PackagesSelectAll())
	if !ok {
		t.Fatalf("the header has no select-all box: %v", tt.Texts())
	}
	tt.ClickAt(all.Bounds.Center())
	tt.Frame()
	if l.chosen.Len() != 2 {
		t.Fatalf("select-all chose %v, want every row", l.chosen.PeekKeys())
	}

	// A second click takes them all out again.
	tt.ClickAt(all.Bounds.Center())
	tt.Frame()
	if l.chosen.Len() != 0 {
		t.Fatalf("select-all left %v chosen", l.chosen.PeekKeys())
	}
}

// Unticking one row leaves the others chosen: the header's box follows the
// choice, and must not clear it as it follows.
func TestUntickingOneRowKeepsTheOthers(t *testing.T) {
	l := &View{Data: fixture(), AllowRemove: true}
	tt := render(t, l, 900, 500)

	all, ok := tt.AccessByRole(ui.RoleCheckBox, locales.PackagesSelectAll())
	if !ok {
		t.Fatalf("the header has no select-all box: %v", tt.Texts())
	}
	tt.ClickAt(all.Bounds.Center())
	tt.Frame()
	if l.chosen.Len() != 2 {
		t.Fatalf("select-all chose %v, want every row", l.chosen.PeekKeys())
	}

	box, ok := tt.AccessByRole(ui.RoleCheckBox, "ripgrep")
	if !ok {
		t.Fatalf("ripgrep has no box: %v", tt.Texts())
	}
	tt.ClickAt(box.Bounds.Center())
	tt.Frame()
	if l.chosen.Len() != 1 || !l.chosen.PeekHas("npm:typescript") {
		t.Fatalf("unticking one row chose %v, want only typescript", l.chosen.PeekKeys())
	}
}

// Reading a row is not choosing it: the page opens and what the checkboxes
// chose stays as it was, so the bar still acts on the rows the user ticked.
func TestClickingARowReadsItWithoutChoosing(t *testing.T) {
	l := &View{Data: fixture(), AllowRemove: true, OnDetail: func(manager.Package) {}}
	tt := render(t, l, 900, 500)
	l.chosen.Add("npm:typescript")
	tt.Frame()

	openRow(t, tt, "Line-oriented search tool")
	if pkg := openedPkg(t, l); pkg.Name != "ripgrep" {
		t.Fatalf("opened %q, want ripgrep", pkg.Name)
	}
	if l.chosen.Len() != 1 || !l.chosen.PeekHas("npm:typescript") {
		t.Fatalf("reading a row chose %v, want the choice kept", l.chosen.PeekKeys())
	}
}

func TestBulkBarAppearsWithSelection(t *testing.T) {
	l := &View{Data: fixture(), AllowRemove: true}
	tt := render(t, l, 1000, 500)

	l.chosen.Add(inventory.Key(l.rows.Peek()[0]))
	tt.Frame()
	if !tt.HasText(locales.PackagesBulkUpdate()) {
		t.Errorf("bulk update missing: %v", tt.Texts())
	}
	if !tt.HasText(locales.PackagesBulkUninstall()) {
		t.Errorf("bulk remove missing: %v", tt.Texts())
	}
	if !tt.HasText(locales.CommonSelectionCount(1, 2)) {
		t.Errorf("selected chip missing: %v", tt.Texts())
	}
}

func TestOutdatedPageHidesUninstall(t *testing.T) {
	l := &View{Data: fixture(), OutdatedOnly: true, AllowRemove: false}
	tt := render(t, l, 1000, 500)
	l.chosen.Add(inventory.Key(l.rows.Peek()[0]))
	tt.Frame()

	if tt.HasText(locales.ActionsUninstall()) {
		t.Errorf("row uninstall exposed on the outdated page: %v", tt.Texts())
	}
	if tt.HasText(locales.PackagesBulkUninstall()) {
		t.Errorf("bulk uninstall exposed on the outdated page: %v", tt.Texts())
	}
	if !tt.HasText(locales.PackagesBulkUpdate()) {
		t.Errorf("bulk update missing: %v", tt.Texts())
	}
}

func TestUpdateActionRespectsOutdatedFlag(t *testing.T) {
	d := fixture()
	d.Rows = d.Rows[:1] // ripgrep is up to date
	called := 0
	l := &View{Data: d, OnUpdate: func(manager.Package, flight.Origin) { called++ }}

	tt := render(t, l, 1000, 500)
	if err := tt.Click(locales.ActionsUpdate()); err != nil {
		t.Fatalf("click: %v", err)
	}
	tt.Frame()
	if called != 0 {
		t.Fatalf("update fired for an up-to-date package")
	}
}

func TestUpdateActionFires(t *testing.T) {
	d := fixture()
	d.Rows = d.Rows[1:] // typescript is outdated
	var got manager.Package
	called := 0
	l := &View{Data: d, OnUpdate: func(pkg manager.Package, _ flight.Origin) { called++; got = pkg }}

	tt := render(t, l, 1000, 500)
	if err := tt.Click(locales.ActionsUpdate()); err != nil {
		t.Fatalf("click: %v", err)
	}
	tt.Frame()
	if called != 1 {
		t.Fatalf("update fired %d times, want 1", called)
	}
	if got.Name != "typescript" || got.Manager != "npm" {
		t.Fatalf("wrong package: %+v", got)
	}
}

// Turning a manager off while its filter is active must not leave the page on
// a filter the manager select no longer offers.
func TestDisabledManagerFilterResets(t *testing.T) {
	d := fixture()
	l := &View{Data: d}
	tt := render(t, l, 900, 500)
	l.managers.Set([]string{"npm"}) // select NPM only
	tt.Frame()

	// The rescan that follows the setting drops the manager's rows.
	d.Rows = d.Rows[:1]
	d.SetManagers([]manager.Info{
		{ID: "brew", Name: "Homebrew", Enabled: true, Available: true},
	}, map[string]manager.Settings{})
	tt.Frame()

	selected := l.selected.Peek()
	if slices.Contains(selected, "npm") || !slices.Contains(selected, "brew") {
		t.Fatalf("filter kept the turned-off manager: %v", selected)
	}
	rows := l.rows.Peek()
	if len(rows) != 1 || rows[0].Manager != "brew" {
		t.Fatalf("rows after reset = %+v", rows)
	}
}

// A manager enabled while everything was selected joins the selection; its
// packages must not disappear behind the filter.
func TestEnablingManagerKeepsAllSelected(t *testing.T) {
	d := fixture()
	l := &View{Data: d}
	tt := render(t, l, 1000, 500)

	managers := slices.Clone(d.Managers)
	managers[2].Enabled = true
	d.SetManagers(managers, d.Overrides)
	d.Rows = append(d.Rows, manager.Package{Name: "serde", Version: "1.0.0", Manager: "cargo", Installed: true})
	d.FinishRefresh(d.Rows, nil, nil)
	tt.Frame()

	if !slices.Contains(l.selected.Peek(), "cargo") {
		t.Fatal("the newly enabled manager was not selected")
	}
	found := false
	for _, row := range l.rows.Peek() {
		if row.Name == "serde" {
			found = true
		}
	}
	if !found {
		t.Fatalf("the new manager's package is hidden: %+v", l.rows.Peek())
	}
}

func TestManagerFilterMultiSelect(t *testing.T) {
	l := &View{Data: fixture()}
	tt := render(t, l, 1000, 500)

	if err := tt.Click(locales.PackagesAllManagers()); err != nil {
		t.Fatalf("open the filter: %v", err)
	}
	tt.Frame()
	if err := tt.Click("Homebrew (1)"); err != nil {
		t.Fatalf("uncheck Homebrew: %v", err)
	}
	tt.Frame()

	if slices.Contains(l.managers.Peek(), "brew") {
		t.Fatal("Homebrew stayed selected")
	}
	rows := l.rows.Peek()
	if len(rows) != 1 || rows[0].Manager != "npm" {
		t.Fatalf("rows after unchecking = %+v", rows)
	}

	// Unchecking the remaining manager leaves 0 selected rather than snapping back to all.
	if err := tt.Click("NPM (1)"); err != nil {
		t.Fatalf("uncheck NPM: %v", err)
	}
	tt.Frame()
	if got := l.selected.Peek(); len(got) != 0 {
		t.Fatalf("selected after unchecking all individually = %v, want empty", got)
	}
	if got := l.rows.Peek(); len(got) != 0 {
		t.Fatalf("rows after unchecking all individually = %+v, want empty", got)
	}

	// Toggling the All row unchecks all managers, and clicking it again re-selects all.
	allRow := locales.PackagesAllManagers() + " (2)"
	if err := tt.Click(allRow); err != nil {
		t.Fatalf("check All managers: %v", err)
	}
	tt.Frame()
	if got := len(l.rows.Peek()); got != 2 {
		t.Fatalf("rows after checking All = %d, want 2", got)
	}
	if err := tt.Click(allRow); err != nil {
		t.Fatalf("uncheck All managers: %v", err)
	}
	tt.Frame()
	if got := l.selected.Peek(); len(got) != 0 {
		t.Fatalf("selected after unchecking All = %v, want empty", got)
	}
	if got := l.rows.Peek(); len(got) != 0 {
		t.Fatalf("rows after unchecking All = %+v, want empty", got)
	}
}

// longList is a list long enough to scroll, with a manager column that sorts into
// a different order than the name column.
func longList() *View {
	d := fixture()
	d.Rows = nil
	for i := range 200 {
		d.Rows = append(d.Rows, manager.Package{
			Name:      fmt.Sprintf("pkg-%03d", i),
			Manager:   []string{"brew", "npm"}[i%2],
			Installed: true,
		})
	}
	l := &View{Data: d, AllowRemove: true}
	return l
}

// Sorting a column moves rows, so a table that kept its place by the item at
// its top would scroll to wherever that item went, which often means the end.
func TestSortKeepsScrollOffset(t *testing.T) {
	l := longList()
	tt := render(t, l, 900, 400)

	l.table.Rows.ScrollTo(100, s.Start)
	tt.Frame()
	before, _ := l.table.Rows.Visible()

	if err := tt.Click(locales.TableManager()); err != nil {
		t.Fatalf("click the manager header: %v", err)
	}
	tt.Frame()
	after, _ := l.table.Rows.Visible()

	if after != before {
		t.Fatalf("sorting scrolled the table from row %d to %d", before, after)
	}
}

// Filtering to fewer rows than the offset must land on the last rows, as a list
// clamped to its content does, rather than stay past the end.
func TestFilterKeepsScrollWithinRange(t *testing.T) {
	l := longList()
	tt := render(t, l, 900, 400)

	l.table.Rows.ScrollTo(100, s.Start)
	tt.Frame()

	l.query.Set("pkg-1")
	tt.Frame()
	first, last := l.table.Rows.Visible()

	rows := l.rows.Peek()
	if last != len(rows) {
		t.Fatalf("visible %d..%d of %d rows, want the end of the list", first, last, len(rows))
	}
}

// The row buttons belong to the actions column: with them drawn anywhere else
// they are squeezed to a sliver at the window edge, which is what a stale
// column index does.
func TestRowActionsStayInTheActionsColumn(t *testing.T) {
	const width = 900
	l := &View{Data: fixture(), AllowRemove: true}
	tt := render(t, l, width, 500)

	if _, ok := tt.Find(locales.TableActions()); !ok {
		t.Fatal("the actions header is missing")
	}
	for _, want := range []string{locales.ActionsUpdate(), locales.ActionsUninstall()} {
		button, ok := tt.Find(want)
		if !ok {
			t.Fatalf("%q is missing", want)
		}
		if button.W == 0 || button.H == 0 {
			t.Errorf("%q is clipped to %+v", want, button)
		}
		// 8 DIPs of pad follow the table, so nothing may reach its right edge.
		if right := button.X + button.W; right > width-8 {
			t.Errorf("%q ends at %.0f, inside the trailing pad of a %d window: %+v", want, right, width, button)
		}
	}
}

// The selection's count sits in the package header, where the user looks after
// choosing rows, after its title.
func TestSelectionCountIsInThePackageHeader(t *testing.T) {
	l := &View{Data: fixture(), AllowRemove: true}
	tt := render(t, l, 900, 500)
	l.chosen.Add(inventory.Key(l.rows.Peek()[0]))
	tt.Frame()

	count, ok := tt.Find(locales.CommonSelectionCount(1, 2))
	if !ok {
		t.Fatalf("the count is missing: %v", tt.Texts())
	}
	// The header cell is what the title names, so the count must be inside it.
	header, ok := tt.Find(locales.TablePackage())
	if !ok {
		t.Fatal("the package header is missing")
	}
	if count.X < header.X || count.X+count.W > header.X+header.W ||
		count.Y < header.Y || count.Y+count.H > header.Y+header.H {
		t.Errorf("the count %+v is not in the package header %+v", count, header)
	}
}

// textCount counts the elements showing s, so a tooltip that appears adds one.
func textCount(tt *ui.Tester, s string) int {
	n := 0
	for _, text := range tt.Texts() {
		if text == s {
			n++
		}
	}
	return n
}

// Every version and every description carries a tooltip: the cells are one line
// and clip, so the tooltip is where the whole value is read.
func TestVersionAndDescriptionHaveTooltips(t *testing.T) {
	l := &View{Data: fixture(), AllowRemove: true}
	tt := render(t, l, 900, 500)

	for _, want := range []string{"Line-oriented search tool", "6.0.0"} {
		target, ok := tt.Find(want)
		if !ok {
			t.Fatalf("%q is not on screen", want)
		}
		before := textCount(tt, want)
		tt.MoveTo(target.Center())
		tt.Advance(time.Second)
		tt.Frame()
		if after := textCount(tt, want); after != before+1 {
			t.Errorf("%q showed %d times before the hover and %d after; want one more for its tooltip", want, before, after)
		}
	}
}

// Uninstalling asks first, and answering is the danger button's click: a stray
// click on the row cannot confirm it.
func TestUninstallAsksBeforeRemoving(t *testing.T) {
	var removed []string
	l := &View{Data: fixture(), AllowRemove: true}
	l.OnRemove = func(pkg manager.Package, _ flight.Origin) { removed = append(removed, pkg.Name) }
	tt := render(t, l, 900, 500)

	if err := tt.RightClick("ripgrep"); err != nil {
		t.Fatalf("right click on a row: %v", err)
	}
	if err := tt.ChooseMenuItem(locales.ActionsUninstall()); err != nil {
		t.Fatalf("choose %q: %v", locales.ActionsUninstall(), err)
	}
	tt.Frame()
	if !tt.HasText(locales.UninstallTitle()) {
		t.Fatalf("no confirmation was asked: %v", tt.Texts())
	}

	// Cancelling removes nothing.
	if err := tt.Click(locales.CommonCancel()); err != nil {
		t.Fatalf("cancel: %v", err)
	}
	tt.Frame()
	if len(removed) != 0 {
		t.Fatalf("cancelling removed %v", removed)
	}

	if err := tt.RightClick("ripgrep"); err != nil {
		t.Fatalf("right click on a row: %v", err)
	}
	if err := tt.ChooseMenuItem(locales.ActionsUninstall()); err != nil {
		t.Fatalf("choose %q: %v", locales.ActionsUninstall(), err)
	}
	tt.Frame()
	if err := tt.Click(locales.UninstallConfirm()); err != nil {
		t.Fatalf("confirm: %v", err)
	}
	tt.Frame()
	if len(removed) != 1 || removed[0] != "ripgrep" {
		t.Errorf("removed = %v, want ripgrep", removed)
	}
	if tt.HasText(locales.UninstallTitle()) {
		t.Error("the dialog stayed open")
	}
}

// The bulk uninstall asks the same way and sends every package it asked about.
func TestBulkUninstallAsksBeforeRemoving(t *testing.T) {
	var removed []manager.Package
	l := &View{Data: fixture(), AllowRemove: true}
	l.OnBulkRemove = func(pkgs []manager.Package, _ flight.Origin) { removed = pkgs }
	tt := render(t, l, 1000, 500)
	l.chosen.Add(inventory.Key(l.rows.Peek()[0]))
	tt.Frame()

	if err := tt.Click(locales.PackagesBulkUninstall()); err != nil {
		t.Fatalf("click the bulk uninstall: %v", err)
	}
	tt.Frame()
	if !tt.HasText(locales.UninstallBulkTitle()) {
		t.Fatalf("no confirmation was asked: %v", tt.Texts())
	}
	if err := tt.Click(locales.UninstallConfirm()); err != nil {
		t.Fatalf("confirm: %v", err)
	}
	tt.Frame()
	if len(removed) != 1 || removed[0].Name != "ripgrep" {
		t.Fatalf("removed = %+v, want ripgrep", removed)
	}
}

// The row's context menu offers what the row's buttons do, under the same
// rules, so the pointer never has to cross the row to reach them.
func TestPackageRowMenuOffersTheRowActions(t *testing.T) {
	l := &View{Data: fixture(), AllowRemove: true}
	tt := render(t, l, 900, 500)

	if err := tt.RightClick("ripgrep"); err != nil {
		t.Fatalf("right click on a row: %v", err)
	}
	want := []string{
		locales.PackagesMenuOpen(),
		locales.PackagesMenuCopyName(),
		"-",
		locales.ActionsUpdate(),
		locales.ActionsUninstall(),
	}
	if got := tt.Menu(); !slices.Equal(got, want) {
		t.Fatalf("menu = %v, want %v", got, want)
	}
}

func TestPackageRowMenuOpensThePage(t *testing.T) {
	var opened string
	l := &View{Data: fixture(), AllowRemove: true}
	l.OnDetail = func(pkg manager.Package) { opened = pkg.Name }
	tt := render(t, l, 900, 500)

	if err := tt.RightClick("ripgrep"); err != nil {
		t.Fatalf("right click on a row: %v", err)
	}
	if err := tt.ChooseMenuItem(locales.PackagesMenuOpen()); err != nil {
		t.Fatalf("choose %q: %v", locales.PackagesMenuOpen(), err)
	}
	if opened != "ripgrep" {
		t.Fatalf("opened %q, want ripgrep", opened)
	}
}

func TestPackageRowMenuCopiesTheName(t *testing.T) {
	l := &View{Data: fixture(), AllowRemove: true}
	tt := render(t, l, 900, 500)

	if err := tt.RightClick("ripgrep"); err != nil {
		t.Fatalf("right click on a row: %v", err)
	}
	if err := tt.ChooseMenuItem(locales.PackagesMenuCopyName()); err != nil {
		t.Fatalf("choose %q: %v", locales.PackagesMenuCopyName(), err)
	}
	if got := tt.Clipboard(); got != "ripgrep" {
		t.Fatalf("clipboard = %q, want ripgrep", got)
	}
}

func TestPackageRowMenuUpdatesOutdated(t *testing.T) {
	var updated manager.Package
	l := &View{Data: fixture(), AllowRemove: true}
	l.OnUpdate = func(pkg manager.Package, _ flight.Origin) { updated = pkg }
	tt := render(t, l, 900, 500)

	if err := tt.RightClick("typescript"); err != nil {
		t.Fatalf("right click on a row: %v", err)
	}
	if err := tt.ChooseMenuItem(locales.ActionsUpdate()); err != nil {
		t.Fatalf("choose %q: %v", locales.ActionsUpdate(), err)
	}
	if updated.Name != "typescript" {
		t.Fatalf("updated %q, want typescript", updated.Name)
	}
}

// A current package offers no update from the menu either: the item the buttons
// disable is disabled here too.
func TestPackageRowMenuKeepsDisabledActionsDisabled(t *testing.T) {
	l := &View{Data: fixture(), AllowRemove: true}
	tt := render(t, l, 900, 500)

	if err := tt.RightClick("ripgrep"); err != nil {
		t.Fatalf("right click on a row: %v", err)
	}
	if len(tt.Menu()) == 0 {
		t.Fatal("the menu did not open")
	}
	if err := tt.ChooseMenuItem(locales.ActionsUpdate()); err == nil {
		t.Fatal("a disabled item was chosen")
	}
}

// Coming back to a search field that already has a query selects it, so typing
// replaces the old query instead of landing in the middle of it.
func TestSearchFieldSelectsItsQueryOnReturn(t *testing.T) {
	l := &View{Data: fixture()}
	tt := render(t, l, 900, 500)

	field, ok := tt.Find(locales.PackagesSearchPlaceholder())
	if !ok {
		t.Fatalf("the search field is missing: %v", tt.Texts())
	}
	tt.ClickAt(field.Center())
	tt.Type("rip")
	tt.Frame()
	if got := l.query.Peek(); got != "rip" {
		t.Fatalf("query = %q after typing, want rip", got)
	}

	if err := tt.Click(locales.CommonRefresh()); err != nil {
		t.Fatalf("leave the field: %v", err)
	}
	tt.Frame()
	// Coming back without a press, as Tab does, is what the field selects its
	// query for: a click would place the caret in it instead.
	if err := tt.Focus(locales.PackagesSearchPlaceholder()); err != nil {
		t.Fatalf("focus the field: %v", err)
	}
	tt.Frame()
	tt.Type("x")
	tt.Frame()
	if got := l.query.Peek(); got != "x" {
		t.Fatalf("query = %q, want x: the old query was not selected", got)
	}
}

// The search toolbar sits with equal space above it and below it, matching the
// tasks page.
func TestSearchToolbarHasSymmetricVerticalMargin(t *testing.T) {
	l := &View{Data: fixture()}
	tt := render(t, l, 900, 500)

	field, ok := tt.Find(locales.PackagesSearchPlaceholder())
	if !ok {
		t.Fatalf("the search field is missing: %v", tt.Texts())
	}
	header, ok := tt.Find(locales.TablePackage())
	if !ok {
		t.Fatalf("the table header is missing: %v", tt.Texts())
	}
	topMargin := field.Y
	bottomMargin := header.Y - (field.Y + field.H)
	if diff := topMargin - bottomMargin; diff < -1 || diff > 1 {
		t.Errorf("toolbar top margin = %.1f, bottom margin = %.1f; want equal vertical margins", topMargin, bottomMargin)
	}
}
