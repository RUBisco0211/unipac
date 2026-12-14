package dock

import (
	"testing"
	"time"

	"github.com/RUBisco0211/unipac/source/views/internal/testui"
	"github.com/egoist/mygo/ui"
)

// page builds a content area and a dock, each with a text of its own.
func page(d *State) func() {
	return func() {
		View(d,
			func() { ui.Text("content") },
			func() { ui.Text("header") },
			func() { ui.Text("body") })
	}
}

// Closing never remounts the content: the dock is the thing that comes and
// goes, and the content keeps its parent, so every frame of the slide still
// shows it.
func TestClosingNeverRemountsTheContent(t *testing.T) {
	d := &State{Height: ui.NewSignal[float32](240)}
	tt := testui.Render(page(d), 1000, 600)
	tt.Frame()
	if !tt.HasText("body") {
		t.Fatalf("the dock is not there to close: %v", tt.Texts())
	}

	d.Toggle()
	for frame := range 30 {
		tt.Advance(16 * time.Millisecond)
		tt.Frame()
		if !tt.HasText("content") {
			t.Fatalf("the content vanished on frame %d of the slide", frame)
		}
	}
	if tt.HasText("body") {
		t.Error("the dock's body is still shown")
	}
	if !tt.HasText("header") {
		t.Errorf("the folded dock dropped its header: %v", tt.Texts())
	}

	// Opening it again brings the body back.
	d.Toggle()
	tt.Frame()
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	if !tt.HasText("body") {
		t.Errorf("the body did not come back: %v", tt.Texts())
	}
	testui.Settle(t, tt)
}

// The dock's top edge is a drag: it opens the dock and sets its height within
// the limits, and a double click folds it away.
func TestEdgeDragsAndFolds(t *testing.T) {
	const win = 600
	d := &State{Height: ui.NewSignal[float32](240), Label: "dock-edge"}
	tt := testui.Render(page(d), 1000, win)
	tt.Frame()

	// The edge is a band across the dock's top, over the header it covers.
	edge := func() ui.Point {
		t.Helper()
		r, ok := tt.Find("dock-edge")
		if !ok {
			t.Fatal("the edge is not on screen")
		}
		return ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2}
	}

	from := edge()
	tt.MoveTo(from)
	tt.Press(from, 0)
	tt.MoveTo(ui.Point{X: from.X, Y: from.Y - 60})
	tt.Release(ui.Point{X: from.X, Y: from.Y - 60})
	tt.Frame()
	if d.Height.Peek() <= 240 {
		t.Errorf("dragging up gave the dock %.0f, was 240", d.Height.Peek())
	}

	// Clamped, not unbounded: dragging down reaches the minimum and stops.
	d.Height.Set(400)
	tt.Frame()
	from = edge()
	tt.MoveTo(from)
	tt.Press(from, 0)
	tt.MoveTo(ui.Point{X: from.X, Y: from.Y + 500})
	tt.Release(ui.Point{X: from.X, Y: from.Y + 500})
	tt.Frame()
	if d.Height.Peek() != MinHeight {
		t.Errorf("dragging down gave %.0f, want the minimum %.0f", d.Height.Peek(), float32(MinHeight))
	}

	// A double click folds it away.
	from = edge()
	tt.ClickCount(from, 2)
	tt.Frame()
	if !d.Closed() {
		t.Error("a double click did not fold the dock")
	}
	testui.Settle(t, tt)
}

// A drag opens and closes within the limits, opens a folded dock, and lets go
// when the pointer lifts away.
func TestDragBy(t *testing.T) {
	d := &State{Height: ui.NewSignal[float32](240)}
	d.beginDrag(100)
	d.dragTo(40)
	if got := d.Height.Peek(); got != 300 {
		t.Errorf("dragging up 60 gave %.0f, want 300", got)
	}

	d.dragTo(500)
	if got := d.Height.Peek(); got != MinHeight {
		t.Errorf("dragging down 460 gave %.0f, want the minimum %.0f", got, float32(MinHeight))
	}

	d.endDrag()
	before := d.Height.Peek()
	d.dragTo(0)
	if d.Height.Peek() != before {
		t.Errorf("a drag after the release moved the dock to %.0f", d.Height.Peek())
	}

	// A dock with no height of its own begins a drag at the default rather than
	// at nothing, so the first pixel gives it a size.
	folded := &State{Open: ui.NewSignal(false), folded: ui.NewSignal(true)}
	folded.beginDrag(100)
	folded.dragTo(90)
	if got := folded.Height.Peek(); got != DefaultHeight+10 || folded.Closed() || folded.Folded() {
		t.Errorf("dragging a folded dock gave %.0f and closed=%v", got, folded.Closed())
	}
}

// What the page does on its own opens the dock, but leaves a dock the user
// folded folded; asking for it by name opens it.
func TestShowLeavesAFoldedDockFolded(t *testing.T) {
	d := &State{Height: ui.NewSignal[float32](240)}
	d.Toggle()
	if !d.Closed() || !d.Folded() {
		t.Fatalf("the toggle left closed=%v folded=%v", d.Closed(), d.Folded())
	}
	d.Show()
	if !d.Closed() {
		t.Error("the page's own show undid the user's fold")
	}
	d.Expand()
	if d.Closed() || d.Folded() {
		t.Errorf("expand left closed=%v folded=%v", d.Closed(), d.Folded())
	}
}

// A dock with nothing to show is its header alone: an empty body would take the
// room a page could use, and say nothing in it.
func TestNilBodyLeavesTheHeaderAlone(t *testing.T) {
	const win = 600
	d := &State{Height: ui.NewSignal[float32](240), Label: "dock-edge"}
	tt := testui.Render(func() {
		View(d,
			func() { ui.Text("content") },
			func() { ui.Text("header") }, nil)
	}, 1000, win)
	tt.Frame()

	if !tt.HasText("header") {
		t.Fatalf("the header is missing: %v", tt.Texts())
	}
	// The edge is the dock's top, so where it sits says how tall the dock is.
	r, ok := tt.Find("dock-edge")
	if !ok {
		t.Fatal("the edge is missing")
	}
	if want := float32(win - HeaderHeight - 4); r.Y != want {
		t.Errorf("the edge is at %.0f, want %.0f: the dock kept room for no body", r.Y, want)
	}
	testui.Settle(t, tt)
}

// A hairline on the dock's top edge tells it from the content above, and it
// travels with the edge as the dock opens.
func TestDockDrawsItsTopEdge(t *testing.T) {
	const (
		win  = 600
		wide = 1000
	)
	d := &State{Height: ui.NewSignal[float32](240)}
	tt := testui.Render(page(d), wide, win)
	tt.Frame()

	// The content's middle column is plain, so the first row that differs from
	// the window's own is the pane's top edge.
	line := func() int {
		img := tt.Image()
		r0, g0, b0, a0 := img.At(wide/2, 0).RGBA()
		for y := 1; y < win; y++ {
			r, g, b, a := img.At(wide/2, y).RGBA()
			if r != r0 || g != g0 || b != b0 || a != a0 {
				return y
			}
		}
		return -1
	}
	if got, want := line(), win-HeaderHeight-240; got != want {
		t.Errorf("the edge is at %d, want the dock's own edge at %d", got, want)
	} else {
		img := tt.Image()
		edgePx := img.RGBAAt(wide/2, got)
		fillPx := img.RGBAAt(wide/2, got+2)
		if edgePx == fillPx {
			t.Errorf("top edge pixel %v matches pane fill %v; want a distinct hairline border", edgePx, fillPx)
		}
	}

	// Halfway through folding, the line has moved down with the edge.
	d.Toggle()
	tt.Frame()
	tt.Advance(100 * time.Millisecond)
	tt.Frame()
	if moved := line(); moved <= win-HeaderHeight-240 {
		t.Errorf("the edge stayed at %d while the dock folded", moved)
	}
	testui.Settle(t, tt)
}
