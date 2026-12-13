// Package flight animates the package icon that flies from the control the user
// pressed to the tasks button, so a started task is visibly somewhere.
package flight

import (
	"time"

	"github.com/RUBisco0211/unipac/source/locales"
	"github.com/RUBisco0211/unipac/source/views/uiassets/icons"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Origin is where the user pressed the control that started a task, in window
// coordinates. A package icon flies from there to the tasks button.
type Origin struct {
	X, Y float32
}

// OriginOf is el's centre. It reads the rectangle of the last laid-out frame,
// so call it from a handler, where the element has one.
func OriginOf(el ui.Element) Origin {
	r := el.Bounds()
	return Origin{X: r.X + r.W/2, Y: r.Y + r.H/2}
}

// Flight is the package icon on its way from a task's control to the tasks
// button in the title bar.
//
// Its state is signals, not fields a view rereads: a page starts a flight from
// its handlers, and the icon follows without asking for a rebuild.
type Flight struct {
	// active is whether an icon is in the air.
	active *ui.Signal[bool]
	// gen changes with every flight, so a new one is made at its own start
	// point rather than continuing the previous flight's animation.
	gen  *ui.Signal[int]
	from Origin
	to   Origin
}

// flightDuration is short on purpose: the icon is a signal that the task
// started, not something to watch. A fixed curve, rather than a spring, also
// means it disappears as it lands instead of settling on the button.
const flightDuration = 300 * time.Millisecond

// ensure makes the signals a flight keeps, which a Flight built as a zero value
// leaves out.
func (f *Flight) ensure() {
	if f.active == nil {
		f.active = ui.NewSignal(false)
	}
	if f.gen == nil {
		f.gen = ui.NewSignal(0)
	}
}

// ToTasks starts the flight for a task that just began. target is the tasks
// button's last laid-out rectangle.
func (f *Flight) ToTasks(at Origin, target ui.Rect) {
	r := target
	if r.W <= 0 || r.H <= 0 || (at.X == 0 && at.Y == 0) {
		return
	}
	f.ensure()
	f.from = at
	f.to = Origin{X: r.X + r.W/2, Y: r.Y + r.H/2}
	f.active.Set(true)
	f.gen.Update(func(n int) int { return n + 1 })
}

// Active reports whether an icon is still on its way, which a test needs to
// assert when the flight ends.
func (f *Flight) Active() bool {
	f.ensure()
	return f.active.Peek()
}

// Done puts the icon away, when it lands or its time is up.
func (f *Flight) Done() {
	f.ensure()
	f.active.Set(false)
}

// Draw puts the flying package over the page, as the last child of root. It is
// absolute, so it takes no layout room; the animations it makes move it and ask
// for the frames that carry it.
//
// It runs once, in the window's view body: what comes and goes is bound below.
func (f *Flight) Draw(root ui.Element) {
	f.ensure()
	ui.Show(f.active, func() {
		ui.DynamicOn(func() int { return f.gen.Get() }, func(int) {
			f.fly(root)
		})
	})
}

// iconSize and iconInner are the flying box and the package inside it, in DIPs.
const (
	iconSize  = 28
	iconInner = 16
)

// fly makes one flight's icon and its animations. The dynamic branch is remade
// for each flight, so the icon begins where the user pressed.
func (f *Flight) fly(root ui.Element) {
	// The window's coordinates are the icon's: root is the window's own view.
	b := root.Bounds()
	anim := ui.Animation{Duration: flightDuration, Ease: ui.EaseOut}
	x := ui.NewAnimated(f.from.X-b.X, anim)
	y := ui.NewAnimated(f.from.Y-b.Y, anim)
	x.Set(f.to.X - b.X)
	y.Set(f.to.Y - b.Y)
	// A stall or a disabled animation must not leave the icon behind.
	cancel := ui.Current().After(2*flightDuration, f.Done)
	ui.OnCleanup(cancel)
	ui.Watch(x.Settled, func(settled, _ bool) {
		if settled {
			f.Done()
		}
	})

	half := float32(iconSize) / 2
	box := ui.Box().Key("job-flight").Style(
		s.Position(s.Absolute), s.Width(iconSize), s.Height(iconSize),
		s.Radius(half), s.Background(s.Palette.Accent), s.TextColor(s.Palette.AccentText),
		s.Align(s.Center), s.Justify(s.Center),
		s.Left(func() float32 { return x.Get() - half }),
		s.Top(func() float32 { return y.Get() - half }),
	)
	box.Label(locales.TasksFlight())
	box.Children(func() {
		ui.Icon(icons.Package()).Style(s.Size(iconInner), s.NoShrink(true), s.TextColor(s.Palette.AccentText))
	})
}
