package icons

import (
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// every icon is a 24×24 drawing that MyGo can show in full: one it parsed,
// with nothing it had to leave out.
func TestIconsParse(t *testing.T) {
	all := map[string]*ui.SVG{
		"Ban":                 Ban(),
		"Bell":                Bell(),
		"Check":               Check(),
		"ChevronDown":         ChevronDown(),
		"ChevronLeft":         ChevronLeft(),
		"ChevronRight":        ChevronRight(),
		"ChevronUp":           ChevronUp(),
		"ChevronsUpDown":      ChevronsUpDown(),
		"CircleArrowUp":       CircleArrowUp(),
		"CircleFadingArrowUp": CircleFadingArrowUp(),
		"Clock":               Clock(),
		"Copy":                Copy(),
		"Download":            Download(),
		"GitBranch":           GitBranch(),
		"Info":                Info(),
		"ListTodo":            ListTodo(),
		"Loader":              Loader(),
		"Package":             Package(),
		"PanelLeft":           PanelLeft(),
		"RefreshCw":           RefreshCw(),
		"Search":              Search(),
		"Settings":            Settings(),
		"Tag":                 Tag(),
		"Trash":               Trash(),
		"X":                   X(),
	}
	for name, svg := range all {
		if svg == nil {
			t.Errorf("%s is nil", name)
			continue
		}
		if w, h := svg.Size(); w != 24 || h != 24 {
			t.Errorf("%s is %v×%v, not 24×24", name, w, h)
		}
		if left := svg.Unsupported(); len(left) > 0 {
			t.Errorf("%s has %v left out", name, left)
		}
	}
}

// an icon is parsed once: the second ask is the same drawing, not a copy.
func TestIconsAreCached(t *testing.T) {
	if Ban() != Ban() {
		t.Error("Ban was parsed twice")
	}
	if Settings() != Settings() {
		t.Error("Settings was parsed twice")
	}
}

// an icon actually paints visible stroke pixels using currentColor rather than
// parsing cleanly with an empty stroke attribute.
func TestIconsRenderVisibleStrokes(t *testing.T) {
	tt := ui.NewTester(func() {
		ui.Box().Style(s.Width(48), s.Height(48), s.Background(s.RGB(255, 255, 255)), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			ui.Icon(Search()).Style(s.Size(24), s.TextColor(s.RGB(0, 0, 0)))
		})
	}, 48, 48)
	tt.Frame()
	img := tt.Image()
	dark := 0
	for y := 0; y < 48; y++ {
		for x := 0; x < 48; x++ {
			px := img.RGBAAt(x, y)
			if px.R < 200 || px.G < 200 || px.B < 200 {
				dark++
			}
		}
	}
	if dark < 20 {
		t.Errorf("rendered Search icon has only %d non-white pixels; stroke color is missing", dark)
	}
}
