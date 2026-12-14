package list

import (
	"errors"
	"testing"

	"github.com/RUBisco0211/unipac/source/backend/core/manager"
	"github.com/RUBisco0211/unipac/source/locales"
	"github.com/RUBisco0211/unipac/source/views/internal/testui"
	"github.com/RUBisco0211/unipac/source/views/kit"
	"github.com/egoist/mygo/ui"
)

// The row the user opened, as the page holds it.
func openedPkg(t *testing.T, l *View) manager.Package {
	t.Helper()
	pkg, ok := l.Page.Pkg()
	if !ok {
		t.Fatal("no package is open")
	}
	return pkg
}

// A row opens its package's page in a dialog and asks for the facts; the answer
// fills the page in.
func TestRowOpensThePackagePage(t *testing.T) {
	var asked []manager.Package
	var openedURL, revealed string
	l := &View{Data: fixture(), AllowRemove: true}
	l.OnDetail = func(pkg manager.Package) { asked = append(asked, pkg) }
	l.OnOpenURL = func(url string) { openedURL = url }
	l.OnReveal = func(path string) { revealed = path }

	tt := render(t, l, 1100, 620)
	if _, ok := l.Page.Pkg(); ok {
		t.Fatal("a page opened before anything was clicked")
	}

	// The click lands in the row, not on a control: the package's own
	// description is text the table passes to the row.
	openRow(t, tt, "Line-oriented search tool")
	pkg := openedPkg(t, l)
	if pkg.Name != "ripgrep" {
		t.Fatalf("opened %+v, want ripgrep", pkg)
	}
	if len(asked) != 1 || asked[0].Name != "ripgrep" {
		t.Fatalf("asked for %v, want ripgrep's page", asked)
	}
	if !l.Page.Open.Peek() {
		t.Error("the dialog did not open")
	}

	// The answer arrives and the page shows it.
	l.SetDetail(pkg, manager.Detail{
		Name: "ripgrep", Version: "14.1.1", Latest: "15.0.0",
		Summary: "line-oriented search tool", Homepage: "https://github.com/BurntSushi/ripgrep",
		Publisher: "Andrew Gallant", License: "MIT", Path: "/opt/homebrew/opt/ripgrep", Source: "brew",
	}, nil)
	tt.Frame()
	for _, want := range []string{
		"line-oriented search tool", "https://github.com/BurntSushi/ripgrep",
		"Andrew Gallant", "MIT", "/opt/homebrew/opt/ripgrep", "15.0.0",
		locales.DetailPublisher(), locales.DetailLicense(), locales.DetailLocation(),
	} {
		if !tt.HasText(want) {
			t.Errorf("the page is missing %q: %v", want, tt.Texts())
		}
	}

	// The page and the path are actable on.
	settle(tt)
	// The address is the link itself, and the path asks the file manager to show
	// the copy.
	if err := tt.Click("https://github.com/BurntSushi/ripgrep"); err != nil {
		t.Fatalf("open the homepage: %v", err)
	}
	if err := tt.Click("/opt/homebrew/opt/ripgrep"); err != nil {
		t.Fatalf("reveal the path: %v", err)
	}
	if openedURL != "https://github.com/BurntSushi/ripgrep" {
		t.Errorf("opened %q", openedURL)
	}
	if revealed != "/opt/homebrew/opt/ripgrep" {
		t.Errorf("revealed %q", revealed)
	}

	// Closing the dialog puts the page away.
	closePage(t, tt)
	if l.Page.Open.Peek() {
		t.Error("the dialog stayed open")
	}
}

// A double click on a row opens it, as a table's own gesture does.
func TestDoubleClickOpensTheRow(t *testing.T) {
	var opened string
	l := &View{Data: fixture(), AllowRemove: true}
	l.OnDetail = func(pkg manager.Package) { opened = pkg.Name }
	tt := render(t, l, 1100, 620)

	row, ok := tt.Find("Line-oriented search tool")
	if !ok {
		t.Fatalf("the row is not on screen: %v", tt.Texts())
	}
	tt.ClickCount(row.Center(), 2)
	settle(tt)
	if opened != "ripgrep" {
		t.Fatalf("a double click opened %q, want ripgrep", opened)
	}
}

// Remounting the list after navigating away and returning keeps query filtering
// and sorting reactive, and version columns are not sortable.
func TestRemountKeepsFilteringAndSorting(t *testing.T) {
	l := &View{Data: fixture(), AllowRemove: true}
	for _, col := range l.columns() {
		if (col.ID == "version" || col.ID == "latest") && col.Sortable {
			t.Errorf("column %q is sortable, want non-sortable", col.ID)
		}
	}
	page := ui.NewSignal(0)
	tt := testui.Render(func() {
		pal := kit.Use(kit.DefaultWash)
		ui.DynamicOn(page.Get, func(p int) {
			if p == 0 {
				l.Build(pal)
			} else {
				ui.Text("other page")
			}
		})
	}, 1100, 620)
	tt.Frame()

	// Navigate away (disposing the first mount's memos) and return.
	page.Set(1)
	tt.Frame()
	page.Set(0)
	tt.Frame()

	l.query.Set("ripgrep")
	tt.Frame()
	if got := l.rows.Peek(); len(got) != 1 || got[0].Name != "ripgrep" {
		t.Fatalf("after remount, query filter produced %+v, want only ripgrep", got)
	}

	l.query.Set("")
	l.sortOrder.Set(ui.SortOrder{Column: "name", Descending: true})
	tt.Frame()
	got := l.rows.Peek()
	if len(got) < 2 || got[0].Name < got[len(got)-1].Name {
		t.Fatalf("after remount, descending sort did not reorder rows: %+v", got)
	}
	testui.Settle(t, tt)
}

// A page read for one package never lands on another: the user may open a second
// row while the first is still being read.
func TestDetailForAnotherPackageIsDropped(t *testing.T) {
	l := &View{Data: fixture(), AllowRemove: true, OnDetail: func(manager.Package) {}}
	tt := render(t, l, 1100, 620)
	openRow(t, tt, "Line-oriented search tool")
	first := openedPkg(t, l)
	// The dialog is modal: the next row is reached by closing it first, which is
	// also when an answer for the package left behind can still arrive.
	closePage(t, tt)
	openRow(t, tt, "5.9.3")

	l.SetDetail(first, manager.Detail{Name: "ripgrep", Summary: "the first one's page"}, nil)
	tt.Frame()
	if tt.HasText("the first one's page") {
		t.Error("the first package's page landed on the second")
	}
}

// A page that could not be read completely still shows what is known, and stays
// quiet about the rest.
func TestDetailFailureStillShowsTheLocalFacts(t *testing.T) {
	l := &View{Data: fixture(), AllowRemove: true, OnDetail: func(manager.Package) {}}
	tt := render(t, l, 1100, 620)
	openRow(t, tt, "Line-oriented search tool")

	l.SetDetail(openedPkg(t, l), manager.Detail{
		Name: "ripgrep", Version: "14.1.1", Path: "/opt/homebrew/opt/ripgrep", Source: "brew",
	}, errors.New("crates.io answered 504"))
	tt.Frame()
	if !tt.HasText("/opt/homebrew/opt/ripgrep") {
		t.Errorf("the local facts are missing: %v", tt.Texts())
	}
	// A field the registry did not answer is a dash, and the failure is the
	// shell's to log: the page does not turn into an error message.
	if tt.HasText("504") || tt.HasText("crates.io answered") {
		t.Errorf("the page shows the reader an error: %v", tt.Texts())
	}
}

// The same row opens the page again without reading it a second time, and a
// different row replaces what the dialog shows.
func TestPackagePageFollowsTheRow(t *testing.T) {
	l := &View{Data: fixture(), AllowRemove: true, OnDetail: func(manager.Package) {}}
	tt := render(t, l, 1100, 620)
	openRow(t, tt, "Line-oriented search tool")
	if !l.Page.Open.Peek() {
		t.Fatal("the page did not open")
	}

	asked := 0
	l.OnDetail = func(manager.Package) { asked++ }
	closePage(t, tt)
	openRow(t, tt, "5.9.3")
	if pkg := openedPkg(t, l); pkg.Name != "typescript" {
		t.Fatalf("opening the second row left %q in the dialog", pkg.Name)
	}
	if asked != 1 {
		t.Fatalf("the second package was read %d times, want once", asked)
	}
}

// A manager whose listing prints no description has its rows described once a
// page is read, so the table says what the package is from then on.
func TestReadingAPageDescribesItsRow(t *testing.T) {
	l := &View{Data: fixture(), AllowRemove: true, OnDetail: func(manager.Package) {}}
	tt := render(t, l, 1100, 620)
	openRow(t, tt, "5.9.3")

	l.Data.Describe(openedPkg(t, l), "TypeScript is a language for application scale JavaScript")
	l.SetDetail(openedPkg(t, l), manager.Detail{
		Name: "typescript", Version: "5.9.3", Summary: "TypeScript is a language for application scale JavaScript",
	}, nil)
	tt.Frame()
	if !tt.HasText("TypeScript is a language for application scale JavaScript") {
		t.Errorf("the row is not described: %v", tt.Texts())
	}
}
