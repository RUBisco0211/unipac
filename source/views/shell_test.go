package views

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/RUBisco0211/unipac/source/backend/core/manager"
	"github.com/RUBisco0211/unipac/source/backend/elevation"
	"github.com/RUBisco0211/unipac/source/backend/tasks"
	"github.com/RUBisco0211/unipac/source/locales"
	"github.com/RUBisco0211/unipac/source/views/dock"
	"github.com/RUBisco0211/unipac/source/views/flight"
	"github.com/RUBisco0211/unipac/source/views/internal/testui"
	"github.com/RUBisco0211/unipac/source/views/inventory"
	"github.com/RUBisco0211/unipac/source/views/kit"
	"github.com/RUBisco0211/unipac/source/views/list"
	"github.com/RUBisco0211/unipac/source/views/search"
	"github.com/RUBisco0211/unipac/source/views/settings"
	taskspage "github.com/RUBisco0211/unipac/source/views/tasks"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func render(t *testing.T, build func(), w, h float32) *ui.Tester {
	t.Helper()
	return testui.Render(build, w, h)
}

// testWindow is a window over the shared fixtures, wired as New wires one but
// without the service a native window needs: the pages read the inventory, the
// task list and the settings page, and every action is a callback a test does
// not exercise.
func testWindow(t *testing.T) *UI {
	t.Helper()
	data := testui.Data()
	u := &UI{
		data:            data,
		inv:             data.Bind(),
		page:            ui.NewSignal(PagePackages),
		history:         ui.NewSignalFunc([]Page{PagePackages}, samePages),
		cursor:          ui.NewSignal(0),
		backDisabled:    ui.NewSignal(true),
		forwardDisabled: ui.NewSignal(true),
		sideWidth:       ui.NewSignal[float32](kit.SidebarDefault),
		quitOpen:        ui.NewSignal(false),
		elevationGate:   make(chan struct{}, 1),
		elevOpen:        ui.NewSignal(false),
		elevReq:         ui.NewSignal(elevation.Request{}),
		elevBiometrics:  ui.NewSignal(false),
		elevRemember:    ui.NewSignal(true),
		toasts:          ui.NewSignal(0),
	}
	u.installed = &list.View{Data: data, AllowRemove: true}
	u.outdated = &list.View{Data: data, OutdatedOnly: true}
	u.search = &search.View{Data: data}
	u.tasks = &taskspage.View{Data: data, Console: dock.State{Label: locales.TasksResizePanel()}}
	u.tasks.Apply(testui.Tasks())
	u.settings = settings.New(wiredService{background: kit.DefaultWash}, data)
	u.wash = u.settings.BackgroundSig()
	return u
}

func uiWithRunningTasks(t *testing.T) *UI {
	t.Helper()
	u := testWindow(t)
	list := testui.Tasks()
	// Two running tasks, one queued and one failed: the badges count running
	// tasks only.
	list[1].State = tasks.StateRunning
	list = append(list, tasks.Snapshot{
		ID: "4", Kind: tasks.KindInstall, State: tasks.StateRunning,
		ManagerName: "Cargo", Package: "ripgrep", StartedAt: time.Now(),
	})
	u.tasks.Apply(list)
	return u
}

func exactText(tt *ui.Tester, want string) bool {
	for _, text := range tt.Texts() {
		if text == want {
			return true
		}
	}
	return false
}

func TestSidebarBadgesCountOutdatedAndRunning(t *testing.T) {
	u := uiWithRunningTasks(t)
	tt := render(t, func() { u.sidebar(kit.DefaultWash) }, 260, 520)

	// One outdated package in the fixture (typescript), and three running
	// tasks (the fixture's plus the one made running and the one added).
	if !exactText(tt, "1") {
		t.Errorf("outdated badge missing: %v", tt.Texts())
	}
	if !exactText(tt, "3") {
		t.Errorf("running task badge missing: %v", tt.Texts())
	}
	testui.Settle(t, tt)
}

func TestTasksButtonShowsBadgeAndNavigates(t *testing.T) {
	u := uiWithRunningTasks(t)
	tt := render(t, func() {
		ui.Row().Style(s.Gap(8)).Children(func() { u.headerActions(kit.DefaultWash) })
	}, 700, 48)

	if !exactText(tt, "3") {
		t.Errorf("header badge missing: %v", tt.Texts())
	}
	if u.tasksButton.Bounds().W <= 0 {
		t.Fatal("the tasks button was not laid out")
	}
	if err := tt.Click(locales.NavTasks()); err != nil {
		t.Fatalf("click: %v", err)
	}
	tt.Frame()
	if u.page.Peek() != PageTasks {
		t.Fatalf("page = %v, want tasks", u.page.Peek())
	}
}

func TestFlightMovesToTasksButton(t *testing.T) {
	u := &UI{}
	tt := ui.NewTester(func() {
		root := ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill))
		root.Children(func() { u.jobFlight.Draw(root) })
	}, 800, 560)
	tt.Frame()

	u.jobFlight.ToTasks(flight.Origin{X: 100, Y: 300}, ui.Rect{X: 700, Y: 20, W: 28, H: 28})
	if !u.jobFlight.Active() {
		t.Fatal("the flight did not start")
	}
	tt.Frame()

	start, ok := tt.Find(locales.TasksFlight())
	if !ok {
		t.Fatalf("flight icon missing: %v", tt.Texts())
	}
	tt.Advance(250 * time.Millisecond)
	tt.Frame()
	mid, ok := tt.Find(locales.TasksFlight())
	if !ok {
		t.Fatalf("flight icon missing halfway: %v", tt.Texts())
	}
	if mid.X <= start.X || mid.Y >= start.Y {
		t.Fatalf("flight did not travel toward the tasks button: start %+v, mid %+v", start, mid)
	}

	// The flight is a 300 ms signal; it must be gone soon after, not parked on
	// the button.
	tt.Advance(200 * time.Millisecond)
	tt.Frame()
	if u.jobFlight.Active() {
		t.Fatal("the flight still runs after its short duration")
	}
	if tt.HasText(locales.TasksFlight()) {
		t.Errorf("the flight icon stayed after arriving: %v", tt.Texts())
	}
}

// The badges are derived state: a refresh or a task change shows on the next
// frame without the window being asked for one.
func TestSidebarBadgesFollowState(t *testing.T) {
	u := uiWithRunningTasks(t)
	tt := render(t, func() { u.sidebar(kit.DefaultWash) }, 260, 520)

	if !exactText(tt, "1") || !exactText(tt, "3") {
		t.Fatalf("initial badges missing: %v", tt.Texts())
	}

	// The outdated package became current; the running badge stays where it was.
	rows := slices.Clone(u.data.Rows)
	for i := range rows {
		rows[i].Outdated = false
	}
	if again := u.data.FinishRefresh(rows, nil, nil); again {
		t.Fatal("a scan nobody asked for was queued")
	}
	tt.Frame()
	if exactText(tt, "1") {
		t.Errorf("outdated badge survived a refresh: %v", tt.Texts())
	}
	if !exactText(tt, "3") {
		t.Errorf("running task badge disappeared: %v", tt.Texts())
	}

	// All but one task finished, and the badge counts what is left.
	u.tasks.Apply(testui.Tasks())
	tt.Frame()
	if !exactText(tt, "1") {
		t.Errorf("running task badge did not decrease: %v", tt.Texts())
	}
	testui.Settle(t, tt)
}

// Notifications fire for a task that just finished, not for history loaded
// from the store and not for cancellations.
func TestFinishedTasksOnlyTransitions(t *testing.T) {
	previous := map[string]tasks.State{
		"old":       tasks.StateSucceeded,
		"running":   tasks.StateRunning,
		"queued":    tasks.StateQueued,
		"cancelled": tasks.StateCancelled,
	}
	list := []tasks.Snapshot{
		{ID: "old", State: tasks.StateSucceeded},
		{ID: "running", State: tasks.StateFailed},
		{ID: "queued", State: tasks.StateSucceeded},
		{ID: "cancelled", State: tasks.StateCancelled},
		{ID: "new", State: tasks.StateSucceeded},
		{ID: "live", State: tasks.StateRunning},
	}
	got := finishedTasks(previous, list)
	if len(got) != 3 {
		t.Fatalf("finished = %+v, want the transitioned and new tasks", got)
	}
	ids := map[string]bool{}
	for _, task := range got {
		ids[task.ID] = true
	}
	for _, id := range []string{"running", "queued", "new"} {
		if !ids[id] {
			t.Errorf("missing %q in %+v", id, got)
		}
	}
}

func TestSidebarSwitchesPage(t *testing.T) {
	u := testWindow(t)
	tt := render(t, func() { u.sidebar(kit.DefaultWash) }, 240, 400)

	if u.page.Peek() != PagePackages {
		t.Fatalf("initial page = %v, want packages", u.page.Peek())
	}
	if err := tt.Click(locales.NavOutdated()); err != nil {
		t.Fatalf("click: %v", err)
	}
	tt.Frame()
	if u.page.Peek() != PageOutdated {
		t.Fatalf("page after click = %v, want outdated", u.page.Peek())
	}
}

// The card's header names the page, and its arrows replay the visits: back is
// disabled at the start of the history and forward at its end.
func TestHeaderNamesThePageAndReplaysHistory(t *testing.T) {
	u := testWindow(t)
	tt := render(t, func() {
		ui.Row().Style(s.Gap(8)).Children(func() {
			u.historyButtons(kit.DefaultWash)
			ui.Text(u.title)
			u.headerActions(kit.DefaultWash)
		})
	}, 700, 48)

	if !tt.HasText(locales.NavPackages()) || !tt.HasText(locales.NavTasks()) {
		t.Fatalf("the header lost its parts: %v", tt.Texts())
	}
	if !u.backDisabled.Peek() || !u.forwardDisabled.Peek() {
		t.Fatal("the arrows started enabled in a fresh history")
	}
	// A disabled arrow takes no click, so a fresh history stays put.
	if err := tt.Click(locales.NavBack()); err != nil {
		t.Fatalf("click: %v", err)
	}
	if u.page.Peek() != PagePackages {
		t.Fatalf("back moved to %v with nothing behind it", u.page.Peek())
	}

	u.navigate(PageOutdated)
	u.navigate(PageSearch)
	tt.Frame()
	if !tt.HasText(locales.NavSearch()) {
		t.Errorf("the header did not follow the page: %v", tt.Texts())
	}
	if u.backDisabled.Peek() || !u.forwardDisabled.Peek() {
		t.Error("the arrows do not match a history of three pages at its end")
	}
	if err := tt.Click(locales.NavBack()); err != nil {
		t.Fatalf("click: %v", err)
	}
	tt.Frame()
	if u.page.Peek() != PageOutdated {
		t.Fatalf("back showed page %v, want outdated", u.page.Peek())
	}
	if u.forwardDisabled.Peek() {
		t.Error("forward is disabled with a page ahead of it")
	}
	if err := tt.Click(locales.NavForward()); err != nil {
		t.Fatalf("click: %v", err)
	}
	tt.Frame()
	if u.page.Peek() != PageSearch {
		t.Fatalf("forward showed page %v, want search", u.page.Peek())
	}
}

// ink counts the pixels of r that differ from the window's background, which is
// how a test sees what a page drew. It captures the frame once: rendering it for
// each pixel would paint the window thousands of times.
func ink(tt *ui.Tester, r ui.Rect) int {
	img := tt.Image()
	corner := img.At(1, 1)
	n := 0
	for y := int(r.Y); y < int(r.Y+r.H); y++ {
		for x := int(r.X); x < int(r.X+r.W); x++ {
			if img.At(x, y) != corner {
				n++
			}
		}
	}
	return n
}

func TestPageSwitchFadesTheArrivingPage(t *testing.T) {
	u := testWindow(t)
	tt := render(t, func() { u.content(kit.DefaultWash) }, 900, 500)
	tt.Frame()
	gone, ok := tt.Find("ripgrep")
	if !ok {
		t.Fatalf("the installed page is missing: %v", tt.Texts())
	}
	if ink(tt, gone) == 0 {
		t.Fatal("the installed page draws nothing where its row is")
	}

	// The outdated page drops the current package. It takes the content area
	// while it fades in from just below; the page it replaces is gone at once,
	// so nothing of it is left to draw at a wrong width.
	u.page.Set(PageOutdated)
	tt.Frame()
	if !tt.HasText("typescript") {
		t.Errorf("the arriving page is missing: %v", tt.Texts())
	}
	// The page that left is unmounted at once, so none of its own text is left
	// to draw at a wrong width.
	if tt.HasText("ripgrep") {
		t.Errorf("the page that left is still in the tree: %v", tt.Texts())
	}
	start, ok := tt.Find("typescript")
	if !ok {
		t.Fatal("the arriving row was not laid out")
	}

	// Halfway the transition still runs, and the page sits where the entry put
	// it rather than at its final place.
	tt.Advance(100 * time.Millisecond)
	mid, ok := tt.Find("typescript")
	if !ok {
		t.Fatal("the arriving row vanished midway")
	}

	tt.Advance(200 * time.Millisecond)
	end, ok := tt.Find("typescript")
	if !ok {
		t.Fatal("the arriving row vanished")
	}
	if mid.Y > start.Y || end.Y > mid.Y {
		t.Errorf("the page did not rise into place: start %v, halfway %v, end %v", start.Y, mid.Y, end.Y)
	}
	if rise := start.Y - end.Y; rise < 6 {
		t.Errorf("the page started %v DIPs below its place, want the 8 of the entry", rise)
	}
	// The entry moves the page vertically only. A layout that is interpolated
	// instead repeats the table's first-frame width, which reads as the page
	// flashing narrow, so the arriving row may not move sideways either.
	if mid.X != start.X || end.X != start.X {
		t.Errorf("the arriving row moved sideways: start %.0f, halfway %.0f, end %.0f",
			start.X, mid.X, end.X)
	}
	testui.Settle(t, tt)
}

// A failed action says what failed and on what, not the command's output: the
// output is the task's console, and the toast points at the task.
func TestFailureToastNamesTheOperationAndItsTask(t *testing.T) {
	got := failureToast("update", []manager.Package{{Manager: "npm", Name: "bun"}}, "28")
	if want := locales.ToastUpdateFailed("bun"); got.Title != want {
		t.Errorf("title = %q, want %q", got.Title, want)
	}
	if got.Tone != inventory.ToneError {
		t.Errorf("tone = %q, want an error toast", got.Tone)
	}
	if got.TaskID != "28" {
		t.Errorf("task = %q, want the task the action created", got.TaskID)
	}
}

// A batch counts its packages instead of naming one of them.
func TestFailureToastCountsABatch(t *testing.T) {
	pkgs := []manager.Package{{Name: "a"}, {Name: "b"}, {Name: "c"}}
	got := failureToast("remove", pkgs, "")
	if want := locales.ToastUninstallFailed(locales.ToastSeveralPackages("3")); got.Title != want {
		t.Errorf("title = %q, want %q", got.Title, want)
	}
	if got.TaskID != "" {
		t.Errorf("task = %q, want none", got.TaskID)
	}
}

// The task an action created is the newest one its packages have; another
// manager's package of the same name is not it.
func TestNewestTaskFindsTheTaskJustRun(t *testing.T) {
	list := []tasks.Snapshot{
		{ID: "9", ManagerID: "brew", Package: "bun"},
		{ID: "27", ManagerID: "npm", Package: "bun"},
		{ID: "28", ManagerID: "npm", Package: "bun"},
	}
	if got := newestTask(list, []manager.Package{{Manager: "npm", Name: "bun"}}); got != "28" {
		t.Fatalf("task = %q, want 28", got)
	}
	if got := newestTask(list, []manager.Package{{Manager: "cargo", Name: "bun"}}); got != "" {
		t.Fatalf("task = %q, want none", got)
	}

	sameName := []tasks.Snapshot{
		{ID: "31", ManagerID: "mas", PackageID: "111", Package: "Notes"},
		{ID: "32", ManagerID: "mas", PackageID: "222", Package: "Notes"},
	}
	if got := newestTask(sameName, []manager.Package{{Manager: "mas", ID: "111", Name: "Notes"}}); got != "31" {
		t.Fatalf("same-name mas task 111 = %q, want 31", got)
	}
	if got := newestTask(sameName, []manager.Package{{Manager: "mas", ID: "222", Name: "Notes"}}); got != "32" {
		t.Fatalf("same-name mas task 222 = %q, want 32", got)
	}
}

// stubService answers the two calls opening a task makes; the embedded
// interface stands in for the rest.
type stubService struct {
	inventory.Service
	list []tasks.Snapshot
}

func (s stubService) ListTasks() []tasks.Snapshot    { return s.list }
func (s stubService) TaskOutput(string) tasks.Output { return tasks.Output{} }

// The toast about a task carries the action that opens it, and the action lands
// on the tasks page with that task selected.
func TestToastActionOpensItsTask(t *testing.T) {
	u := testWindow(t)
	u.svc = stubService{list: []tasks.Snapshot{{
		ID: "28", Kind: tasks.KindUpdate, State: tasks.StateFailed,
		ManagerID: "npm", ManagerName: "NPM", Package: "bun",
	}}}
	toast := u.toastFor(inventory.Toast{Title: "bun failed", Tone: inventory.ToneError, TaskID: "28"})
	if toast.Action != locales.ToastShowTask() || toast.OnAction == nil {
		t.Fatalf("toast = %+v, want the action that shows the task", toast)
	}

	toast.OnAction()
	if u.page.Peek() != PageTasks {
		t.Errorf("page = %v, want tasks", u.page.Peek())
	}
	if task, ok := u.tasks.Selected(); !ok || task.ID != "28" {
		t.Errorf("selected = %+v, want task 28", task)
	}
}

// A toast with no task shows no action.
func TestToastWithoutTaskHasNoAction(t *testing.T) {
	u := testWindow(t)
	if toast := u.toastFor(inventory.Toast{Title: "Updated"}); toast.Action != "" || toast.OnAction != nil {
		t.Fatalf("toast = %+v, want no action", toast)
	}
}

// A notification says what the toast says, and where the task was, never the
// command's output: the console is the task's, and clicking opens it.
func TestNotificationTextMatchesTheToast(t *testing.T) {
	failed := tasks.Snapshot{
		ID: "28", Kind: tasks.KindUpdate, State: tasks.StateFailed,
		ManagerName: "NPM", Package: "bun", Message: "npm warn ERESOLVE\nnpm error EUNSUPPORTEDPROTOCOL",
	}
	title, body := notificationText(failed)
	if want := locales.ToastUpdateFailed("bun"); title != want {
		t.Errorf("title = %q, want the toast's %q", title, want)
	}
	if body != "bun · NPM" {
		t.Errorf("body = %q, want the package and its manager only", body)
	}

	succeeded := tasks.Snapshot{ID: "29", Kind: tasks.KindInstall, State: tasks.StateSucceeded, Package: "mole"}
	if title, body := notificationText(succeeded); title != locales.ToastInstalled() || body != "mole" {
		t.Errorf("notification = %q / %q, want %q / mole", title, body, locales.ToastInstalled())
	}
}

// The success toast and the notification word an outcome the same way, from the
// task kind the operation records.
func TestOutcomeLabelsFollowTheTaskKind(t *testing.T) {
	for op, want := range map[string]tasks.Kind{
		"install": tasks.KindInstall,
		"update":  tasks.KindUpdate,
		"remove":  tasks.KindUninstall,
	} {
		if got := taskKind(op); got != want {
			t.Errorf("taskKind(%q) = %q, want %q", op, got, want)
		}
	}
	if got := successLabel(tasks.KindInstall); got != locales.ToastInstalled() {
		t.Errorf("install success = %q", got)
	}
	if got := failureLabel(tasks.KindUninstall, "mole"); got != locales.ToastUninstallFailed("mole") {
		t.Errorf("uninstall failure = %q", got)
	}
}

// quitService stands in for the app: it reports the pending tasks the dialog is
// about and remembers being asked to stop them.
type quitService struct {
	inventory.Service
	pending int
	stopped bool
}

func (s *quitService) UnfinishedTasks() int           { return s.pending }
func (s *quitService) StopTasks()                     { s.stopped = true }
func (s *quitService) ListTasks() []tasks.Snapshot    { return nil }
func (s *quitService) TaskOutput(string) tasks.Output { return tasks.Output{} }

// uiWithQuitPrompt is a window showing the quit dialog for two tasks.
func uiWithQuitPrompt(t *testing.T) (*UI, *quitService, *ui.Tester) {
	t.Helper()
	svc := &quitService{pending: 2}
	u := testWindow(t)
	u.svc = svc
	quits := 0
	u.quitApp = func() { quits++ }
	u.quitPending = 2
	u.quitOpen.Set(true)

	tt := render(t, func() { u.content(kit.DefaultWash) }, 900, 520)
	tt.Frame()
	return u, svc, tt
}

// The window asks in its own dialog, and keeping running closes it with the
// tasks untouched.
func TestQuitDialogKeepsRunning(t *testing.T) {
	u, svc, tt := uiWithQuitPrompt(t)
	if !tt.HasText(locales.TasksQuitTitle()) {
		t.Fatalf("the question is missing: %v", tt.Texts())
	}
	if err := tt.Click(locales.TasksQuitCancel()); err != nil {
		t.Fatalf("click: %v", err)
	}
	tt.Frame()
	if u.quitOpen.Peek() {
		t.Error("the dialog stayed open")
	}
	if svc.stopped || u.quitAccepted.Load() {
		t.Error("keeping running stopped the tasks")
	}
}

// The confirm is a danger button: one click stops the tasks and leaves.
func TestQuitConfirmStopsTheTasksAndLeaves(t *testing.T) {
	u, svc, tt := uiWithQuitPrompt(t)
	if err := tt.Click(locales.TasksQuitConfirm()); err != nil {
		t.Fatalf("click: %v", err)
	}
	tt.Frame()
	if !svc.stopped {
		t.Error("the confirm did not stop the tasks")
	}
	if !u.quitAccepted.Load() {
		t.Error("the confirm did not accept the quit")
	}
	if u.quitOpen.Peek() {
		t.Error("the dialog stayed open after the confirm")
	}
}

// wiredService answers the calls building the window makes.
type wiredService struct {
	inventory.Service
	background string
}

func (wiredService) ListManagers() []manager.Info                  { return nil }
func (wiredService) ManagerOverrides() map[string]manager.Settings { return nil }
func (wiredService) GetCachedPackages() ([]manager.Package, error) { return nil, nil }
func (wiredService) ListTasks() []tasks.Snapshot                   { return nil }
func (wiredService) AutoScanOnLaunch() bool                        { return false }
func (wiredService) LogLevel() string                              { return "" }
func (wiredService) LogLevels() []string                           { return nil }
func (wiredService) Language() string                              { return "" }
func (wiredService) Languages() []string                           { return nil }
func (wiredService) Theme() string                                 { return "" }
func (s wiredService) Background() string                          { return s.background }
func (wiredService) Backgrounds() []string                         { return []string{kit.DefaultWash, "mist"} }
func (wiredService) SetBackground(string) error                    { return nil }
func (wiredService) Proxy() string                                 { return "" }
func (wiredService) SetProxy(string) error                         { return nil }
func (wiredService) SystemProxy() string                           { return "" }
func (wiredService) NotificationsEnabled() bool                    { return true }
func (wiredService) Notifications(tasks.Kind, bool) bool           { return true }
func (wiredService) NotificationKinds() []tasks.Kind {
	return []tasks.Kind{tasks.KindInstall, tasks.KindUpdate, tasks.KindUninstall}
}
func (wiredService) NotifyUpdates() bool    { return true }
func (wiredService) About() inventory.About { return inventory.About{} }

// The updater's own state: a fake that cannot update keeps the About rows to the
// ones a build without updates shows.
func (wiredService) UpdatesEnabled() bool               { return true }
func (wiredService) AutoCheckUpdates() bool             { return true }
func (wiredService) AutoDownloadUpdates() bool          { return false }
func (wiredService) SetAutoCheckUpdates(bool)           {}
func (wiredService) SetAutoDownloadUpdates(bool)        {}
func (wiredService) CheckForUpdates()                   {}
func (wiredService) SetUpdateListener(func(bool, bool)) {}

// The search page's version picker is the shell's to answer. A page that lost
// the wiring would quietly install the newest version instead of asking, which
// looks like a working button.
func TestSearchPageAsksTheShellForVersions(t *testing.T) {
	u := New(wiredService{})
	if u.search.OnVersions == nil {
		t.Error("the search page cannot ask for a package's versions")
	}
	if u.search.OnInstallVersion == nil {
		t.Error("the search page cannot install a chosen version")
	}
}

// The notification switch is what decides whether a finished task is announced,
// and a window whose settings page has not been built still announces.
func TestNotificationsFollowEachSwitch(t *testing.T) {
	u := &UI{data: testui.Data()}
	if !u.notificationsOn(tasks.KindInstall, true) {
		t.Error("a window without a settings page does not announce")
	}
	// Update failures turned off in Settings, everything else left on.
	u.settings = settings.New(quietService{wiredService{background: kit.DefaultWash}, tasks.KindUpdate}, testui.Data())
	if u.notificationsOn(tasks.KindUpdate, false) {
		t.Error("the switch did not stop that operation's failures")
	}
	if !u.notificationsOn(tasks.KindUpdate, true) {
		t.Error("the switch stopped the same operation's successes")
	}
	if !u.notificationsOn(tasks.KindInstall, false) || !u.notificationsOn(tasks.KindUninstall, true) {
		t.Error("one switched-off outcome silenced another")
	}
}

// quietService reports every operation as announced but one outcome of one.
type quietService struct {
	wiredService
	quiet tasks.Kind
}

func (s quietService) Notifications(kind tasks.Kind, succeeded bool) bool {
	return kind != s.quiet || succeeded
}

// Settings are a window of their own, not a page: the sidebar entry opens it and
// the page the window behind is showing does not change.
func TestSidebarSettingsOpensTheWindow(t *testing.T) {
	u := testWindow(t)
	opened := 0
	u.openSettings = func() { opened++ }
	tt := render(t, func() { u.sidebarFooter(kit.DefaultWash) }, 260, 200)

	if _, ok := tt.Find(locales.NavSettings()); !ok {
		t.Fatalf("the settings entry is missing: %v", tt.Texts())
	}
	if err := tt.Click(locales.NavSettings()); err != nil {
		t.Fatalf("click: %v", err)
	}
	tt.Frame()
	if opened != 1 {
		t.Fatalf("opened %d times, want 1", opened)
	}
	if u.page.Peek() != PagePackages {
		t.Errorf("the settings entry moved the window to page %v", u.page.Peek())
	}
}

// Cmd+, opens it too, which is where a user looks for settings after the first
// time. It works with nothing focused and from a nested content tree, which is
// what the shell builds: a shortcut scoped to one column would stay silent
// until something in it took the focus.
func TestSettingsShortcutOpensTheWindow(t *testing.T) {
	u := testWindow(t)
	opened := 0
	u.openSettings = func() { opened++ }
	tt := render(t, func() { u.content(kit.DefaultWash) }, 900, 520)

	tt.Key(ui.Cmd, ui.KeyComma)
	tt.Frame()
	if opened != 1 {
		t.Fatalf("the shortcut opened the window %d times, want 1", opened)
	}
}

// Cmd+J folds the tasks page's console dock away and opens it again, from
// anywhere in the window.
func TestConsoleShortcutTogglesTheDock(t *testing.T) {
	u := testWindow(t)
	u.page.Set(PageTasks)
	tt := render(t, func() { u.content(kit.DefaultWash) }, 900, 520)
	tt.Frame()
	// The dock starts folded while no task is chosen, so open it first: the
	// shortcut is what puts it away.
	u.tasks.Console.Expand()
	tt.Frame()

	tt.Key(ui.Cmd, ui.KeyJ)
	tt.Frame()
	if !u.tasks.Console.Closed() {
		t.Fatal("the shortcut did not fold the console")
	}
	tt.Key(ui.Cmd, ui.KeyJ)
	tt.Frame()
	if u.tasks.Console.Closed() {
		t.Error("the shortcut did not open the console again")
	}
}

// Writes that arrive while one is running queue behind it and run in the order
// they were made: nothing is dropped, and no control is disabled while a write
// runs — disabling the page on every change is what made it flash.
//
// There is no window here, so a write's answer runs on the save goroutine
// rather than the UI thread. That is why nothing below reads the page's fields:
// the service's calls are the whole observable.
func TestQueuedSettingsWritesRunInTheOrderTheyWereMade(t *testing.T) {
	svc := &recordingService{wiredService: wiredService{background: kit.DefaultWash}, calls: make(chan string, 8)}
	u := New(svc)
	if u.win != nil {
		t.Fatal("New built a shell outside Run")
	}

	landed := make(chan struct{}, 4)
	u.saved = func() { landed <- struct{}{} }

	// A write is in flight; two more arrive while it runs.
	u.saving = true
	u.SetNotifications(tasks.KindInstall, true, true)
	u.SetNotifications(tasks.KindUpdate, true, true)
	select {
	case got := <-svc.calls:
		t.Fatalf("a queued write ran early: %q", got)
	case <-time.After(20 * time.Millisecond):
	}

	// It lands; the queue runs one at a time, in the order the writes were made.
	u.saving = false
	u.runPendingSaves()
	for _, want := range []string{"install", "update"} {
		select {
		case got := <-svc.calls:
			if got != want {
				t.Fatalf("queued writes ran as %q, want %q", got, want)
			}
		case <-time.After(time.Second):
			t.Fatalf("the queued write %q never ran", want)
		}
	}
	select {
	case got := <-svc.calls:
		t.Fatalf("an extra write ran: %q", got)
	case <-time.After(50 * time.Millisecond):
	}
	// Both writes have published by the time their goroutines are done; wait
	// for them, so that neither runs into the next test.
	for range 2 {
		select {
		case <-landed:
		case <-time.After(time.Second):
			t.Fatal("a write never landed")
		}
	}
}

// recordingService records the writes it is asked for, one signal per call, so
// the test can read them in order.
type recordingService struct {
	wiredService
	calls chan string
}

func (s *recordingService) SetNotifications(kind tasks.Kind, succeeded, on bool) error {
	s.calls <- string(kind)
	return nil
}

// An elevation request prefers Touch ID when a password is already saved in
// Keychain; otherwise it restores the main window, shows the in-app notice
// dialog with an option to save for Touch ID, and hands off to the OS prompt.
func TestElevationDialogApproveAndCancel(t *testing.T) {
	u := testWindow(t)
	var (
		promptedMsg string
		saved       string
		restored    int
		biometrics  int
	)
	u.restoreWindow = func() { restored++ }
	u.biometricsAvailable = func() bool { return true }
	u.authenticateBiometrics = func(_ context.Context, _ string) error {
		biometrics++
		return nil
	}
	u.hasSavedPassword = func() bool { return saved != "" }
	u.loadSavedPassword = func() (string, error) { return saved, nil }
	u.savePassword = func(p string) error { saved = p; return nil }
	u.promptPassword = func(_ context.Context, _ string, message string) (string, error) {
		promptedMsg = message
		return "s3cr3t", nil
	}

	dispatchCh := make(chan func(), 4)
	dispatch := func(fn func()) { dispatchCh <- fn }

	tt := render(t, func() { u.elevationDialog(kit.Palette{}) }, 800, 600)

	type outcome struct {
		secret string
		err    error
	}
	resCh := make(chan outcome, 1)

	// 1. First-time approve: restores window, shows dialog with Touch ID checkbox,
	// prompts for password, and saves it to Keychain.
	go func() {
		secret, err := u.handleElevation(dispatch, context.Background(), elevation.Request{
			Action:  string(tasks.KindInstall),
			Package: "docker",
			Manager: "Homebrew",
			Attempt: 1,
		})
		resCh <- outcome{secret, err}
	}()

	(<-dispatchCh)()
	tt.Frame()
	if restored != 1 {
		t.Fatalf("restoreWindow called %d times, want 1", restored)
	}
	if !tt.HasText(locales.ElevationTitle()) || !tt.HasText(locales.ElevationRememberTouchID()) {
		t.Fatalf("elevation dialog missing title or Touch ID checkbox: %v", tt.Texts())
	}
	if err := tt.Click(locales.ElevationConfirm()); err != nil {
		t.Fatalf("click confirm: %v", err)
	}
	tt.Frame()

	got := <-resCh
	if got.err != nil || got.secret != "s3cr3t" {
		t.Fatalf("approve outcome = %+v, want secret s3cr3t", got)
	}
	if saved != "s3cr3t" {
		t.Fatalf("saved password = %q, want s3cr3t", saved)
	}
	if !strings.Contains(promptedMsg, "docker") || !strings.Contains(promptedMsg, "Homebrew") {
		t.Errorf("system prompt = %q, want package and manager names", promptedMsg)
	}

	// 2. Subsequent command with saved password (Attempt=1) still shows the
	// in-app confirmation dialog first, then unlocks via Touch ID without
	// opening the OS password prompt.
	prompted := false
	u.promptPassword = func(_ context.Context, _, _ string) (string, error) {
		prompted = true
		return "should-not-run", nil
	}
	go func() {
		secret, err := u.handleElevation(dispatch, context.Background(), elevation.Request{
			Action:  string(tasks.KindInstall),
			Package: "docker",
			Manager: "Homebrew",
			Attempt: 1,
		})
		resCh <- outcome{secret, err}
	}()

	(<-dispatchCh)()
	tt.Frame()
	if !tt.HasText(locales.ElevationTitle()) {
		t.Fatalf("elevation dialog did not appear before Touch ID: %v", tt.Texts())
	}
	if tt.HasText(locales.ElevationRememberTouchID()) {
		t.Fatalf("remember checkbox should be hidden when password is already saved: %v", tt.Texts())
	}
	if err := tt.Click(locales.ElevationConfirm()); err != nil {
		t.Fatalf("click confirm for biometric elevation: %v", err)
	}
	tt.Frame()

	got = <-resCh
	if got.err != nil || got.secret != "s3cr3t" {
		t.Fatalf("biometric elevation = %+v, want secret s3cr3t", got)
	}
	if biometrics != 1 || prompted {
		t.Fatalf("biometrics=%d prompted=%v, want 1 and false", biometrics, prompted)
	}

	// 2b. Biometric fallback (non-cancel error, e.g. user clicks "Use Password")
	// falls back to the OS password prompt; explicit ErrCancelled aborts without
	// opening the OS password prompt.
	u.authenticateBiometrics = func(_ context.Context, _ string) error {
		return errors.New("biometric fallback")
	}
	u.promptPassword = func(_ context.Context, _, _ string) (string, error) {
		prompted = true
		return "fallback-pass", nil
	}
	go func() {
		secret, err := u.handleElevation(dispatch, context.Background(), elevation.Request{
			Action:  string(tasks.KindInstall),
			Package: "docker",
			Manager: "Homebrew",
			Attempt: 1,
		})
		resCh <- outcome{secret, err}
	}()
	(<-dispatchCh)()
	tt.Frame()
	if err := tt.Click(locales.ElevationConfirm()); err != nil {
		t.Fatalf("click confirm for biometric fallback: %v", err)
	}
	tt.Frame()
	got = <-resCh
	if got.err != nil || got.secret != "fallback-pass" || !prompted {
		t.Fatalf("biometric fallback = %+v prompted=%v, want fallback-pass and true", got, prompted)
	}

	prompted = false
	u.authenticateBiometrics = func(_ context.Context, _ string) error {
		return elevation.ErrCancelled
	}
	go func() {
		secret, err := u.handleElevation(dispatch, context.Background(), elevation.Request{
			Action:  string(tasks.KindInstall),
			Package: "docker",
			Manager: "Homebrew",
			Attempt: 1,
		})
		resCh <- outcome{secret, err}
	}()
	(<-dispatchCh)()
	tt.Frame()
	if err := tt.Click(locales.ElevationConfirm()); err != nil {
		t.Fatalf("click confirm for biometric cancel: %v", err)
	}
	tt.Frame()
	got = <-resCh
	if !errors.Is(got.err, elevation.ErrCancelled) || prompted {
		t.Fatalf("biometric cancel = %+v prompted=%v, want ErrCancelled and false", got, prompted)
	}
	u.authenticateBiometrics = func(_ context.Context, _ string) error {
		biometrics++
		return nil
	}

	// 3. A second prompt in the same command (Attempt=2) falls back to the
	// dialog without deleting the saved Keychain password; cancelling leaves
	// the saved password intact and skips the OS password prompt.
	go func() {
		secret, err := u.handleElevation(dispatch, context.Background(), elevation.Request{
			Action:  string(tasks.KindUpdate),
			Package: "docker",
			Manager: "Homebrew",
			Attempt: 2,
		})
		resCh <- outcome{secret, err}
	}()

	(<-dispatchCh)()
	tt.Frame()
	if saved != "s3cr3t" {
		t.Fatalf("saved password was unexpectedly cleared before replacement: %q", saved)
	}
	if err := tt.Click(locales.CommonCancel()); err != nil {
		t.Fatalf("click cancel: %v", err)
	}
	tt.Frame()

	got = <-resCh
	if !errors.Is(got.err, elevation.ErrCancelled) {
		t.Fatalf("cancel err = %v, want ErrElevationCancelled", got.err)
	}
	if prompted {
		t.Fatal("system password prompt ran after user cancelled the dialog")
	}

	// 4. A delayed close from a cancelled request A must not cancel request B.
	saved = ""
	u.promptPassword = func(_ context.Context, _, _ string) (string, error) {
		return "pass-b", nil
	}
	ctxA, cancelA := context.WithCancel(context.Background())
	resA := make(chan outcome, 1)
	go func() {
		s, e := u.handleElevation(dispatch, ctxA, elevation.Request{
			Action:  string(tasks.KindInstall),
			Package: "pkg-a",
			Manager: "Homebrew",
		})
		resA <- outcome{s, e}
	}()
	(<-dispatchCh)() // open A
	tt.Frame()

	cancelA()
	gotA := <-resA
	if !errors.Is(gotA.err, context.Canceled) {
		t.Fatalf("request A err = %v, want context.Canceled", gotA.err)
	}
	closeA := <-dispatchCh // A's delayed close, not yet run on UI thread

	resB := make(chan outcome, 1)
	go func() {
		s, e := u.handleElevation(dispatch, context.Background(), elevation.Request{
			Action:  string(tasks.KindInstall),
			Package: "pkg-b",
			Manager: "Homebrew",
		})
		resB <- outcome{s, e}
	}()
	openB := <-dispatchCh // B acquires gate and queues open

	// Even when A's close runs right before B's open, B must remain live.
	closeA()
	tt.Frame()
	openB()
	tt.Frame()
	if err := tt.Click(locales.ElevationConfirm()); err != nil {
		t.Fatalf("click confirm for B: %v", err)
	}
	tt.Frame()

	gotB := <-resB
	if gotB.err != nil || gotB.secret != "pass-b" {
		t.Fatalf("request B outcome = %+v, want pass-b", gotB)
	}

	testui.Settle(t, tt)
}
