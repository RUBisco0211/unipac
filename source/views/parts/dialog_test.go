package parts

import (
	"testing"
	"time"

	"github.com/RUBisco0211/unipac/source/views/internal/testui"
	"github.com/RUBisco0211/unipac/source/views/kit"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// detail is the backdrop a dialog blurs: stripes of text, which are what makes a
// blurred backdrop measurable — a blur turns their hard edges into gradients.
func detail() {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(12), s.Gap(6)).Children(func() {
		for range 8 {
			ui.Text("The quick brown fox jumps over the lazy dog, twice over").Style(s.FontSize(13))
		}
	})
}

// rough sums the change between side-by-side pixels of the window: a sharp frame
// scores high, a blurred one low, whether or not it is also dimmed.
func rough(tt *ui.Tester) int {
	img := tt.Image()
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	total := 0
	for y := 0; y < h; y++ {
		for x := 1; x < w; x++ {
			a, b := img.At(x-1, y), img.At(x, y)
			r1, g1, b1, _ := a.RGBA()
			r2, g2, b2, _ := b.RGBA()
			total += absDiff(r1, r2) + absDiff(g1, g2) + absDiff(b1, b2)
		}
	}
	return total
}

func absDiff(a, b uint32) int {
	if a > b {
		return int(a - b)
	}
	return int(b - a)
}

// A dialog blurs the window behind it. The dim alone would only darken it, which
// keeps the edges behind the panel as sharp as they were; the blur is what makes
// the frame behind a dialog calm.
func TestDialogBlursItsBackdrop(t *testing.T) {
	p := kit.PaletteFor(kit.DefaultWash)
	open := ui.NewSignal(false)
	tt := testui.Render(func() {
		detail()
		Dialog(p, open, DialogOptions{Label: "Test"}, func(panel ui.Element) {
			ui.Text("a dialog")
		})
	}, 640, 320)
	tt.Frame()
	before := rough(tt)

	open.Set(true)
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	after := rough(tt)

	if after >= before*3/4 {
		t.Errorf("the frame behind the dialog is as sharp as it was: %d, was %d", after, before)
	}
	testui.Settle(t, tt)
}

// A closed dialog leaves the window as it was.
func TestClosedDialogLeavesNoLayer(t *testing.T) {
	p := kit.PaletteFor(kit.DefaultWash)
	open := ui.NewSignal(false)
	tt := testui.Render(func() {
		detail()
		Dialog(p, open, DialogOptions{Label: "Test"}, func(panel ui.Element) {
			ui.Text("a dialog")
		})
	}, 640, 320)
	tt.Frame()
	if tt.HasText("a dialog") {
		t.Errorf("a closed dialog drew its panel: %v", tt.Texts())
	}
	testui.Settle(t, tt)
}
