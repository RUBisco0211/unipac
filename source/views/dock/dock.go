// Package dock is the console dock along the bottom of a page: a header row
// that is always there, a body that opens above it, and a top edge that is a
// drag. It is Kero's side panel turned on its side: the content grows into
// whatever the dock leaves, and the dock is a fixed height animated to and from
// its header. The content's parent never changes, so opening and closing the
// dock never remounts it.
//
// The header stays while the dock is folded, so a folded dock still names what
// it holds and offers the control that opens it again.
//
// The dock's state is signals, not fields a view rereads: a page writes them
// from its handlers, and the dock follows them without asking for a rebuild.
package dock

import (
	"math"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The dock's own height, its limits, the header it keeps when folded, and what
// the content above it keeps when the window is too short for both.
const (
	DefaultHeight = 240
	MinHeight     = 96
	MaxHeight     = 640
	// HeaderHeight is the summary row the dock always shows, and the height the
	// body opens under.
	HeaderHeight = 40
	MinContent   = 240
)

// Motion moves the dock. A curve, not a spring: a spring's tail crawls under a
// pixel a frame, which the whole pixels of a moving edge turn into a hop. This
// is the curve Kero's sidebars move on.
var Motion = ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.CubicBezier(0.25, 1, 0.5, 1)}

// State is one dock's: the signals it follows and a drag in flight. Keep it in
// the page's retained state.
type State struct {
	// ID names the dock in the element tree, so two docks on one page animate
	// apart. It may be empty for a page with one.
	ID string
	// Height is the body's height in DIPs, which a drag of the top edge sets.
	// Zero means DefaultHeight.
	Height *ui.Signal[float32]
	// Open shows the body. A state built without it shows the body.
	Open *ui.Signal[bool]
	// folded says the user folded it, so what the page does on its own — choosing
	// a task, say — leaves it folded. Toggle and Expand clear it.
	folded *ui.Signal[bool]
	// Label names the edge for assistive technology, which a page words for what
	// the dock holds.
	Label string
	// CanExpand, when set, gates whether the dock body may open (by shortcut,
	// toggle or drag): returning false keeps the dock header-only.
	CanExpand func() bool

	// dragFrom is where the pointer pressed the edge, in window DIPs, and
	// dragHeight the height it had then; dragging says a drag is in flight.
	dragFrom   float32
	dragHeight float32
	dragging   bool
}

// ensure makes the signals a state built as a literal leaves out. A signal is
// made once and then followed, so this runs in a view body and in the handlers
// alike.
func (d *State) ensure() {
	if d.Height == nil {
		d.Height = ui.NewSignal[float32](DefaultHeight)
	}
	if d.Open == nil {
		d.Open = ui.NewSignal(true)
	}
	if d.folded == nil {
		d.folded = ui.NewSignal(false)
	}
}

// Toggle opens or folds the dock.
func (d *State) Toggle() {
	d.ensure()
	open := !d.Open.Peek()
	d.Open.Set(open)
	d.folded.Set(!open)
}

// Expand opens the dock, which a page does when the user asks for what it holds.
// Unlike Show it overrides a fold: the user asked for the body by name.
func (d *State) Expand() {
	d.ensure()
	d.Open.Set(true)
	d.folded.Set(false)
}

// Show opens the dock unless the user folded it, which a page does on its own —
// choosing a task, say — without undoing that choice.
func (d *State) Show() {
	d.ensure()
	if !d.folded.Peek() {
		d.Open.Set(true)
	}
}

// Folded reports whether the user folded the dock, so a page can tell an empty
// body from one that is put away.
func (d *State) Folded() bool {
	d.ensure()
	return d.folded.Peek()
}

// Closed reports whether the body is put away, which is what a page asks when
// it decides to open the dock on its own.
func (d *State) Closed() bool {
	d.ensure()
	return !d.Open.Peek()
}

// key names one of the dock's elements, so two docks on a page stay apart.
func (d *State) key(part string) string {
	if d.ID == "" {
		return "dock-" + part
	}
	return "dock-" + d.ID + "-" + part
}

// View builds content above and the dock below it, filling the space it is
// given. header is always built; body stays mounted, clipped to nothing while
// the dock is folded, so opening it never remounts what it holds. A nil body —
// nothing to show yet — leaves the dock its header alone.
//
// It runs once, in the page's view body: what moves is bound below.
func View(d *State, content, header, body func()) {
	if d == nil {
		panic("dock.View: nil state")
	}
	d.ensure()
	size := ui.Current().Size()
	canExpand := func() bool { return d.CanExpand == nil || d.CanExpand() }
	// The animation runs from the body folded to open, and back.
	progress := ui.AnimateTo(func() float32 { return target(!d.Open.Get() || !canExpand()) }, Motion)

	// height is the body's height, within the limits and never more than the
	// window can give while the content above keeps its share.
	height := func() float32 {
		h := d.Height.Get()
		if h <= 0 {
			h = DefaultHeight
		}
		h = min(max(h, MinHeight), MaxHeight)
		if win := size.Get().Height; win > 0 {
			h = min(h, max(MinHeight, win-MinContent-HeaderHeight))
		}
		return h
	}
	// shown is how much of the body the animation uncovers, in whole pixels: the
	// edge moves, and a sub-pixel height reads as a hop.
	shown := func() float32 {
		if body == nil || !canExpand() {
			return 0
		}
		return float32(math.Round(float64(height() * progress.Get())))
	}

	column := ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Stretch))
	column.Children(func() {
		// The content grows into whatever the dock leaves, and keeps the same
		// parent whether the dock is open or not. It is clipped on the bottom
		// edge: a table taller than the room would otherwise draw under the dock,
		// which paints over it only where its own background is opaque.
		ui.Column().Key(d.key("content")).Style(s.Grow(1), s.MinHeight(0), s.Overflow(s.ClipY)).Children(func() {
			if content != nil {
				content()
			}
		})
		d.pane(progress, header, body, shown)
	})
}

// pane is the dock's box: its edge, its header, and its body while it is open.
func (d *State) pane(progress *ui.Animated, header, body func(), shown func() float32) {
	// The box is not clipped, so the edge can straddle its top: the grab band is
	// half in the content above, where the pointer expects to find it.
	pane := ui.Column().Key(d.key("pane")).Style(s.NoShrink(true))
	pane.Draw(func(p *ui.Painter, r ui.Rect) {
		if r.W <= 0 || r.H <= 0 {
			return
		}
		p.Fill(r, s.Palette.Text.Alpha(0.03), 0)
		// The header's own line tells it from the body; the top edge is what
		// separates the dock from the content.
		p.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W, H: 1}, s.Palette.Border, 0)
		if progress.Peek() > 0 {
			p.Fill(ui.Rect{X: r.X, Y: r.Y + HeaderHeight, W: r.W, H: 1}, s.Palette.Border.Alpha(0.6), 0)
		}
	})
	// Draw paints what it is asked to: the animation above it asks for the frames
	// that move the header's line.
	ui.Effect(func() {
		progress.Get()
		pane.Repaint()
	})
	pane.Children(func() {
		ui.Column().Style(s.NoShrink(true), s.Height(HeaderHeight), s.Overflow(s.ClipY)).Children(func() {
			if header != nil {
				header()
			}
		})
		if body != nil {
			// The body keeps its height as it opens: this column narrowing is
			// what uncovers it, clipped. It is unmade once the fold is over, so
			// a folded dock shows its header alone.
			ui.Show(func() bool { return shown() > 0 }, func() {
				ui.Column().Style(
					s.NoShrink(true), s.Overflow(s.ClipY),
					s.Height(func() s.Length { return s.Px(shown()) }),
				).Children(body)
			})
		}
		d.edge()
	})
}

// edge is the dock's top edge: a drag of it sets the height, a double click
// folds the dock away.
func (d *State) edge() {
	edge := ui.Box().Key(d.key("edge")).Style(
		s.Position(s.Absolute), s.Left(0), s.Right(0), s.Top(s.Offset(-4)), s.Height(8),
		s.Cursor(s.CursorResizeNS),
	)
	edge.Label(d.Label)
	edge.KeepFocus()
	edge.OnPointer(d.pointer)
}

// pointer handles the edge's pointer: a press starts a drag, a move sets the
// height, and a double click folds the dock.
func (d *State) pointer(ev ui.PointerEvent) {
	if d.CanExpand != nil && !d.CanExpand() {
		d.endDrag()
		return
	}
	switch ev.Kind {
	case ui.PointerPress:
		if ev.Button != 0 {
			return
		}
		if ev.Clicks >= 2 {
			d.fold()
			return
		}
		d.beginDrag(ev.Window.Y)
	case ui.PointerMove:
		d.dragTo(ev.Window.Y)
	case ui.PointerRelease, ui.PointerCancel:
		d.endDrag()
	}
}

// fold puts the body away, as a double click of the edge does.
func (d *State) fold() {
	d.ensure()
	d.dragging = false
	d.folded.Set(true)
	d.Open.Set(false)
}

// beginDrag starts a drag of the edge at a window Y.
func (d *State) beginDrag(windowY float32) {
	d.ensure()
	d.dragFrom = windowY
	h := d.Height.Peek()
	if h <= 0 {
		h = DefaultHeight
	}
	d.dragHeight = clampHeight(h)
	d.dragging = true
}

// dragTo applies a drag of the edge to a window Y: the height follows the edge
// within its limits, and a drag that moves opens a folded dock, since the user
// is reaching into it. A press that does not move leaves the fold alone.
func (d *State) dragTo(windowY float32) {
	if !d.dragging {
		return
	}
	// Dragging up opens the dock: the edge moves with the pointer.
	delta := d.dragFrom - windowY
	d.Height.Set(clampHeight(d.dragHeight + delta))
	if delta != 0 {
		d.Open.Set(true)
		d.folded.Set(false)
	}
}

// endDrag lets go of the edge.
func (d *State) endDrag() { d.dragging = false }

// clampHeight holds a height within the dock's limits.
func clampHeight(h float32) float32 { return min(max(h, MinHeight), MaxHeight) }

// target is where the animation is heading: 1 open, 0 folded.
func target(closed bool) float32 {
	if closed {
		return 0
	}
	return 1
}
