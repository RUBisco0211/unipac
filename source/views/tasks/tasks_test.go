package tasks

import (
	"strings"
	"testing"
	"time"

	"github.com/RUBisco0211/unipac/source/backend/tasks"
	"github.com/RUBisco0211/unipac/source/locales"
	"github.com/RUBisco0211/unipac/source/views/flight"
	"github.com/RUBisco0211/unipac/source/views/internal/testui"
	"github.com/egoist/mygo/ui"
)

// render builds a headless window over the page and settles it: a test ends
// with the three ways a retained view goes wrong checked.
func render(t *testing.T, build func(), w, h float32) *ui.Tester {
	t.Helper()
	tt := testui.Render(build, w, h)
	t.Cleanup(func() { testui.Settle(t, tt) })
	return tt
}

// viewFixture is the page with every task, its console for task 3 loaded and no
// task chosen: a test that clicks a row sees the console at once.
func viewFixture() *View {
	v := &View{Data: testui.Data()}
	v.Apply(testui.Tasks())
	request, _ := v.BeginOutput("3", 2)
	v.FinishOutput("3", request, tasks.Output{
		Lines: []tasks.Line{
			{Text: "\x1b[32m==>\x1b[0m Upgrading typescript"},
			{Text: "==> Pouring typescript"},
		},
		Seq: 2,
	})
	return v
}

// taskView is a task page showing nodes, with the task of id chosen and its
// console open, as a frame would leave it.
func taskView(nodes []tasks.Snapshot, id string) *View {
	v := &View{Data: testui.Data()}
	v.Apply(nodes)
	v.chosen.Set(id)
	v.Console.Expand()
	return v
}

// The tasks page says what each task is: its operation, package, version pair,
// manager and state, with when it began and how long it took.
func TestTaskListSaysWhatItHolds(t *testing.T) {
	start := time.Now().Add(-2 * time.Minute)
	timed := []tasks.Snapshot{{
		ID: "7", Kind: tasks.KindUpdate, State: tasks.StateSucceeded,
		ManagerID: "brew", ManagerName: "Homebrew", Package: "timed",
		Version: "1.0", NewVersion: "1.1", StartedAt: start, FinishedAt: time.Now(),
	}}

	cases := []struct {
		name string
		view *View
		want []string
	}{
		{
			"one row per task, in its state",
			viewFixture(),
			[]string{
				locales.TableOperation(), locales.TablePackage(), locales.TableVersion(),
				locales.TableManager(), locales.TableStatus(),
				locales.TasksKindUpdate(), locales.TasksKindInstall(), locales.TasksKindUninstall(),
				"typescript", "14.1.1", "15.0.0", "→",
				"Homebrew", "NPM", "Pip",
				locales.TasksStatusRunning(), locales.TasksStatusQueued(), locales.TasksStatusFailed(),
			},
		},
		{
			"when it began and how long it took",
			taskView(timed, ""),
			[]string{locales.TableStarted(), clockLabel(start), locales.DurationMinutes(2, 0)},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tt := render(t, tc.view.Build, 1000, 560)
			for _, want := range tc.want {
				if !tt.HasText(want) {
					t.Errorf("missing %q in %v", want, tt.Texts())
				}
			}
		})
	}
}

// The console says what it has for the chosen task: nothing chosen, a queued
// task, a running one with no output yet, a stored console that is loading and
// then loaded, and the retry a cancelled task offers.
func TestTaskConsoleSaysWhatItHolds(t *testing.T) {
	queued := []tasks.Snapshot{{
		ID: "1", Kind: tasks.KindInstall, State: tasks.StateQueued,
		ManagerName: "NPM", Package: "queued", StartedAt: time.Now(),
	}}
	quiet := []tasks.Snapshot{{
		ID: "3", Kind: tasks.KindInstall, State: tasks.StateRunning,
		ManagerName: "NPM", Package: "quiet", StartedAt: time.Now(),
	}}
	stored := []tasks.Snapshot{{
		ID: "5", Kind: tasks.KindInstall, State: tasks.StateSucceeded,
		ManagerID: "npm", ManagerName: "NPM", Package: "stored", StartedAt: time.Now(),
	}}
	cancelled := []tasks.Snapshot{{
		ID: "9", Kind: tasks.KindUpdate, State: tasks.StateCancelled,
		ManagerID: "brew", ManagerName: "Homebrew", Package: "cancelled",
		Version: "1.0", NewVersion: "1.1", StartedAt: time.Now(),
	}}

	// loaded is taskView with the console it would have finished loading.
	loaded := taskView(stored, "5")
	request, _ := loaded.BeginOutput("5", 0)
	loaded.FinishOutput("5", request, tasks.Output{
		Lines: []tasks.Line{{Text: "persisted line"}},
	})

	// quietView is a chosen task whose console has finished loading empty.
	quietView := taskView(quiet, "3")
	request, _ = quietView.BeginOutput("3", 0)
	quietView.FinishOutput("3", request, tasks.Output{})

	queuedView := taskView(queued, "1")

	cases := []struct {
		name string
		view *View
		want []string
	}{
		{
			"nothing chosen",
			&View{Data: testui.Data()},
			// The panel stays, saying how to get a console in it.
			[]string{locales.TasksEmpty(), locales.TasksSelectTask()},
		},
		{"a queued task", queuedView, []string{locales.TasksQueuedHint()}},
		{"a running task with no output", quietView, []string{locales.TasksNoOutput()}},
		{"a stored console loading", taskView(stored, "5"), []string{locales.TasksOutputLoading()}},
		{"a stored console loaded", loaded, []string{"persisted line"}},
		{
			"a cancelled task offers the retry",
			taskView(cancelled, "9"),
			[]string{locales.TasksStatusCancelled(), locales.TasksRetry()},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tt := render(t, tc.view.Build, 1000, 560)
			tt.Advance(300 * time.Millisecond)
			for _, want := range tc.want {
				if !tt.HasText(want) {
					t.Errorf("missing %q in %v", want, tt.Texts())
				}
			}
		})
	}
}

// Clicking a task opens its console in the permanent panel.
func TestTaskClickOpensConsole(t *testing.T) {
	v := viewFixture()
	tt := render(t, v.Build, 1000, 560)

	if tt.HasText("==> Upgrading typescript") {
		t.Fatalf("console shown before a task was chosen: %v", tt.Texts())
	}
	if err := tt.Click("typescript"); err != nil {
		t.Fatalf("click: %v", err)
	}
	tt.Advance(300 * time.Millisecond)

	if got := v.chosen.Peek(); got != "3" {
		t.Fatalf("selected %q, want task 3", got)
	}
	for _, want := range []string{
		"==> Upgrading typescript",
		"==> Pouring typescript",
		// The command is a block to copy, named as it reads in a shell; the
		// executable behind it is not a line of its own.
		"brew upgrade typescript",
		locales.CommonCopyCommand(),
		locales.TasksCancel(),
	} {
		if !tt.HasText(want) {
			t.Errorf("console is missing %q: %v", want, tt.Texts())
		}
	}
	if tt.HasText("/opt/homebrew/bin/brew") {
		t.Errorf("the executable path is still shown: %v", tt.Texts())
	}
}

// A live refresh keeps the old console on screen, reloads when output arrives
// during a fetch, and ignores a completion for a task that is no longer chosen.
func TestTaskOutputRefreshState(t *testing.T) {
	v := &View{}
	request, fetch := v.BeginOutput("3", 1)
	if !fetch {
		t.Fatal("the first console load did not start")
	}
	v.FinishOutput("3", request, tasks.Output{Lines: []tasks.Line{{Text: "first"}}, Seq: 1})

	request, fetch = v.BeginOutput("3", 2)
	if !fetch {
		t.Fatal("a newer sequence did not start a refresh")
	}
	if !v.outputReady || len(v.lines.Peek()) != 1 || v.lines.Peek()[0].Text != "first" {
		t.Fatalf("the displayed console was cleared while refreshing: %+v", v.lines.Peek())
	}

	// Output arrives during the fetch: fold it into the next request.
	if _, fetch = v.BeginOutput("3", 3); fetch {
		t.Fatal("a second fetch started while one was in flight")
	}
	if !v.FinishOutput("3", request, tasks.Output{Lines: []tasks.Line{{Text: "first"}, {Text: "second"}}, Seq: 2}) {
		t.Fatal("newer output did not ask for another reload")
	}
	request, fetch = v.BeginOutput("3", 3)
	if !fetch {
		t.Fatal("the deferred reload did not start")
	}
	v.FinishOutput("3", request, tasks.Output{Lines: []tasks.Line{{Text: "first"}, {Text: "second"}, {Text: "third"}}, Seq: 3})

	// A completion for the previous task must not overwrite the new one.
	stale, _ := v.BeginOutput("3", 4)
	v.BeginOutput("4", 0)
	if v.FinishOutput("3", stale, tasks.Output{Lines: []tasks.Line{{Text: "stale"}}, Seq: 4}) {
		t.Fatal("a stale completion asked for a reload")
	}
	if v.outputFor != "4" {
		t.Fatalf("selected output = %q, want task 4", v.outputFor)
	}
}

// A failed task offers a retry; a retry waits while its package runs.
func TestTaskRetry(t *testing.T) {
	v := viewFixture()
	var got tasks.Snapshot
	v.OnRetry = func(task tasks.Snapshot, _ flight.Origin) { got = task }
	v.chosen.Set("1")
	v.Console.Expand()

	tt := render(t, v.Build, 1000, 560)
	if err := tt.Click(locales.TasksRetry()); err != nil {
		t.Fatalf("click: %v", err)
	}
	tt.Frame()
	if got.ID != "1" || got.Package != "requests" {
		t.Fatalf("retry got %+v", got)
	}

	busy := viewFixture()
	busy.Data.Active = map[string]string{"pip:requests": "remove"}
	busy.chosen.Set("1")
	busy.Console.Expand()
	busy.OnRetry = func(task tasks.Snapshot, _ flight.Origin) { got = task }
	got = tasks.Snapshot{}
	tt = render(t, busy.Build, 1000, 560)
	if err := tt.Click(locales.TasksRetry()); err != nil {
		t.Fatalf("click: %v", err)
	}
	tt.Frame()
	if got.ID != "" {
		t.Fatalf("retry fired while the package runs: %+v", got)
	}
}

// A running task can be cancelled from its console header.
func TestTaskCancel(t *testing.T) {
	v := viewFixture()
	var got tasks.Snapshot
	v.OnCancel = func(task tasks.Snapshot) { got = task }
	v.chosen.Set("3")
	v.Console.Expand()

	tt := render(t, v.Build, 1000, 560)
	if err := tt.Click(locales.TasksCancel()); err != nil {
		t.Fatalf("click: %v", err)
	}
	tt.Frame()
	if got.ID != "3" {
		t.Fatalf("cancel got %+v", got)
	}
}

func TestTaskFilters(t *testing.T) {
	v := viewFixture()
	v.query.Set("typescript")
	rows := v.filtered()
	if len(rows) != 1 || rows[0].ID != "3" {
		t.Fatalf("query rows = %+v", rows)
	}

	v.query.Set("")
	v.opFilter = map[tasks.Kind]bool{tasks.KindInstall: true}
	rows = v.filtered()
	if len(rows) != 1 || rows[0].ID != "2" {
		t.Fatalf("operation rows = %+v", rows)
	}

	v.opFilter = map[tasks.Kind]bool{
		tasks.KindInstall: true, tasks.KindUpdate: true, tasks.KindUninstall: true,
	}
	v.managerAll = false
	v.managerFilter = map[string]bool{"pip": true}
	rows = v.filtered()
	if len(rows) != 1 || rows[0].ID != "1" {
		t.Fatalf("manager rows = %+v", rows)
	}

	v.query.Set("nothing")
	if rows = v.filtered(); len(rows) != 0 {
		t.Fatalf("combined filters kept %+v", rows)
	}
	tt := render(t, v.Build, 1000, 560)
	if !tt.HasText(locales.TasksNoMatch()) {
		t.Errorf("filtered empty state missing: %v", tt.Texts())
	}
}

// A reload keeps the chosen task even when a new running task moves the rows.
func TestTasksReloadKeepsSelection(t *testing.T) {
	v := viewFixture()
	v.chosen.Set("1")

	next := append([]tasks.Snapshot{{
		ID: "4", Kind: tasks.KindInstall, State: tasks.StateRunning,
		ManagerName: "Cargo", Package: "ripgrep", StartedAt: time.Now(),
	}}, testui.Tasks()...)
	v.Apply(next)

	if v.chosen.Peek() != "1" {
		t.Fatalf("selection = %q, want task 1", v.chosen.Peek())
	}
	if task, ok := v.Selected(); !ok || task.ID != "1" {
		t.Fatalf("selected task = %+v", task)
	}
}

func TestTasksClearSelectionWhenGone(t *testing.T) {
	v := viewFixture()
	v.chosen.Set("1")

	v.Apply(testui.Tasks()[:1])

	if got := v.chosen.Peek(); got != "" {
		t.Fatalf("selection survived the task: %q", got)
	}
	if _, ok := v.Selected(); ok {
		t.Fatal("the page still shows a console")
	}
}

// The task page's operation and manager filters are multi-selects.
func TestTaskFilterMultiSelect(t *testing.T) {
	ops := viewFixture()
	tt := render(t, ops.Build, 1000, 560)
	if err := tt.Click(locales.TasksAllOperations()); err != nil {
		t.Fatalf("open operations: %v", err)
	}
	tt.Frame()
	if err := tt.Click(locales.TasksKindUpdate() + " (1)"); err != nil {
		t.Fatalf("uncheck update: %v", err)
	}
	tt.Frame()
	if err := tt.Click(locales.TasksKindUninstall() + " (1)"); err != nil {
		t.Fatalf("uncheck uninstall: %v", err)
	}
	tt.Frame()
	rows := ops.filtered()
	if len(rows) != 1 || rows[0].Kind != tasks.KindInstall {
		t.Fatalf("operation multi-select rows = %+v", rows)
	}

	managers := viewFixture()
	tt = render(t, managers.Build, 1000, 560)
	if err := tt.Click(locales.PackagesAllManagers()); err != nil {
		t.Fatalf("open managers: %v", err)
	}
	tt.Frame()
	if err := tt.Click("NPM (1)"); err != nil {
		t.Fatalf("uncheck NPM: %v", err)
	}
	tt.Frame()
	if err := tt.Click("Pip (1)"); err != nil {
		t.Fatalf("uncheck Pip: %v", err)
	}
	tt.Frame()
	rows = managers.filtered()
	if len(rows) != 1 || rows[0].ID != "3" {
		t.Fatalf("manager multi-select rows = %+v", rows)
	}
}

// The status filter narrows the page to the tasks in the chosen states, and its
// counts say what each status would show under the other filters.
func TestTaskStatusFilter(t *testing.T) {
	v := viewFixture()
	v.statusFilter = map[tasks.State]bool{tasks.StateFailed: true}
	rows := v.filtered()
	if len(rows) != 1 || rows[0].ID != "1" {
		t.Fatalf("rows = %+v, want only the failed task", rows)
	}

	counts, total := v.statusCounts()
	if total != 3 {
		t.Errorf("total = %d, want all three tasks counted", total)
	}
	if counts[tasks.StateRunning] != 1 || counts[tasks.StateQueued] != 1 || counts[tasks.StateFailed] != 1 {
		t.Errorf("counts = %v, want one of each status", counts)
	}

	// The label names the one status chosen, and says "all" when every one is.
	if got := v.statusFilterLabel(); got != statusLabel(tasks.StateFailed) {
		t.Errorf("label = %q, want %q", got, statusLabel(tasks.StateFailed))
	}
	v.statusFilter = nil
	v.ensureFilters()
	if got := v.statusFilterLabel(); got != locales.TasksAllStatuses() {
		t.Errorf("label = %q, want every status", got)
	}
}

// Revealing a task drops the filters that could hide it, status included.
func TestRevealClearsTheStatusFilter(t *testing.T) {
	v := viewFixture()
	v.statusFilter = map[tasks.State]bool{tasks.StateFailed: true}
	if !v.Reveal("3") {
		t.Fatal("task 3 was not found")
	}
	if !v.allStatusesSelected() {
		t.Errorf("status filter survived a reveal: %v", v.statusFilter)
	}
	if rows, all := v.filtered(), v.All(); len(rows) != len(all) {
		t.Errorf("rows = %d of %d, want every task shown", len(rows), len(all))
	}
}

// A filter that hides the chosen task takes its console with it, since the
// header would otherwise name a task the table no longer shows.
func TestFilterHidesTheConsole(t *testing.T) {
	v := viewFixture()
	tt := render(t, v.Build, 1000, 560)
	if err := tt.Click("typescript"); err != nil {
		t.Fatalf("click: %v", err)
	}
	tt.Advance(300 * time.Millisecond)
	if v.Console.Closed() {
		t.Fatal("choosing a task left the console folded")
	}

	if err := tt.Click(locales.TasksAllOperations()); err != nil {
		t.Fatalf("open operations: %v", err)
	}
	tt.Frame()
	// Task 3 is the only update, so unchecking updates hides the chosen task.
	if err := tt.Click(locales.TasksKindUpdate() + " (1)"); err != nil {
		t.Fatalf("uncheck update: %v", err)
	}
	tt.Frame()

	if got := v.chosen.Peek(); got != "" {
		t.Errorf("the chosen task survived its filter: %q", got)
	}
	if !v.Console.Closed() {
		t.Error("the console of a hidden task stayed open")
	}
}

// The version cell is one line and clips, so it carries its value as a tooltip.
func TestTaskVersionHasATooltip(t *testing.T) {
	v := viewFixture()
	tt := render(t, v.Build, 1000, 560)

	const version = "2.31.0"
	target, ok := tt.Find(version)
	if !ok {
		t.Fatalf("%q is not on screen", version)
	}
	before := 0
	for _, text := range tt.Texts() {
		if text == version {
			before++
		}
	}
	tt.MoveTo(ui.Point{X: target.X + target.W/2, Y: target.Y + target.H/2})
	tt.Advance(time.Second)
	tt.Frame()
	after := 0
	for _, text := range tt.Texts() {
		if text == version {
			after++
		}
	}
	if after != before+1 {
		t.Errorf("%q showed %d times before the hover and %d after; want one more for its tooltip", version, before, after)
	}
}

// The dock's own chevron folds the console's body away and opens it again; the
// dock slides, so a frame after the press is still moving. The header stays,
// naming the task whose console is folded.
func TestConsoleChevronFoldsTheBody(t *testing.T) {
	v := viewFixture()
	v.chosen.Set("3")
	v.Console.Expand()

	dockView := render(t, v.Build, 1000, 560)
	dockView.Advance(300 * time.Millisecond)
	const line = "==> Upgrading typescript"
	if !dockView.HasText(line) {
		t.Fatalf("the console is not there to fold: %v", dockView.Texts())
	}

	if err := dockView.Click(locales.TasksConsoleHide()); err != nil {
		t.Fatalf("click: %v", err)
	}
	dockView.Frame()
	if !dockView.FrameRequested() {
		t.Error("folding the console started no animation")
	}
	for range 40 {
		dockView.Advance(30 * time.Millisecond)
	}
	dockView.Frame()
	if dockView.HasText(line) {
		t.Errorf("the console's body is still shown: %v", dockView.Texts())
	}
	if task, ok := v.TaskByID("3"); !ok || !dockView.HasText(taskTitle(task)) {
		t.Errorf("the folded dock dropped the task's name: %v", dockView.Texts())
	}

	// The chevron names the action that will happen next.
	if err := dockView.Click(locales.TasksConsoleShow()); err != nil {
		t.Fatalf("click to open: %v", err)
	}
	for range 40 {
		dockView.Advance(30 * time.Millisecond)
	}
	dockView.Frame()
	if !dockView.HasText(line) {
		t.Errorf("the console did not come back: %v", dockView.Texts())
	}
}

// Choosing a task opens the console, since its console is the reason to choose
// it, but leaves a dock the user folded folded: the header still names the task.
func TestChoosingATaskOpensTheConsole(t *testing.T) {
	v := viewFixture()
	tt := render(t, v.Build, 1000, 560)

	if err := tt.Click("typescript"); err != nil {
		t.Fatalf("click: %v", err)
	}
	tt.Advance(300 * time.Millisecond)
	if v.Console.Closed() {
		t.Error("choosing a task left the console folded")
	}

	v.ToggleConsole()
	if !v.Console.Closed() {
		t.Fatal("the toggle did not fold the console")
	}
	if err := tt.Click("eslint"); err != nil {
		t.Fatalf("click: %v", err)
	}
	tt.Advance(300 * time.Millisecond)
	if !v.Console.Closed() {
		t.Error("choosing a task undid the user's fold")
	}

	// Revealing one from a notification opens it: the user asked for the console
	// by name.
	if !v.Reveal("3") {
		t.Fatal("task 3 is missing")
	}
	if v.Console.Closed() {
		t.Error("revealing a task left the console folded")
	}
}

func TestSelectAcrossLines(t *testing.T) {
	v := &View{Data: nil}
	v.Apply([]tasks.Snapshot{{
		ID: "1", Kind: tasks.KindInstall, State: tasks.StateSucceeded,
		ManagerID: "npm", ManagerName: "NPM", Package: "demo", StartedAt: time.Now(),
	}})
	v.chosen.Set("1")
	v.Console.Expand()
	request, _ := v.BeginOutput("1", 1)
	v.FinishOutput("1", request, tasks.Output{Lines: []tasks.Line{
		{Text: "first line of output"},
		{Text: "second line of output"},
		{Text: "third line of output"},
	}, Seq: 1})

	tt := render(t, v.Build, 800, 600)
	tt.Advance(300 * time.Millisecond)

	a, ok := tt.Find("first line of output")
	if !ok {
		t.Fatalf("first line is missing: %v", tt.Texts())
	}
	b, ok := tt.Find("third line of output")
	if !ok {
		t.Fatalf("third line is missing: %v", tt.Texts())
	}
	// Drag from the start of the first line into the third. The line's box is the
	// log's whole width, but the floating copy button covers its top-right
	// corner, so the drag ends on the text rather than at the far edge.
	from := ui.Point{X: a.X + 2, Y: a.Y + a.H/2}
	to := ui.Point{X: b.X + 200, Y: b.Y + b.H/2}
	tt.MoveTo(from)
	tt.Press(from, 0)
	tt.MoveTo(to)
	tt.Release(to)
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyC)
	tt.Frame()

	got := tt.Clipboard()
	for _, want := range []string{"first line", "second line", "third line"} {
		if !strings.Contains(got, want) {
			t.Errorf("the copied selection is missing %q: %q", want, got)
		}
	}
}

// The dock copies the two things a console is copied for: the command the task
// ran, from the header, and the output, from the log's corner — without the
// terminal's escape sequences, which are noise in whatever it is pasted into.
func TestConsoleCopyActions(t *testing.T) {
	v := viewFixture()
	v.chosen.Set("3")
	v.Console.Expand()

	tt := render(t, v.Build, 1000, 560)
	tt.Advance(300 * time.Millisecond)
	if err := tt.Click(locales.CommonCopyCommand()); err != nil {
		t.Fatalf("copy command: %v", err)
	}
	tt.Frame()
	if got := tt.Clipboard(); got != "brew upgrade typescript" {
		t.Errorf("the command copied %q", got)
	}

	if err := tt.Click(locales.CommonCopyOutput()); err != nil {
		t.Fatalf("copy output: %v", err)
	}
	tt.Frame()
	got := tt.Clipboard()
	want := "==> Upgrading typescript\n==> Pouring typescript"
	if got != want {
		t.Errorf("the output copied %q, want %q", got, want)
	}
	if strings.ContainsRune(got, 0x1b) {
		t.Errorf("the copied output kept its escape sequences: %q", got)
	}
}

// The search toolbar sits with equal space above it and below it, matching the
// package tables.
func TestSearchToolbarHasSymmetricVerticalMargin(t *testing.T) {
	v := viewFixture()
	tt := render(t, v.Build, 1000, 560)

	field, ok := tt.Find(locales.TasksSearchPlaceholder())
	if !ok {
		t.Fatalf("the search field is missing: %v", tt.Texts())
	}
	header, ok := tt.Find(locales.TableOperation())
	if !ok {
		t.Fatalf("the table header is missing: %v", tt.Texts())
	}
	topMargin := field.Y
	bottomMargin := header.Y - (field.Y + field.H)
	if diff := topMargin - bottomMargin; diff < -1 || diff > 1 {
		t.Errorf("toolbar top margin = %.1f, bottom margin = %.1f; want equal vertical margins", topMargin, bottomMargin)
	}
}

// Every task table column is fixed so dragging a header edge cannot push the
// rightmost columns outside the viewport.
func TestColumnsStayFixedWithinViewport(t *testing.T) {
	v := viewFixture()
	for _, col := range v.columns() {
		if !col.Fixed {
			t.Errorf("column %q has Fixed=false; want Fixed=true so right columns cannot be pushed off-screen", col.ID)
		}
	}

	const width = 900
	tt := render(t, v.Build, width, 560)
	pkgHeader, ok := tt.Find(locales.TablePackage())
	if !ok {
		t.Fatalf("package header is missing: %v", tt.Texts())
	}
	startedBefore, ok := tt.Find(locales.TableStarted())
	if !ok {
		t.Fatalf("started header is missing: %v", tt.Texts())
	}
	if startedBefore.X+startedBefore.W > width {
		t.Fatalf("started column right edge %.1f exceeds viewport width %d", startedBefore.X+startedBefore.W, width)
	}

	// Attempt to drag the right edge of the Package header far to the right.
	edge := ui.Point{X: pkgHeader.X + pkgHeader.W - 1, Y: pkgHeader.Y + pkgHeader.H/2}
	dragTo := ui.Point{X: edge.X + 400, Y: edge.Y}
	tt.MoveTo(edge)
	tt.Press(edge, 0)
	tt.MoveTo(dragTo)
	tt.Release(dragTo)
	tt.Frame()

	startedAfter, ok := tt.Find(locales.TableStarted())
	if !ok {
		t.Fatalf("started header disappeared after drag: %v", tt.Texts())
	}
	if startedAfter.X != startedBefore.X || startedAfter.X+startedAfter.W > width {
		t.Errorf("started column moved from X=%.1f to X=%.1f (right=%.1f, viewport=%d)",
			startedBefore.X, startedAfter.X, startedAfter.X+startedAfter.W, width)
	}
}
