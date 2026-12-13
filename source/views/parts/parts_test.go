package parts

import (
	"strings"
	"testing"
	"time"

	"github.com/RUBisco0211/unipac/source/backend/core/manager"
	"github.com/RUBisco0211/unipac/source/locales"
	"github.com/RUBisco0211/unipac/source/views/internal/testui"
	"github.com/RUBisco0211/unipac/source/views/kit"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// TestLoadingBarPaints checks the indeterminate bar actually draws something:
// the sweep is time-based, so the clock is advanced into the middle of a pass.
func TestLoadingBarPaints(t *testing.T) {
	tt := testui.Render(func() {
		box := ui.Box().Style(s.Width(s.Fill), s.Height(12))
		LoadingBar(box)
	}, 240, 12)
	tt.Advance(600 * time.Millisecond)

	img := tt.Image()
	b := img.Bounds()
	colors := map[uint32]struct{}{}
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bl, _ := img.At(x, y).RGBA()
			colors[uint32(r>>8)<<16|uint32(g>>8)<<8|uint32(bl>>8)] = struct{}{}
		}
	}
	if len(colors) < 2 {
		t.Fatalf("loading bar painted one colour only: %v", colors)
	}
	testui.Settle(t, tt)
}

// It paints on the box it is given, so a page beside a panel keeps the bar to
// its own share: an absolute element measured the window instead.
func TestLoadingBarStopsAtItsBox(t *testing.T) {
	const (
		boxWidth = 200
		window   = 600
	)
	tt := testui.Render(func() {
		ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			ui.Column().Style(s.Width(boxWidth), s.NoShrink(true), s.Height(s.Fill)).Children(func() {
				box := ui.Box().Style(s.Width(s.Fill), s.Height(40))
				LoadingBar(box)
			})
			// Beside it, plain page: nothing of the bar may show here.
			ui.Column().Style(s.Grow(1))
		})
	}, window, 40)
	tt.Advance(600 * time.Millisecond)

	img := tt.Image()
	beside := img.At(window-1, 1)
	for x := boxWidth + 1; x < window; x++ {
		for y := 0; y < 3; y++ {
			if img.At(x, y) != beside {
				t.Fatalf("the bar reaches x=%d, y=%d, past its %d wide box", x, y, boxWidth)
			}
		}
	}
	// And inside the box it does paint, or the test above would pass on a bar
	// that never showed.
	inside := img.At(boxWidth/2, 0)
	if inside == beside {
		t.Errorf("nothing was painted on the box: %v", inside)
	}
	testui.Settle(t, tt)
}

// The text form names the gaps for a place with no room for badges, in the same
// order, and says nothing when there are none.
func TestUnsupportedCapabilities(t *testing.T) {
	all := manager.Capabilities{
		ListInstalled: true, ListOutdated: true, Detail: true, Search: true,
		Install: true, Uninstall: true, Update: true, ListVersions: true,
	}
	if got := UnsupportedCapabilities(all); got != "" {
		t.Errorf("a manager offering everything says %q", got)
	}
	want := locales.SettingsUnsupported(strings.Join([]string{
		locales.CapabilityOutdated(), locales.CapabilityPackageInfo(),
		locales.CapabilityInstall(), locales.CapabilityUninstall(),
		locales.CapabilityVersions(),
	}, locales.CommonListSeparator()))
	if got := UnsupportedCapabilities(manager.Capabilities{ListInstalled: true, Search: true, Update: true}); got != want {
		t.Errorf("unsupported list = %q, want %q", got, want)
	}
}

// A package's page selects its summary as one paragraph and closes from its own
// button, which the selection scope does not swallow.
func TestPackagePageSummarySelects(t *testing.T) {
	pkg := manager.Package{Name: "ripgrep", Manager: "brew", Version: "14.1.1"}
	page := &PackagePage{}
	page.Show(pkg)
	// One paragraph that wraps: the summary as a manager sends it.
	const summary = "ripgrep is a line-oriented search tool that recursively searches the current directory for a regex pattern, respecting .gitignore and skipping hidden and binary files, so it is fast and safe to run in a large repository."
	page.Apply(pkg, manager.Detail{Summary: summary}, nil)
	opts := PackagePageOptions{Palette: kit.PaletteFor(kit.DefaultWash)}
	tt := testui.Render(func() {
		page.Build(opts)
	}, 1024, 740)
	tt.Frame()

	// One text of two lines: a drag from the first into the second takes both.
	block, ok := tt.Find(summary)
	if !ok {
		t.Fatalf("the summary is missing: %v", tt.Texts())
	}
	if block.H < 24 {
		t.Fatalf("the summary is one line tall (%.0f): it does not wrap", block.H)
	}
	tt.MoveTo(ui.Point{X: block.X + 2, Y: block.Y + block.H/4})
	tt.Press(ui.Point{X: block.X + 2, Y: block.Y + block.H/4}, 0)
	tt.MoveTo(ui.Point{X: block.X + 200, Y: block.Y + block.H*3/4})
	tt.Release(ui.Point{X: block.X + 200, Y: block.Y + block.H*3/4})
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyC)
	tt.Frame()
	if got := tt.Clipboard(); got != summary {
		t.Errorf("the selection copied %q, want the whole summary", got)
	}

	// The page's own controls still work: the selection scope does not swallow
	// the close button.
	if err := tt.Click(locales.DetailClose()); err != nil {
		t.Fatalf("close: %v", err)
	}
	tt.Frame()
	if page.Open.Peek() {
		t.Error("the close button did not close the page")
	}
	testui.Settle(t, tt)
}
