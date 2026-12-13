package flight

import (
	"testing"
	"time"

	"github.com/RUBisco0211/unipac/source/locales"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The icon starts at the control's press point, travels toward the tasks
// button, and is put away when it lands rather than parked on it.
func TestFlightTravelsAndEnds(t *testing.T) {
	f := &Flight{}
	tt := ui.NewTester(func() {
		root := ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill))
		root.Children(func() { f.Draw(root) })
	}, 800, 560)
	tt.Frame()

	f.ToTasks(Origin{X: 100, Y: 300}, ui.Rect{X: 700, Y: 20, W: 28, H: 28})
	tt.Frame()
	if !f.Active() {
		t.Fatal("the flight did not start")
	}
	start, ok := tt.Find(locales.TasksFlight())
	if !ok {
		t.Fatalf("the flight icon is missing: %v", tt.Texts())
	}

	tt.Advance(200 * time.Millisecond)
	tt.Frame()
	mid, ok := tt.Find(locales.TasksFlight())
	if !ok {
		t.Fatalf("the flight icon is missing halfway: %v", tt.Texts())
	}
	if mid.X <= start.X || mid.Y >= start.Y {
		t.Fatalf("the flight did not travel toward the tasks button: start %+v, mid %+v", start, mid)
	}

	tt.Advance(200 * time.Millisecond)
	tt.Frame()
	if f.Active() {
		t.Error("the flight still runs after its short duration")
	}
	if tt.HasText(locales.TasksFlight()) {
		t.Errorf("the flight icon stayed after arriving: %v", tt.Texts())
	}
	if got := tt.Untracked(); len(got) > 0 {
		t.Errorf("signals read once, never followed: %v", got)
	}
	if got := tt.StaticEffects(); len(got) > 0 {
		t.Errorf("effects that read no signal: %v", got)
	}
	if got := tt.OwnedWrites(); len(got) > 0 {
		t.Errorf("signals written from a body: %v", got)
	}
}

// A button with no rectangle yet is not a flight, and neither is a press at
// the window's own corner, which is what a control not yet laid out reports.
func TestFlightNeedsBothEnds(t *testing.T) {
	f := &Flight{}
	f.ToTasks(Origin{X: 10, Y: 10}, ui.Rect{})
	if f.Active() {
		t.Error("a flight started without a target")
	}
	f.ToTasks(Origin{}, ui.Rect{X: 10, Y: 10, W: 20, H: 20})
	if f.Active() {
		t.Error("a flight started from nowhere")
	}
}
