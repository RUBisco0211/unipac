package icons

import (
	"testing"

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
