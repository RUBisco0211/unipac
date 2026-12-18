// Package tasks is the tasks page: the task table, its filters and the console
// of the selected task.
package tasks

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/RUBisco0211/unipac/source/backend/core/manager"
	"github.com/RUBisco0211/unipac/source/backend/tasks"
	"github.com/RUBisco0211/unipac/source/locales"
	"github.com/RUBisco0211/unipac/source/views/ansi"
	"github.com/RUBisco0211/unipac/source/views/dock"
	"github.com/RUBisco0211/unipac/source/views/flight"
	"github.com/RUBisco0211/unipac/source/views/inventory"
	"github.com/RUBisco0211/unipac/source/views/kit"
	"github.com/RUBisco0211/unipac/source/views/parts"
	"github.com/RUBisco0211/unipac/source/views/uiassets/icons"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// terminalFont is the console's family: a monospaced face that shows column
// alignment the way the tool meant it.
const terminalFont = "SF Mono, Menlo, Consolas, monospace"

// outputLine is one line of the console, with its row. The row is the key the
// log list follows: a line that changes under its index is made anew, and a
// line appended at the end keeps the rows above it.
type outputLine struct {
	Index int
	Text  string
}

// View is the tasks page: a filterable table of one operation per package,
// with the chosen task's console in a dock along the bottom edge. The dock's
// header is always there, naming the task; its edge resizes the console and a
// press folds it away.
//
// The page is retained: Build runs once, and everything that moves afterwards
// is bound to the signals below. Handlers write them; nothing is rebuilt by
// asking for a frame.
type View struct {
	// Data supplies the task gate, so a retry waits like every other task.
	Data *inventory.Data
	// Palette is the wash the kit's controls are drawn in; a zero Palette is
	// the default wash's.
	Palette kit.Palette

	// all is every task the page last received, installed by Apply.
	all *ui.Signal[[]tasks.Snapshot]
	// query is the search box's text.
	query *ui.Signal[string]
	// chosen is the ID of the task whose console shows; the table writes it
	// as the user picks a row.
	chosen *ui.Signal[string]
	// filter changes whenever a filter's choice does, so the rows derived
	// from the filters are recomputed: the maps themselves are plain state a
	// handler edits, and bumping filter is how it says so.
	filter *ui.Signal[int]

	// lines is the chosen console's output, and loading and truncated follow
	// its fetch. outputID is the task the lines belong to, so a console that
	// is not loaded shows the loading note rather than another task's output.
	lines     *ui.Signal[[]outputLine]
	loading   *ui.Signal[bool]
	truncated *ui.Signal[bool]
	outputID  *ui.Signal[string]

	// operationsOpen, statusesOpen and managersOpen are the filter popovers.
	operationsOpen *ui.Signal[bool]
	statusesOpen   *ui.Signal[bool]
	managersOpen   *ui.Signal[bool]
	sortOrder      *ui.Signal[ui.SortOrder]

	// opFilter, statusFilter and managerFilter are the multi-selects: every
	// option starts selected. managerAll also selects managers that appear
	// later, while an explicit set leaves new managers unchecked.
	opFilter      map[tasks.Kind]bool
	statusFilter  map[tasks.State]bool
	managerFilter map[string]bool
	managerAll    bool

	// outputFor is the task the output bookkeeping follows, outputSeq the
	// sequence it installed, outputWanted the newest one seen, outputReady
	// whether a fetch landed and outputLoading whether one is in flight.
	// outputRequest is the fetch's token, so a stale completion is dropped.
	outputFor     string
	outputSeq     int
	outputWanted  int
	outputReady   bool
	outputLoading bool
	outputRequest int

	// Console is the console's dock: its height, whether it is open and its
	// drag.
	Console dock.State
	// clock ticks once per second while any task is running, independent of
	// Reduce Motion, so elapsed times stay current in both the table and header.
	clock *ui.Signal[int]

	OnRetry  func(tasks.Snapshot, flight.Origin)
	OnCancel func(tasks.Snapshot)
	OnSelect func(string)
}

// ensure makes the signals a View built as a literal leaves out, and the
// filters every option selected. A signal is made once and then followed, so
// this runs in the page's body and in its handlers alike.
func (v *View) ensure() {
	if v.all == nil {
		v.all = ui.NewSignalFunc([]tasks.Snapshot(nil), nil)
	}
	if v.query == nil {
		v.query = ui.NewSignal("")
	}
	if v.chosen == nil {
		v.chosen = ui.NewSignal("")
	}
	if v.filter == nil {
		v.filter = ui.NewSignal(0)
	}
	if v.sortOrder == nil {
		v.sortOrder = ui.NewSignal(ui.SortOrder{})
	}
	if v.lines == nil {
		v.lines = ui.NewSignalFunc([]outputLine(nil), nil)
	}
	if v.loading == nil {
		v.loading = ui.NewSignal(false)
	}
	if v.truncated == nil {
		v.truncated = ui.NewSignal(false)
	}
	if v.outputID == nil {
		v.outputID = ui.NewSignal("")
	}
	if v.operationsOpen == nil {
		v.operationsOpen = ui.NewSignal(false)
	}
	if v.statusesOpen == nil {
		v.statusesOpen = ui.NewSignal(false)
	}
	if v.managersOpen == nil {
		v.managersOpen = ui.NewSignal(false)
	}
	if v.clock == nil {
		v.clock = ui.NewSignal(0)
	}
	// The dock starts folded while no task is chosen: there is no console to
	// show, and the header alone names what choosing one would put there.
	if v.Console.Height == nil {
		v.Console.Height = ui.NewSignal[float32](dock.DefaultHeight)
	}
	if v.Console.Open == nil {
		v.Console.Open = ui.NewSignal(v.chosen.Peek() != "")
	}
	v.ensureFilters()
}

// All returns the snapshots the page last received.
func (v *View) All() []tasks.Snapshot {
	v.ensure()
	return v.all.Peek()
}

// AllSig is the task list as a binding reads it: a count in the window's header
// follows a task starting and finishing without another frame being asked for.
func (v *View) AllSig() *ui.Signal[[]tasks.Snapshot] {
	v.ensure()
	return v.all
}

// TaskByID returns the task with id, if the page holds it.
func (v *View) TaskByID(id string) (tasks.Snapshot, bool) {
	v.ensure()
	for _, task := range v.all.Peek() {
		if task.ID == id {
			return task, true
		}
	}
	return tasks.Snapshot{}, false
}

// Selected is the task the page shows the console of, if any.
func (v *View) Selected() (tasks.Snapshot, bool) {
	v.ensure()
	return v.TaskByID(v.chosen.Peek())
}

// snapshot is TaskByID as a binding reads it: the task list is followed, so a
// header or a console branch keyed on it is remade when the task changes.
func (v *View) snapshot(id string) (tasks.Snapshot, bool) {
	for _, task := range v.all.Get() {
		if task.ID == id {
			return task, true
		}
	}
	return tasks.Snapshot{}, false
}

// RunningCount is how many tasks are queued or running.
func (v *View) RunningCount() int {
	v.ensure()
	n := 0
	for _, task := range v.all.Peek() {
		if task.State == tasks.StateRunning {
			n++
		}
	}
	return n
}

// Apply installs a fresh set of snapshots. It runs on the UI thread, from the
// task listener or when the page is opened.
func (v *View) Apply(list []tasks.Snapshot) {
	v.ensure()
	v.all.Set(list)
	id := v.chosen.Peek()
	if id == "" {
		return
	}
	if !v.hasTask(id) {
		v.clearSelection()
		return
	}
	if v.OnSelect != nil {
		// Reload the console when new output arrived; BeginOutput compares the
		// sequence and leaves an unchanged console alone.
		v.OnSelect(id)
	}
}

// ResetOutput drops the selected console, so the next pass shows nothing.
func (v *View) ResetOutput() {
	v.ensure()
	v.clearOutput()
}

// Reveal clears the filters and chooses id, for a notification click.
func (v *View) Reveal(id string) bool {
	v.ensure()
	if _, ok := v.TaskByID(id); !ok {
		return false
	}
	v.query.Set("")
	v.opFilter = nil
	v.statusFilter = nil
	v.managerFilter = nil
	v.managerAll = true
	v.ensureFilters()
	v.bumpFilter()
	v.chosen.Set(id)
	// A notification's "show task" asks for the console by name, so it opens a
	// dock the user folded.
	v.Console.Expand()
	return true
}

// ToggleConsole opens or folds the console dock.
func (v *View) ToggleConsole() {
	v.ensure()
	v.Console.Toggle()
}

func (v *View) hasTask(id string) bool {
	for _, task := range v.all.Peek() {
		if task.ID == id {
			return true
		}
	}
	return false
}

// busy reports whether an operation is running for the task's package. It
// reads the inventory's busy signal first, so a binding that asks it follows
// the operations the shell starts elsewhere.
func (v *View) busy(task tasks.Snapshot) bool {
	if v.Data == nil {
		return false
	}
	if sig := v.Data.BusySig; sig != nil {
		sig.Get()
	}
	return v.Data.Running(manager.Package{
		Manager:  task.ManagerID,
		ID:       task.PackageID,
		Name:     task.Package,
		Fullname: task.Fullname,
	}) != ""
}

// working reports whether the table is doing work: a task is queued or
// running, or a stored console is being read.
func (v *View) working() bool {
	if v.loading.Get() {
		return true
	}
	for _, task := range v.all.Get() {
		if task.State == tasks.StateQueued || task.State == tasks.StateRunning {
			return true
		}
	}
	return false
}

func firstLine(text string) string {
	if i := strings.IndexByte(text, '\n'); i >= 0 {
		return text[:i]
	}
	return text
}

// clearSelection drops the chosen task and any loaded console.
func (v *View) clearSelection() {
	v.chosen.Set("")
	v.clearOutput()
}

// clearOutput drops the loaded console and what its fetch knew.
func (v *View) clearOutput() {
	v.outputFor = ""
	v.outputSeq = 0
	v.outputWanted = 0
	v.outputReady = false
	v.outputLoading = false
	v.outputRequest = 0
	v.outputID.Set("")
	v.lines.Set(nil)
	v.truncated.Set(false)
	v.loading.Set(false)
}

// showConsole opens the dock, which a chosen task does: its console is the
// reason to choose it. A dock the user folded stays folded, since the header
// still names the task it holds.
func (v *View) showConsole() {
	v.Console.Show()
}

// taskKinds are the operations a task can be filtered by, in the order the
// tasks of one page come in.
var taskKinds = []tasks.Kind{tasks.KindInstall, tasks.KindUpdate, tasks.KindUninstall}

// taskStates are the statuses a task can be filtered by, in the order the tasks
// of one page come in.
var taskStates = []tasks.State{
	tasks.StateRunning, tasks.StateQueued, tasks.StateSucceeded,
	tasks.StateFailed, tasks.StateCancelled,
}

// ensureFilters starts every multi-select with all its options chosen. A test or
// a restored filter can provide its own maps first.
func (v *View) ensureFilters() {
	if v.statusFilter == nil {
		v.statusFilter = make(map[tasks.State]bool, len(taskStates))
		for _, state := range taskStates {
			v.statusFilter[state] = true
		}
	}
	if v.opFilter == nil {
		v.opFilter = make(map[tasks.Kind]bool, len(taskKinds))
		for _, kind := range taskKinds {
			v.opFilter[kind] = true
		}
	}
	if v.managerFilter == nil {
		v.managerFilter = make(map[string]bool)
		v.managerAll = true
	}
}

// bumpFilter says a filter's choice changed, so the rows are derived again.
func (v *View) bumpFilter() {
	v.ensure()
	v.filter.Update(func(n int) int { return n + 1 })
}

func (v *View) allStatusesSelected() bool {
	for _, state := range taskStates {
		if !v.statusFilter[state] {
			return false
		}
	}
	return true
}

func (v *View) allOperationsSelected() bool {
	for _, kind := range taskKinds {
		if !v.opFilter[kind] {
			return false
		}
	}
	return true
}

func (v *View) allManagersSelected() bool {
	if v.managerAll {
		return true
	}
	options := v.managerOptions()
	if len(options) == 0 {
		return false
	}
	for _, option := range options {
		if !v.managerFilter[option.id] {
			return false
		}
	}
	return true
}

func (v *View) operationLabel() string {
	if v.allOperationsSelected() {
		return locales.TasksAllOperations()
	}
	n, only := 0, ""
	for _, kind := range taskKinds {
		if v.opFilter[kind] {
			n++
			only = parts.Operation(kind)
		}
	}
	if n == 1 {
		return only
	}
	return locales.OperationCount(n)
}

func (v *View) statusFilterLabel() string {
	if v.allStatusesSelected() {
		return locales.TasksAllStatuses()
	}
	n, only := 0, ""
	for _, state := range taskStates {
		if v.statusFilter[state] {
			n++
			only = statusLabel(state)
		}
	}
	if n == 1 {
		return only
	}
	return locales.StatusCount(strconv.Itoa(n))
}

// statusCounts counts the tasks of each status after the operation, manager and
// query filters, ignoring the status filter, so an unchecked status still shows
// its count.
func (v *View) statusCounts() (map[tasks.State]int, int) {
	counts := make(map[tasks.State]int, len(taskStates))
	total := 0
	for _, task := range v.all.Peek() {
		if !v.opFilter[task.Kind] {
			continue
		}
		if !v.managerAll && !v.managerFilter[task.ManagerID] {
			continue
		}
		if !v.matchesQuery(task) {
			continue
		}
		counts[task.State]++
		total++
	}
	return counts, total
}

func (v *View) managerFilterLabel() string {
	options := v.managerOptions()
	if v.managerAll || (len(options) > 0 && v.allManagersSelected()) {
		return locales.PackagesAllManagers()
	}
	n, only := 0, ""
	for _, option := range options {
		if v.managerFilter[option.id] {
			n++
			only = option.name
		}
	}
	if n == 1 {
		return only
	}
	return locales.ManagerCount(n)
}

// operationCounts counts the tasks of each kind after the manager filter and
// query, ignoring the operation filter, so an unchecked kind still shows its
// count.
func (v *View) operationCounts() (map[tasks.Kind]int, int) {
	counts := make(map[tasks.Kind]int, len(taskKinds))
	total := 0
	for _, task := range v.all.Peek() {
		if !v.managerAll && !v.managerFilter[task.ManagerID] {
			continue
		}
		if !v.matchesQuery(task) {
			continue
		}
		counts[task.Kind]++
		total++
	}
	return counts, total
}

// managerCounts counts the tasks of each manager after the operation filter and
// query, ignoring the manager filter.
func (v *View) managerCounts() (map[string]int, int) {
	counts := make(map[string]int)
	total := 0
	for _, task := range v.all.Peek() {
		if !v.opFilter[task.Kind] {
			continue
		}
		if !v.matchesQuery(task) {
			continue
		}
		counts[task.ManagerID]++
		total++
	}
	return counts, total
}

// filtered is the rows the table shows: the snapshots under every filter. It is
// pure in-memory work, safe inside a binding.
func (v *View) filtered() []tasks.Snapshot {
	all := v.all.Peek()
	rows := make([]tasks.Snapshot, 0, len(all))
	for _, task := range all {
		if !v.opFilter[task.Kind] {
			continue
		}
		if !v.managerAll && !v.managerFilter[task.ManagerID] {
			continue
		}
		if !v.statusFilter[task.State] {
			continue
		}
		if !v.matchesQuery(task) {
			continue
		}
		rows = append(rows, task)
	}
	return rows
}

// rows is filtered as a binding reads it: the table follows the snapshots, the
// query and the filters, and is rebuilt only when one of them changes.
func (v *View) rows() []tasks.Snapshot {
	v.all.Get()
	v.query.Get()
	v.filter.Get()
	order := v.sortOrder.Get()
	rows := v.filtered()
	if order.Column != "" {
		slices.SortStableFunc(rows, func(a, b tasks.Snapshot) int {
			var cmp int
			switch order.Column {
			case "operation":
				cmp = strings.Compare(parts.Operation(a.Kind), parts.Operation(b.Kind))
			case "package":
				cmp = strings.Compare(strings.ToLower(a.Package), strings.ToLower(b.Package))
			case "version":
				av, bv := a.NewVersion, b.NewVersion
				if av == "" {
					av = a.Version
				}
				if bv == "" {
					bv = b.Version
				}
				cmp = strings.Compare(av, bv)
			case "manager":
				cmp = strings.Compare(strings.ToLower(a.ManagerName), strings.ToLower(b.ManagerName))
			case "status":
				cmp = strings.Compare(statusLabel(a.State), statusLabel(b.State))
			case "started":
				cmp = a.StartedAt.Compare(b.StartedAt)
			}
			if order.Descending {
				return -cmp
			}
			return cmp
		})
	}
	return rows
}

func (v *View) matchesQuery(task tasks.Snapshot) bool {
	query := strings.ToLower(strings.TrimSpace(v.query.Peek()))
	if query == "" {
		return true
	}
	haystack := strings.ToLower(
		task.Package + " " +
			task.ManagerName + " " +
			parts.Operation(task.Kind) + " " +
			task.Command,
	)
	return strings.Contains(haystack, query)
}

type managerChoice struct{ id, name string }

func (v *View) managerOptions() []managerChoice {
	// Only managers that actually have a task in this list: a manager with no
	// tasks would just be a zero row in the filter.
	names := make(map[string]string)
	for _, task := range v.all.Peek() {
		names[task.ManagerID] = task.ManagerName
	}
	if v.Data != nil {
		for _, info := range v.Data.Managers {
			if _, ok := names[info.ID]; ok {
				names[info.ID] = info.Name
			}
		}
	}
	options := make([]managerChoice, 0, len(names))
	for id, name := range names {
		options = append(options, managerChoice{id: id, name: name})
	}
	slices.SortFunc(options, func(a, b managerChoice) int {
		if order := strings.Compare(strings.ToLower(a.name), strings.ToLower(b.name)); order != 0 {
			return order
		}
		return strings.Compare(a.id, b.id)
	})
	return options
}

// Build draws the page. Call it once, in the page's view body: what arrives
// later is bound below.
func (v *View) Build() {
	v.ensure()
	if v.Data != nil {
		// The table's and the retry's bindings read the inventory's signals, so
		// make them here, in the body, rather than from inside a binding.
		v.Data.Bind()
	}
	// A chosen task opens the console, since its console is the reason to choose
	// it, and a task that leaves the filtered rows takes its console with it.
	ui.Watch(func() string { return v.chosen.Get() }, func(id, prev string) {
		if id == "" {
			if prev != "" {
				v.clearOutput()
			}
			v.Console.Open.Set(false)
			return
		}
		v.showConsole()
		if v.OnSelect != nil {
			v.OnSelect(id)
		}
	})
	ui.Watch(func() bool {
		id := v.chosen.Get()
		if id == "" {
			return true
		}
		for _, task := range v.rows() {
			if task.ID == id {
				return true
			}
		}
		return false
	}, func(shown, _ bool) {
		if !shown {
			v.chosen.Set("")
		}
	})
	v.Console.CanExpand = func() bool {
		_, ok := v.snapshot(v.chosen.Get())
		return ok
	}
	// Tick the shared duration clock once a second while any task is running.
	ui.Show(v.working, func() {
		ctx := ui.Current()
		if ctx == nil {
			return
		}
		var cancel func()
		var step func()
		step = func() {
			v.clock.Set(v.clock.Peek() + 1)
			cancel = ctx.After(time.Second, step)
		}
		cancel = ctx.After(time.Second, step)
		ui.OnCleanup(func() {
			if cancel != nil {
				cancel()
			}
		})
	})
	dock.View(&v.Console, v.tablePane, v.dockHeader, v.consoleBody)
}

// tablePane is the filter bar and the task table, above the console.
func (v *View) tablePane() {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinWidth(0)).Children(func() {
		v.toolbar()
		body := ui.Box().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0))
		body.Children(v.body)
		ui.Effect(func() {
			if v.working() {
				parts.LoadingBar(body)
				return
			}
			body.Draw(nil)
		})
	})
}

func (v *View) toolbar() {
	ui.Row().Style(
		s.Width(s.Fill), s.NoShrink(true), s.Align(s.Center),
		s.Gap(8), s.Wrap(true), s.Padding(12, 16),
	).Children(func() {
		field := kit.TextField(kit.TextFieldOptions{
			Palette:     v.Palette,
			Value:       v.query,
			Placeholder: locales.TasksSearchPlaceholder(),
			Label:       locales.TasksSearchPlaceholder(),
			Icon:        icons.Search(),
			Width:       260,
		})
		parts.SearchField(field, v.query)

		v.operationsMenu()
		v.statusesMenu()
		v.managersMenu()
	})
}

// operationsMenu narrows the page to the operations chosen.
func (v *View) operationsMenu() {
	label := func() string {
		v.all.Get()
		v.filter.Get()
		return v.operationLabel()
	}
	trigger := kit.DropdownButton(kit.DropdownButtonOptions{
		Palette: v.Palette,
		Label:   label,
		Title:   locales.TasksOperations(),
		Open:    v.operationsOpen,
		Width:   150,
	})
	kit.Popover(trigger, kit.PopoverOptions{Palette: v.Palette, Open: v.operationsOpen}, func(panel ui.Element) {
		panel.Style(s.Width(200), s.Gap(1))
		kit.PopoverHeader(v.Palette, locales.TasksOperations())

		ui.Dynamic(func() {
			v.all.Get()
			v.query.Get()
			v.filter.Get()
			counts, total := v.operationCounts()
			options := make(map[tasks.Kind]*ui.Signal[bool], len(taskKinds))
			all := ui.NewSignal(v.allOperationsSelected())
			kit.PopoverCheckRow(v.Palette, all, locales.TasksAllOperations()+" ("+strconv.Itoa(total)+")").
				OnChange(func() {
					on := all.Peek()
					for _, kind := range taskKinds {
						v.opFilter[kind] = on
						options[kind].Set(on)
					}
					v.bumpFilter()
				})
			for _, kind := range taskKinds {
				on := ui.NewSignal(v.opFilter[kind])
				options[kind] = on
				kit.PopoverCheckRow(v.Palette, on, parts.Operation(kind)+" ("+strconv.Itoa(counts[kind])+")").
					OnChange(func() {
						v.opFilter[kind] = on.Peek()
						all.Set(v.allOperationsSelected())
						v.bumpFilter()
					})
			}
		})
	})
}

// statusesMenu narrows the page to the tasks in the states chosen, and its
// counts say what each status would show under the other filters.
func (v *View) statusesMenu() {
	label := func() string {
		v.all.Get()
		v.filter.Get()
		return v.statusFilterLabel()
	}
	trigger := kit.DropdownButton(kit.DropdownButtonOptions{
		Palette: v.Palette,
		Label:   label,
		Title:   locales.TasksStatuses(),
		Open:    v.statusesOpen,
		Width:   160,
	})
	kit.Popover(trigger, kit.PopoverOptions{Palette: v.Palette, Open: v.statusesOpen}, func(panel ui.Element) {
		panel.Style(s.Width(200), s.Gap(1))
		kit.PopoverHeader(v.Palette, locales.TasksStatuses())

		ui.Dynamic(func() {
			v.all.Get()
			v.query.Get()
			v.filter.Get()
			counts, total := v.statusCounts()
			options := make(map[tasks.State]*ui.Signal[bool], len(taskStates))
			all := ui.NewSignal(v.allStatusesSelected())
			kit.PopoverCheckRow(v.Palette, all, locales.TasksAllStatuses()+" ("+strconv.Itoa(total)+")").
				OnChange(func() {
					on := all.Peek()
					for _, state := range taskStates {
						v.statusFilter[state] = on
						options[state].Set(on)
					}
					v.bumpFilter()
				})
			for _, state := range taskStates {
				on := ui.NewSignal(v.statusFilter[state])
				options[state] = on
				kit.PopoverCheckRow(v.Palette, on, statusLabel(state)+" ("+strconv.Itoa(counts[state])+")").
					OnChange(func() {
						v.statusFilter[state] = on.Peek()
						all.Set(v.allStatusesSelected())
						v.bumpFilter()
					})
			}
		})
	})
}

// managersMenu narrows the page to the managers chosen.
func (v *View) managersMenu() {
	label := func() string {
		v.all.Get()
		v.filter.Get()
		return v.managerFilterLabel()
	}
	trigger := kit.DropdownButton(kit.DropdownButtonOptions{
		Palette: v.Palette,
		Label:   label,
		Title:   locales.SearchManagers(),
		Open:    v.managersOpen,
		Width:   160,
	})
	kit.Popover(trigger, kit.PopoverOptions{Palette: v.Palette, Open: v.managersOpen}, func(panel ui.Element) {
		panel.Style(s.Width(210), s.Gap(1))
		kit.PopoverHeader(v.Palette, locales.SearchManagers())

		ui.Dynamic(func() {
			v.all.Get()
			v.query.Get()
			v.filter.Get()
			options := v.managerOptions()
			counts, total := v.managerCounts()
			checked := make(map[string]*ui.Signal[bool], len(options))
			all := ui.NewSignal(v.managerAll || v.allManagersSelected())
			kit.PopoverCheckRow(v.Palette, all, locales.PackagesAllManagers()+" ("+strconv.Itoa(total)+")").
				OnChange(func() {
					on := all.Peek()
					v.managerAll = on
					for _, option := range v.managerOptions() {
						v.managerFilter[option.id] = on
						if sig := checked[option.id]; sig != nil {
							sig.Set(on)
						}
					}
					v.bumpFilter()
				})
			for _, option := range options {
				on := ui.NewSignal(v.managerAll || v.managerFilter[option.id])
				checked[option.id] = on
				kit.PopoverCheckRow(v.Palette, on, option.name+" ("+strconv.Itoa(counts[option.id])+")").
					OnChange(func() {
						// The choice the user made, before an explicit set rewrites the
						// signals of every option.
						value := on.Peek()
						if v.managerAll {
							// An explicit set from here on: managers that appear
							// later start unchecked.
							v.managerAll = false
							for _, other := range v.managerOptions() {
								v.managerFilter[other.id] = true
								if sig := checked[other.id]; sig != nil {
									sig.Set(true)
								}
							}
							on.Set(value)
						}
						v.managerFilter[option.id] = value
						all.Set(v.allManagersSelected())
						v.bumpFilter()
					})
			}
		})
	})
}

func (v *View) body() {
	rows := ui.NewMemoFunc(v.rows, nil)
	ui.Show(func() bool { return len(v.all.Get()) == 0 },
		func() { tasksPlaceholder(locales.TasksEmpty(), locales.TasksEmptyHint()) },
		func() {
			ui.Show(func() bool { return len(rows.Get()) == 0 },
				func() { tasksPlaceholder(locales.TasksNoMatch(), "") },
				func() { v.table(rows) })
		})
}

// table is the task table: one row per task, choosing the row whose console
// shows.
func (v *View) table(rows *ui.Memo[[]tasks.Snapshot]) {
	// The table's inset from the page, as the package tables have.
	ui.Box().Style(
		s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Padding(0, 12, 8, 12),
	).Children(func() {
		tb := kit.Table(rows, func(task tasks.Snapshot) string { return task.ID }, kit.TableOptions[tasks.Snapshot, string]{
			Palette:   v.Palette,
			Columns:   v.columns(),
			Cell:      v.cell,
			RowHeight: 54,
			Label:     locales.NavTasks(),
			Round:     true,
			Selected:  v.Palette.TableRaised,
		})
		tb.Sort(v.sortOrder)
		tb.Select(v.chosen)
		tb.KeepOffset(true)
		tb.RowLabel(func(task tasks.Snapshot) string { return task.Package })
	})
}

func tasksPlaceholder(text, hint string) {
	ui.Column().Style(
		s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center),
		s.Gap(8), s.Padding(24),
	).Children(func() {
		ui.Icon(icons.ListTodo()).Style(s.Size(40), s.NoShrink(true), s.TextColor(s.Palette.TextMuted.Alpha(0.5)))
		ui.Text(text).Style(s.TextColor(s.Palette.TextMuted))
		if hint != "" {
			ui.Text(hint).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted.Alpha(0.75)))
		}
	})
}

func (v *View) columns() []ui.TableColumn {
	// The table runs the window's whole width above the dock, so the columns
	// fit side by side at the narrowest window: 540 fixed plus the package's
	// share of 132 and the table's inset. The finish time is not a column of its
	// own; the started column carries the duration under it.
	return []ui.TableColumn{
		{Title: locales.TableOperation(), ID: "operation", Width: 96, Sortable: true, Fixed: true},
		{Title: locales.TablePackage(), ID: "package", MinWidth: 132, Sortable: true, Fixed: true},
		{Title: locales.TableVersion(), ID: "version", Width: 128, Sortable: true, Fixed: true},
		// The manager cell is a mark and a name, so it needs the width a badge did
		// not: the longest registered name must not clip beside its icon.
		{Title: locales.TableManager(), ID: "manager", Width: 112, Sortable: true, Fixed: true, Align: s.Center},
		// Wide enough for the longest status any language has, "Cancelled".
		{Title: locales.TableStatus(), ID: "status", Width: 100, Sortable: true, Fixed: true, Align: s.Center},
		{Title: locales.TableStarted(), ID: "started", Width: 104, Sortable: true, Fixed: true},
	}
}

func (v *View) cell(task tasks.Snapshot, col int) {
	switch col {
	case 0:
		operationCell(task)
	case 1:
		// Two lines, like the package tables' name and description, so both
		// tables have the same row height.
		detail := firstLine(task.Command)
		if detail == "" {
			detail = parts.TaskMessage(task)
		}
		if detail == "" {
			detail = "-"
		}
		ui.Column().Style(s.Gap(1), s.MinWidth(0)).Children(func() {
			ui.Text(task.Package).Style(
				s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0),
			).Tooltip(task.Package)
			text := ui.Text(detail).Style(
				s.SingleLine(true), s.Ellipsis("…"), s.TextColor(s.Palette.TextMuted),
			)
			if task.Command != "" {
				text.Tooltip(task.Command)
			}
		})
	case 2:
		versionCell(task)
	case 3:
		parts.ManagerLabel(task.ManagerID, task.ManagerName)
	case 4:
		v.statusBadge(task.State)
	case 5:
		v.timeCell(task)
	}
}

// clockLabel is compact enough for a column: today shows the clock, another
// day shows the date too. The tooltip has the full timestamp.
func clockLabel(at time.Time) string {
	if at.IsZero() {
		return "—"
	}
	now := time.Now()
	if at.Year() != now.Year() || at.YearDay() != now.YearDay() {
		return at.Format("01-02 15:04")
	}
	return at.Format("15:04:05")
}

// timeCell is when the task started, and how long it took under it: the two
// answers a started column is read for. The tooltip has both timestamps in full,
// down to the second, which the column's compact form drops.
func (v *View) timeCell(task tasks.Snapshot) {
	if task.StartedAt.IsZero() {
		ui.Text("—").Style(s.TextColor(s.Palette.TextMuted))
		return
	}
	cell := ui.Column().Style(s.Gap(1)).Children(func() {
		ui.Text(clockLabel(task.StartedAt)).Style(s.SingleLine(true))
		if task.State == tasks.StateRunning {
			ui.Text(func() string {
				v.clock.Get()
				return tookLabelOrDash(task)
			}).Style(s.SingleLine(true), s.FontSize(11), s.TextColor(s.Palette.TextMuted))
		} else {
			ui.Text(tookLabelOrDash(task)).Style(s.SingleLine(true), s.FontSize(11), s.TextColor(s.Palette.TextMuted))
		}
	})
	full := task.StartedAt.Format("2006-01-02 15:04:05")
	if !task.FinishedAt.IsZero() {
		full += " → " + task.FinishedAt.Format("2006-01-02 15:04:05")
	}
	cell.Tooltip(full)
}

// tookLabelOrDash is how long a task ran, or a dash for one that has not
// finished and is not running: a queued task has no duration yet.
func tookLabelOrDash(task tasks.Snapshot) string {
	if took := taskDuration(task); took != "" {
		return took
	}
	return "—"
}

func operationCell(task tasks.Snapshot) {
	icon, color := taskKind(task.Kind)
	ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
		ui.Icon(icon).Style(s.Size(15), s.NoShrink(true), s.TextColor(color))
		ui.Text(parts.Operation(task.Kind)).Style(s.SingleLine(true))
	})
}

// versionLine draws one version with its own value as the tooltip, as the
// package tables do: the cell is one line and clips.
func versionLine(version string, color s.Color) {
	ui.Text(version).Style(s.SingleLine(true), s.Ellipsis("…"), s.TextColor(color)).Tooltip(version)
}

func versionCell(task tasks.Snapshot) {
	old, next := task.Version, task.NewVersion
	switch task.Kind {
	case tasks.KindUpdate:
		if old != "" && next != "" && old != next {
			// Two lines, one per version: the cell is as tall as the package cell
			// beside it anyway, and each version gets the whole column instead of
			// the pair sharing one line and losing its end.
			cell := ui.Column().Style(s.Gap(1)).Children(func() {
				ui.Text(old).Style(s.SingleLine(true), s.Ellipsis("…"), s.TextColor(s.Palette.TextMuted)).Tooltip(old)
				ui.Text("→ "+next).Style(s.SingleLine(true), s.Ellipsis("…"), s.TextColor(s.Palette.Accent)).Tooltip(next)
			})
			cell.Tooltip(old + " → " + next)
			return
		}
		if next == "" {
			next = old
		}
		versionLine(parts.OrDash(next), s.Palette.Text)
	case tasks.KindInstall:
		if next == "" {
			next = old
		}
		versionLine(parts.OrDash(next), s.Palette.Accent)
	default:
		versionLine(parts.OrDash(old), s.Palette.TextMuted)
	}
}

// statusBadge is the pill that says where a task is, its mark in the tone of
// its outcome.
func (v *View) statusBadge(state tasks.State) ui.Element {
	if state == tasks.StateRunning {
		return runningBadge()
	}
	icon := icons.Check()
	bg, fg := s.Palette.Success.Alpha(0.14), s.Palette.Success
	switch state {
	case tasks.StateQueued:
		icon, bg, fg = icons.Clock(), s.Palette.Surface, s.Palette.TextMuted
	case tasks.StateFailed:
		icon, bg, fg = icons.X(), s.Palette.Danger.Alpha(0.14), s.Palette.Danger
	case tasks.StateCancelled:
		icon, bg, fg = icons.Ban(), s.Palette.Warning.Alpha(0.16), s.Palette.Warning
	}
	return badgePill(icon, statusLabel(state), bg, fg)
}

// badgePill is a status pill: its mark and its word, in the colours that say
// what happened.
func badgePill(icon *ui.SVG, label string, bg, fg s.Color) ui.Element {
	pill := ui.Row().Style(
		s.Align(s.Center), s.Gap(4), s.AlignSelf(s.Center), s.NoShrink(true),
		s.FontSize(11), s.FontWeight(s.Medium),
		s.Padding(2, 8), s.Radius(12),
		s.Background(bg), s.TextColor(fg),
	)
	pill.Children(func() {
		ui.Icon(icon).Style(s.Size(11), s.NoShrink(true))
		ui.Text(label).Style(s.SingleLine(true), s.NoShrink(true))
	})
	return pill
}

// runningBadge is the accent status pill with a turning Loader icon. It builds
// the icon itself, because the pill's icon is static and this one has to keep
// moving.
func runningBadge() ui.Element {
	turn := ui.Loop(1200*time.Millisecond, ui.Linear)
	pill := ui.Row().Style(
		s.Align(s.Center), s.Gap(4), s.AlignSelf(s.Center), s.NoShrink(true),
		s.FontSize(11), s.FontWeight(s.Medium),
		s.Padding(2, 8), s.Radius(12),
		s.Background(s.Palette.Accent.Alpha(0.12)), s.TextColor(s.Palette.Accent),
		s.BorderWidth(1), s.BorderColor(s.Palette.Accent.Alpha(0.3)),
	)
	pill.Children(func() {
		ui.Icon(icons.Loader()).Style(
			s.Size(11), s.NoShrink(true),
			// A desktop that asks for less motion keeps the glyph still: the
			// preference is read in the binding, so it is followed.
			s.Rotate(func() float32 {
				if ui.Current().Preferences().ReduceMotion {
					return 0
				}
				return turn.Get() * 360
			}),
		)
		ui.Text(statusLabel(tasks.StateRunning)).Style(s.SingleLine(true), s.NoShrink(true))
	})
	return pill
}

// dockHeader is the dock's one row: what the console below is about, and the
// controls that act on it. It stays when the body is folded, so a folded dock
// still names its task and offers the press that opens it again.
func (v *View) dockHeader() {
	ui.DynamicOn(func() string { return v.chosen.Get() }, func(id string) {
		ui.Row().Style(
			s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center),
			s.Gap(8), s.Padding(0, 16),
		).Children(func() {
			if id == "" {
				ui.Text(locales.TasksConsole()).Style(
					s.FontSize(12.5), s.FontWeight(s.Semibold), s.NoShrink(true),
				)
				ui.Text(locales.TasksSelectTask()).Style(
					s.FontSize(11.5), s.TextColor(s.Palette.TextMuted),
					s.SingleLine(true), s.Grow(1), s.MinWidth(0),
				)
				return
			}
			// The header is remade when what it says of the task changes, not
			// when the task prints another line: the console follows those.
			ui.DynamicOn(func() tasks.Snapshot { return v.headerOf(id) }, func(task tasks.Snapshot) {
				ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
					v.headerContent(task)
				})
			})
		})
	})
}

// headerOf is the chosen task as the header's key: the snapshot without its
// output sequence, which the console follows instead.
func (v *View) headerOf(id string) tasks.Snapshot {
	task, ok := v.snapshot(id)
	if !ok {
		return tasks.Snapshot{ID: id}
	}
	task.OutputSeq = 0
	return task
}

func (v *View) headerContent(task tasks.Snapshot) {
	ui.Text(taskTitle(task)).Style(
		s.FontSize(12.5), s.FontWeight(s.Semibold), s.SingleLine(true), s.NoShrink(true),
	)
	v.statusBadge(task.State)
	if message := parts.TaskMessage(task); message != "" {
		text := ui.Text(message).Style(s.FontSize(11.5), s.SingleLine(true), s.Grow(1), s.MinWidth(0))
		if task.State == tasks.StateFailed {
			text.Style(s.TextColor(s.Palette.Danger))
		} else {
			text.Style(s.TextColor(s.Palette.TextMuted))
		}
		text.Tooltip(message)
	} else {
		if took := taskDuration(task); took != "" {
			if task.State == tasks.StateRunning {
				// A running task's duration counts on via the shared clock,
				// independent of Reduce Motion.
				ui.Text(func() string { v.clock.Get(); return taskDuration(task) }).Style(
					s.FontSize(11.5), s.TextColor(s.Palette.TextMuted), s.NoShrink(true),
				)
			} else {
				ui.Text(took).Style(s.FontSize(11.5), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
			}
		}
		ui.Spacer()
	}
	v.copyCommand(task)
	v.panelActions(task)
	v.consoleToggle()
}

// consoleToggle folds the body away and opens it again: the dock's own control,
// beside the one the title bar carries.
func (v *View) consoleToggle() {
	// The body sits above the header, so folding it moves the dock's top edge
	// down and opening it moves the edge up: the chevron points where the edge
	// is about to go.
	open := v.Console.Open
	ui.Show(func() bool { return open.Get() }, func() {
		kit.IconButton(kit.IconButtonOptions{
			Palette: v.Palette, Icon: icons.ChevronDown(),
			Label: locales.TasksConsoleHide(), OnClick: v.Console.Toggle,
		})
	}, func() {
		kit.IconButton(kit.IconButtonOptions{
			Palette: v.Palette, Icon: icons.ChevronUp(),
			Label: locales.TasksConsoleShow(), OnClick: v.Console.Toggle,
		})
	})
}

// panelActions is the one control a task's state offers: cancel while it runs,
// retry when it failed or was cancelled. A state with neither builds nothing at
// all — an empty slot would still take the gaps either side of it, and the
// header would show a wider space after the copy button than between the rest.
func (v *View) panelActions(task tasks.Snapshot) {
	switch task.State {
	case tasks.StateQueued, tasks.StateRunning:
		cancel := kit.IconButton(kit.IconButtonOptions{
			Palette: v.Palette, Icon: icons.X(), Label: locales.TasksCancel(),
			OnClick: func() {
				if v.OnCancel != nil {
					v.OnCancel(task)
				}
			},
		})
		cancel.Style(s.TextColor(s.Palette.Danger))
	case tasks.StateFailed, tasks.StateCancelled:
		busy := func() bool { return v.busy(task) }
		slot := parts.ActionSlot()
		slot.Children(func() {
			retry := kit.IconButton(kit.IconButtonOptions{
				Palette: v.Palette, Icon: icons.RefreshCw(), Label: locales.TasksRetry(),
			})
			retry.OnClick(func() {
				if busy() || v.OnRetry == nil {
					return
				}
				v.OnRetry(task, flight.OriginOf(retry))
			})
			retry.Disabled(busy)
		})
		// The reason hangs on the wrapper: a disabled element's own tip would
		// not show.
		slot.Tooltip(func() string {
			if busy() {
				return locales.ActionWorking()
			}
			return ""
		})
	}
}

// copyCommand copies what the task ran. The command is not drawn beside the log:
// the task's row in the table already carries it, and a line of it above the
// output was one more thing to read before the lines that matter.
func (v *View) copyCommand(task tasks.Snapshot) {
	if task.Command == "" {
		return
	}
	c := ui.Current()
	kit.IconButton(kit.IconButtonOptions{
		Palette: v.Palette, Icon: icons.Copy(), Label: locales.CommonCopyCommand(),
		OnClick: func() {
			c.WriteClipboard(task.Command)
			c.Toast(locales.ToastCommandCopied())
		},
	})
}

// consoleSig is what decides the console's shape: which task's console it is,
// and whether that task has run yet.
type consoleSig struct {
	ID    string
	State tasks.State
}

// consoleBody is the dock's body: the output of the chosen task.
func (v *View) consoleBody() {
	ui.DynamicOn(func() consoleSig {
		id := v.chosen.Get()
		if id == "" {
			return consoleSig{}
		}
		task, ok := v.snapshot(id)
		if !ok {
			return consoleSig{ID: id}
		}
		return consoleSig{ID: id, State: task.State}
	}, func(sig consoleSig) {
		if sig.ID == "" {
			consoleNote(locales.TasksSelectTask())
			return
		}
		if sig.State == tasks.StateQueued {
			consoleNote(locales.TasksQueuedHint())
			return
		}
		v.outputBody(sig.ID)
	})
}

// outputBody is the console's output, or the note that says why there is none.
// The column is selectable, so every line is one selection: a drag across lines
// copies them together, which a Selectable per line could not do — each line
// would be its own selection.
func (v *View) outputBody(id string) {
	column := ui.Column().Selectable()
	// No right inset: the console's scrollbar sits on the dock's edge, and the
	// rows keep the text clear of it instead.
	column.Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0), s.Padding(0, 0, 8, 8))
	column.Children(func() {
		// A console kept on screen while a newer sequence loads stays: only a
		// console that has nothing of this task yet says it is loading.
		ui.Show(func() bool {
			return v.outputID.Get() != id || v.loading.Get() && len(v.lines.Get()) == 0
		}, func() {
			consoleNote(locales.TasksOutputLoading())
		}, func() {
			ui.Show(func() bool { return len(v.lines.Get()) == 0 }, func() {
				consoleNote(locales.TasksNoOutput())
			}, func() {
				v.outputLog()
			})
		})

		// Over the log's top corner rather than in a row of its own: a bar above
		// the output would take a line of it, and the log is the reason the dock
		// is open. The same inset the header's controls keep, so the two columns
		// of buttons line up on their trailing edge; down from the divider so it
		// does not sit on the line.
		c := ui.Current()
		copied := kit.IconButton(kit.IconButtonOptions{
			Palette: v.Palette, Icon: icons.Copy(), Label: locales.CommonCopyOutput(),
			OnClick: func() {
				c.WriteClipboard(v.outputText())
				c.Toast(locales.ToastOutputCopied())
			},
		})
		copied.Style(s.Position(s.Absolute), s.Top(4), s.Right(16))
	})
}

// outputLog is the console's lines, each with its SGR colours kept, following
// the end as a log does.
func (v *View) outputLog() {
	ui.Show(v.truncated, func() {
		ui.Text(locales.TasksOutputTruncated()).Style(
			s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.Padding(0, 0, 4, 8),
		)
	})
	log := ui.List(v.lines, func(line outputLine) int { return line.Index }, func(line outputLine, _ ui.ListRow) {
		ui.Box().Style(s.Width(s.Fill), s.Padding(2, 8)).Children(func() {
			ui.Spans(func() []ui.Span {
				return ansi.Spans(line.Text, ui.Current().Theme())
			}).Style(
				s.Font(terminalFont), s.FontSize(11.5), s.TextColor(s.Palette.Text.Alpha(0.9)),
			)
		})
	})
	log.FollowEnd()
	log.Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0))
}

// outputText is the console as the clipboard gets it: every line, without the
// terminal's escape sequences.
func (v *View) outputText() string {
	lines := v.lines.Peek()
	out := make([]string, len(lines))
	for i, line := range lines {
		out[i] = ansi.Plain(line.Text)
	}
	return strings.Join(out, "\n")
}

func consoleNote(text string) {
	ui.Column().Style(
		s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Padding(12),
	).Children(func() {
		ui.Text(text).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	})
}

func taskTitle(task tasks.Snapshot) string {
	return parts.Operation(task.Kind) + " · " + task.Package
}

// taskDuration is how long a task ran, or has been running: a running task
// counts to now, which the binding that shows it keeps asking for.
func taskDuration(task tasks.Snapshot) string {
	if task.StartedAt.IsZero() {
		return ""
	}
	end := task.FinishedAt
	if end.IsZero() {
		if task.State != tasks.StateRunning {
			return ""
		}
		end = time.Now()
	}
	if end.Before(task.StartedAt) {
		return ""
	}
	return tookLabel(end.Sub(task.StartedAt))
}

// tookLabel is a span of time as short as the column that holds it: seconds
// under a minute, minutes under an hour, and hours above that. The minutes of an
// hour and the seconds of a minute are dropped when they are zero.
func tookLabel(d time.Duration) string {
	seconds := int(d / time.Second)
	switch {
	case seconds < 60:
		return locales.DurationSeconds(seconds)
	case seconds < 3600:
		return locales.DurationMinutes(seconds/60, seconds%60)
	default:
		return locales.DurationHours(seconds/3600, (seconds%3600)/60)
	}
}

func statusLabel(state tasks.State) string {
	switch state {
	case tasks.StateQueued:
		return locales.TasksStatusQueued()
	case tasks.StateRunning:
		return locales.TasksStatusRunning()
	case tasks.StateFailed:
		return locales.TasksStatusFailed()
	case tasks.StateCancelled:
		return locales.TasksStatusCancelled()
	default:
		return locales.TasksStatusCompleted()
	}
}

func taskKind(kind tasks.Kind) (*ui.SVG, s.Color) {
	switch kind {
	case tasks.KindInstall:
		return icons.Download(), s.Palette.Success
	case tasks.KindUninstall:
		return icons.Trash(), s.Palette.Danger
	default:
		return icons.CircleArrowUp(), s.Palette.Accent
	}
}

// BeginOutput decides whether the selected task's console needs a fetch. It
// keeps an already displayed console in place while a newer sequence loads, and
// folds updates that arrive during a fetch into outputWanted.
func (v *View) BeginOutput(id string, seq int) (request int, fetch bool) {
	v.ensure()
	if v.outputFor != id {
		v.outputFor = id
		v.outputSeq = 0
		v.outputWanted = seq
		v.outputReady = false
		v.outputLoading = true
		v.outputRequest++
		v.outputID.Set(id)
		v.lines.Set(nil)
		v.truncated.Set(false)
		v.loading.Set(true)
		return v.outputRequest, true
	}
	if seq > v.outputWanted {
		v.outputWanted = seq
	}
	if v.outputLoading {
		return v.outputRequest, false
	}
	if v.outputReady && v.outputSeq >= v.outputWanted {
		return v.outputRequest, false
	}
	v.outputLoading = true
	v.outputRequest++
	v.loading.Set(true)
	return v.outputRequest, true
}

// FinishOutput installs a fetch's result. It reports false for a completion
// that no longer belongs to the selected task or request, and asks for another
// fetch when newer output arrived while this one was loading.
func (v *View) FinishOutput(id string, request int, output tasks.Output) (reload bool) {
	if v.outputFor != id || v.outputRequest != request {
		return false
	}
	v.ensure()
	v.outputSeq = output.Seq
	v.outputReady = true
	v.outputLoading = false
	v.outputID.Set(id)
	v.lines.Set(outputLines(output.Lines))
	v.truncated.Set(output.Truncated)
	v.loading.Set(false)
	return v.outputWanted > v.outputSeq
}

// outputLines turns a console's lines into the log's keyed rows.
func outputLines(lines []tasks.Line) []outputLine {
	out := make([]outputLine, len(lines))
	for i, line := range lines {
		out[i] = outputLine{Index: i, Text: line.Text}
	}
	return out
}
