package search

import (
	"testing"

	"github.com/RUBisco0211/unipac/source/backend/core/manager"
	"github.com/RUBisco0211/unipac/source/locales"
	"github.com/RUBisco0211/unipac/source/views/internal/testui"
	"github.com/RUBisco0211/unipac/source/views/kit"
	"github.com/egoist/mygo/ui"
)

// A search result opens the same page the other tables do, and its facts are
// asked for: a result is not installed here, so there is no local copy to read.
func TestSearchResultOpensThePackagePage(t *testing.T) {
	v := &View{Data: fixture()}
	v.BeginQuery()
	v.Apply(1, "ripgrep", manager.SearchResult{Packages: []manager.Package{
		{Name: "ripgrep", Manager: "brew", Description: "line-oriented search tool"},
	}}, nil)
	asked := 0
	v.OnDetail = func(pkg manager.Package) {
		asked++
		if pkg.Name != "ripgrep" {
			t.Errorf("asked for %q, want ripgrep's page", pkg.Name)
		}
	}

	tt := render(t, v, 1000, 600)
	if err := tt.Click("line-oriented search tool"); err != nil {
		t.Fatalf("click the row: %v", err)
	}
	tt.Frame()
	if asked != 1 {
		t.Fatalf("asked %d times, want ripgrep's page", asked)
	}
	pkg, ok := v.Page.Pkg()
	if !ok || pkg.Name != "ripgrep" {
		t.Fatalf("the page shows %+v", pkg)
	}

	v.SetDetail(pkg, manager.Detail{
		Name: "ripgrep", Latest: "15.0.0", Summary: "searches for a regex pattern",
		Homepage: "https://github.com/BurntSushi/ripgrep", Publisher: "Andrew Gallant",
		License: "MIT", Source: "brew",
	}, nil)
	tt.Frame()
	for _, want := range []string{"searches for a regex pattern", "Andrew Gallant", "MIT", "15.0.0"} {
		if !tt.HasText(want) {
			t.Errorf("the page is missing %q: %v", want, tt.Texts())
		}
	}
	if !tt.HasText(locales.DetailClose()) {
		t.Errorf("the page has no close button: %v", tt.Texts())
	}
	testui.Settle(t, tt)
}

// Returning to Search after opening and closing a package detail dialog must
// not reopen that dialog on mount.
func TestSearchRemountDoesNotReopenClosedDetail(t *testing.T) {
	v := &View{Data: fixture()}
	v.BeginQuery()
	v.Apply(1, "ripgrep", manager.SearchResult{Packages: []manager.Package{
		{Name: "ripgrep", Manager: "brew", Description: "line-oriented search tool"},
	}}, nil)
	asked := 0
	v.OnDetail = func(manager.Package) { asked++ }

	page := ui.NewSignal(0)
	tt := testui.Render(func() {
		pal := kit.Use(kit.DefaultWash)
		ui.DynamicOn(page.Get, func(p int) {
			if p == 0 {
				v.Build(pal)
			} else {
				ui.Text("other page")
			}
		})
	}, 1000, 600)
	tt.Frame()

	if err := tt.Click("line-oriented search tool"); err != nil {
		t.Fatalf("click the row: %v", err)
	}
	tt.Frame()
	if asked != 1 || !v.Page.Open.Peek() {
		t.Fatalf("expected detail to open once (asked=%d, open=%v)", asked, v.Page.Open.Peek())
	}

	// Close the dialog, navigate away, and navigate back to Search.
	v.Page.Open.Set(false)
	tt.Frame()
	page.Set(1)
	tt.Frame()
	page.Set(0)
	tt.Frame()

	if v.Page.Open.Peek() {
		t.Fatal("returning to Search reopened the closed detail dialog")
	}
	if asked != 1 {
		t.Fatalf("returning to Search requested detail again: asked=%d, want 1", asked)
	}
	testui.Settle(t, tt)
}
