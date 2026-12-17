// Package list is the installed and outdated page: a filterable, sortable,
// multi-selectable table over the shared package inventory.
package list

import (
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/RUBisco0211/unipac/source/backend/core/manager"
	"github.com/RUBisco0211/unipac/source/locales"
	"github.com/RUBisco0211/unipac/source/views/flight"
	"github.com/RUBisco0211/unipac/source/views/inventory"
	"github.com/RUBisco0211/unipac/source/views/kit"
	"github.com/RUBisco0211/unipac/source/views/parts"
	"github.com/RUBisco0211/unipac/source/views/uiassets/icons"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// View renders a filterable, sortable, multi-selectable table of the shared
// inventory. The same type backs the installed and the outdated page.
//
// It is a retained view: Build runs once, and everything below the wiring is
// signals — the query, the manager filter, the sort, the choice, and the
// dialogs — which the elements built here follow. Nothing is reread frame by
// frame, and nothing polls.
type View struct {
	// Exported fields are the page's wiring, set once by the window shell;
	// everything below them is the page's own state.

	Data *inventory.Data
	// OutdatedOnly restricts the table to packages with a newer version.
	OutdatedOnly bool
	// AllowRemove keeps uninstall off the outdated page, where the only
	// meaningful action is updating.
	AllowRemove  bool
	OnRefresh    func()
	OnUpdate     func(manager.Package, flight.Origin)
	OnRemove     func(manager.Package, flight.Origin)
	OnBulkUpdate func([]manager.Package, flight.Origin)
	OnBulkRemove func([]manager.Package, flight.Origin)
	// OnDetail asks for a package's own page: its description, page, publisher
	// and location, read from the manager's tool and its registry. The answer
	// comes back through SetDetail.
	OnDetail func(manager.Package)
	// OnOpenURL opens a web address in the browser, and OnReveal shows a path in
	// the file manager.
	OnOpenURL func(string)
	OnReveal  func(string)
	// Page is the package page the table opens in a dialog.
	Page parts.PackagePage

	// pal and ctx are what Build was given, kept for the elements made later in
	// the page — a cell as its row mounts, a dialog as it opens.
	pal kit.Palette
	ctx *ui.Context
	// signals is the inventory's reactive face, read in bindings rather than in
	// this body: a scan, a running task or a changed manager list wakes what
	// shows it.
	signals inventory.Signals

	// query is the search text, sortOrder the column the table sorts by, and
	// chosen the keys of the packages the bulk actions act on.
	query     *ui.Signal[string]
	sortOrder *ui.Signal[ui.SortOrder]
	chosen    *ui.Set[string]
	// managers is the manager filter: the IDs the user chose, nil for all of
	// them. A manager enabled later joins the page by itself.
	managers     *ui.Signal[[]string]
	managersOpen *ui.Signal[bool]
	// uninstallOpen and uninstallTarget are the row's confirmation; bulkOpen
	// and bulkTargets are the bar's.
	uninstallOpen   *ui.Signal[bool]
	uninstallTarget *ui.Signal[manager.Package]
	bulkOpen        *ui.Signal[bool]
	bulkTargets     *ui.Signal[[]manager.Package]

	// enabled, selected, rows, counts, mode and refreshError are derived from
	// the above and the inventory: what the page shows follows them.
	enabled  *ui.Memo[[]string]
	selected *ui.Memo[[]string]
	rows     *ui.Memo[[]manager.Package]
	counts   *ui.Memo[managerCount]
	mode     *ui.Memo[bodyMode]
	// hasPackage tells whether the package page has a package, which is what
	// makes its dialog.
	hasPackage   *ui.Memo[bool]
	refreshError *ui.Memo[string]
	// table is the table the body last made, which a test scrolls and asks what
	// it shows; it goes with the body when the page has no rows to show.
	table *ui.TableElement[manager.Package, string]
}

// Build makes the page. It runs once, inside the window's view; pal is the
// wash's palette, which the shell used for the window before making the page.
func (l *View) Build(pal kit.Palette) {
	l.setup(pal)
	ui.Column().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0)).Children(func() {
		// The page inset the toolbar and the table both start from.
		ui.Column().Style(s.NoShrink(true), s.Gap(10), s.Padding(12, 16)).Children(func() {
			l.toolbar()
			ui.Show(func() bool { return l.refreshError.Get() != "" }, func() {
				ui.Text(l.refreshError).Style(s.FontSize(12), s.TextColor(pal.Danger))
			})
		})
		// The bar is painted on the body's own box, so it spans the table and
		// takes no room: nothing moves when a refresh starts or stops.
		body := ui.Column().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0))
		body.Children(func() { l.body() })
		ui.Watch(l.signals.Refreshing.Get, func(on, _ bool) {
			if on {
				parts.LoadingBar(body)
				return
			}
			body.Draw(nil)
		})
	})
	l.uninstallDialog()
	l.bulkDialog()
	// The package page draws its dialog once a package has been opened, and
	// the element that shows it is made here: hasPackage wakes as the page
	// opens, and stays true afterwards, so the dialog stays mounted to close
	// with its transition.
	ui.DynamicOn(l.hasPackage.Get, func(bool) {
		l.Page.Build(parts.PackagePageOptions{Palette: pal, OnOpenURL: l.OnOpenURL, OnReveal: l.OnReveal, ShowLocation: true})
	})
}

// setup makes the page's state: its signals, and what it derives from them. A
// body may make a signal, whose value it gives; it writes none. It runs again
// when the window remakes its shell, as another wash does, and keeps what the
// first run made so that the page shows the same filter and choice.
func (l *View) setup(pal kit.Palette) {
	l.pal = pal
	l.ctx = ui.Current()
	l.signals = l.Data.Bind()
	if l.query == nil {
		l.query = ui.NewSignal("")
		l.sortOrder = ui.NewSignal(ui.SortOrder{Column: "name"})
		l.chosen = ui.NewSet[string]()
		l.managers = ui.NewSignalFunc([]string(nil), sameManagerFilter)
		l.managersOpen = ui.NewSignal(false)
		l.uninstallOpen = ui.NewSignal(false)
		l.uninstallTarget = ui.NewSignalFunc(manager.Package{}, nil)
		l.bulkOpen = ui.NewSignal(false)
		l.bulkTargets = ui.NewSignalFunc([]manager.Package(nil), nil)
	}

	// The package page keeps its own dialog state; it is made here so that
	// hasPackage can follow it before the dialog exists.
	if l.Page.Open == nil {
		l.Page.Open = ui.NewSignal(false)
	}
	// Derived memos and the pruning watch belong to the mounted view owner, so
	// recreate them on each mount while keeping the input signals above.
	l.enabled = ui.NewMemoFunc(l.enabledManagers, sameStrings)
	l.selected = ui.NewMemoFunc(l.filterSelection, sameStrings)
	l.rows = ui.NewMemoFunc(l.computeRows, samePackages)
	l.counts = ui.NewMemoFunc(l.managerCounts, sameCounts)
	l.refreshError = ui.NewMemo(l.refreshErrorText)
	l.mode = ui.NewMemo(l.bodyMode)
	l.hasPackage = ui.NewMemo(l.packageShowing)
	// A package the page stops showing leaves the choice, so a bulk action
	// never touches a row the user cannot see.
	ui.WatchFunc(l.rows.Get, l.pruneSelection, samePackages)
}

// sameStrings and samePackages compare the slices the page's signals hold, so
// that setting the same values again wakes nothing.
func sameStrings(a, b []string) bool { return slices.Equal(a, b) }

func sameManagerFilter(a, b []string) bool {
	return (a == nil) == (b == nil) && slices.Equal(a, b)
}

func samePackages(a, b []manager.Package) bool { return slices.Equal(a, b) }

// enabledManagers names the managers UniPac uses, in the inventory's order.
func (l *View) enabledManagers() []string {
	l.signals.ManagersVersion.Get()
	out := make([]string, 0, len(l.Data.Managers))
	for _, info := range l.Data.Managers {
		if info.Enabled {
			out = append(out, info.ID)
		}
	}
	return out
}

// filterSelection is the manager filter as it applies: nil means every enabled
// manager, an empty non-nil slice means none selected, and otherwise the chosen
// managers that are still enabled (resetting to every enabled manager if all
// chosen ones were turned off).
func (l *View) filterSelection() []string {
	enabled := l.enabled.Get()
	chosen := l.managers.Get()
	if chosen == nil {
		return enabled
	}
	if len(chosen) == 0 {
		return nil
	}
	kept := make([]string, 0, len(chosen))
	for _, id := range chosen {
		if slices.Contains(enabled, id) {
			kept = append(kept, id)
		}
	}
	if len(kept) == 0 {
		return enabled
	}
	slices.Sort(kept)
	return kept
}

// setManager adds a manager to the filter or takes it out.
func (l *View) setManager(id string, on bool) {
	current := l.selected.Peek()
	next := make([]string, 0, len(current)+1)
	for _, chosen := range current {
		if chosen != id {
			next = append(next, chosen)
		}
	}
	if on {
		next = append(next, id)
	}
	enabled := l.enabled.Peek()
	if on && len(enabled) > 0 && len(next) == len(enabled) {
		l.managers.Set(nil)
		return
	}
	slices.Sort(next)
	l.managers.Set(next)
}

// setAllManagers selects every manager or, unchecked, none of them.
func (l *View) setAllManagers(on bool) {
	if on {
		l.managers.Set(nil)
		return
	}
	l.managers.Set([]string{})
}

// computeRows is the page's rows: what the inventory holds, in this page's
// scope, under the manager filter and the query, in the sort's order.
func (l *View) computeRows() []manager.Package {
	l.signals.Version.Get()
	filter := l.selected.Get()
	query := l.query.Get()
	order := l.sortOrder.Get()
	rows := make([]manager.Package, 0, len(l.Data.Rows))
	for _, pkg := range l.Data.Rows {
		if l.OutdatedOnly && !pkg.Outdated {
			continue
		}
		if !slices.Contains(filter, pkg.Manager) {
			continue
		}
		if !inventory.Matches(pkg, query) {
			continue
		}
		rows = append(rows, pkg)
	}
	l.sortRows(rows, order)
	return rows
}

// sortRows sorts rows as order says. A column the page does not sort by sorts
// by name, and a tie between managers by name too, so the order is total.
func (l *View) sortRows(rows []manager.Package, order ui.SortOrder) {
	slices.SortStableFunc(rows, func(a, b manager.Package) int {
		var cmp int
		switch order.Column {
		case "manager":
			cmp = strings.Compare(
				strings.ToLower(l.Data.Name(a.Manager)),
				strings.ToLower(l.Data.Name(b.Manager)),
			)
		default:
			cmp = strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
		}
		if cmp == 0 {
			cmp = strings.Compare(a.Name, b.Name)
		}
		if order.Descending {
			return -cmp
		}
		return cmp
	})
}

// pruneSelection drops the keys the page stopped showing from the choice.
func (l *View) pruneSelection(rows, _ []manager.Package) {
	visible := make(map[string]struct{}, len(rows))
	for _, pkg := range rows {
		visible[inventory.Key(pkg)] = struct{}{}
	}
	for _, key := range l.chosen.PeekKeys() {
		if _, shown := visible[key]; !shown {
			l.chosen.Delete(key)
		}
	}
}

// chosenRows are the packages the bulk actions act on: the chosen ones the
// page shows, so nothing hidden is acted on. It reads the choice of each row it
// looks at, so the bar follows the ticks and not another row's.
func (l *View) chosenRows(rows []manager.Package) []manager.Package {
	out := make([]manager.Package, 0, len(rows))
	for _, pkg := range rows {
		if l.chosen.Has(inventory.Key(pkg)) {
			out = append(out, pkg)
		}
	}
	return out
}

// bulkPackages are the chosen packages an action can act on: only packages that
// are outdated for an update, and for either only ones nothing is running for.
func (l *View) bulkPackages(update bool) []manager.Package {
	// The rows memo holds still for a task starting or ending, so the running
	// operations and the capabilities are followed here.
	l.signals.Version.Get()
	chosen := l.chosenRows(l.rows.Get())
	out := make([]manager.Package, 0, len(chosen))
	for _, pkg := range chosen {
		if l.Data.Running(pkg) != "" {
			continue
		}
		if update && !(pkg.Outdated && l.Data.Capabilities(pkg.Manager).Update) {
			continue
		}
		out = append(out, pkg)
	}
	return out
}

// managerCount is what each manager contributes to the page, and the total,
// which the filter shows beside each name.
type managerCount struct {
	by    map[string]int
	total int
}

// sameCounts compares two counts, so that a filter opened again shows what
// changed and nothing else.
func sameCounts(a, b managerCount) bool {
	return a.total == b.total && maps.Equal(a.by, b.by)
}

// managerCounts counts what each manager contributes to the page as filtered by
// its own scope and the query, ignoring the manager filter being chosen.
func (l *View) managerCounts() managerCount {
	l.signals.Version.Get()
	query := l.query.Get()
	count := managerCount{by: make(map[string]int, len(l.Data.Managers))}
	for _, pkg := range l.Data.Rows {
		if l.OutdatedOnly && !pkg.Outdated {
			continue
		}
		if !inventory.Matches(pkg, query) || !l.Data.Enabled(pkg.Manager) {
			continue
		}
		count.by[pkg.Manager]++
		count.total++
	}
	return count
}

// refreshErrorText is the last scan's failure, worded for the page, and empty
// when there is none.
func (l *View) refreshErrorText() string {
	message := l.signals.RefreshError.Get()
	if message == "" {
		return ""
	}
	return locales.PackagesRefreshError(message)
}

// packageShowing reports whether the package page holds a package, following
// the dialog's own state so that opening it the first time makes the dialog.
func (l *View) packageShowing() bool {
	l.Page.Open.Get()
	_, showing := l.Page.Pkg()
	return showing
}

// bodyMode is what the page's body shows in place of the table.
type bodyMode int

const (
	// rowsBody is the table itself.
	rowsBody bodyMode = iota
	// errorBody says the inventory could not be read.
	errorBody
	// scanningBody says the first scan is running.
	scanningBody
	// emptyBody says the page holds nothing.
	emptyBody
)

// bodyMode picks what the body shows: an error, a first scan, an empty page, or
// the table.
func (l *View) bodyMode() bodyMode {
	l.signals.Version.Get()
	rows := l.rows.Get()
	switch {
	case l.Data.LoadErr != nil:
		return errorBody
	case l.signals.Refreshing.Get() && len(rows) == 0:
		return scanningBody
	case len(rows) == 0:
		return emptyBody
	}
	return rowsBody
}

// actionsColumn is the column the row's buttons are built in: the checkbox and
// the shared fields come first.
var actionsColumn = packageColumn + len(parts.Fields())

// selectColumnWidth is the width of the checkbox column.
const selectColumnWidth = 36

// selectColumn is the column of the box that chooses a row for the bulk
// actions, and packageColumn the column of the package's own field.
const (
	selectColumn  = 0
	packageColumn = 1
	// managerField is the shared field of the manager's name, which its
	// column centers.
	managerField = 3
)

// columns are the table's: the row's checkbox, the shared package fields, then
// the row's actions.
func (l *View) columns() []ui.TableColumn {
	columns := make([]ui.TableColumn, 0, len(parts.Fields())+2)
	columns = append(columns, ui.TableColumn{ID: "select", Width: selectColumnWidth, Fixed: true, Align: s.Center})
	columns = append(columns, parts.Fields()...)
	return append(columns, ui.TableColumn{
		Title: locales.TableActions(), ID: "actions", Width: 88, Fixed: true, Align: s.Center,
	})
}

// toolbar is the page's bar: the query, the manager filter, a refresh, and the
// bulk actions.
func (l *View) toolbar() {
	pal := l.pal
	ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Align(s.End), s.Gap(8)).Children(func() {
		field := kit.TextField(kit.TextFieldOptions{
			Palette:     pal,
			Value:       l.query,
			Icon:        icons.Search(),
			Placeholder: locales.PackagesSearchPlaceholder(),
			Label:       locales.PackagesSearchPlaceholder(),
			Width:       340,
		})
		parts.SearchField(field, l.query)

		l.managerFilter()

		refresh := kit.IconButton(kit.IconButtonOptions{
			Palette: pal,
			Icon:    icons.RefreshCw(),
			Label:   locales.CommonRefresh(),
			OnClick: func() {
				if l.OnRefresh != nil {
					l.OnRefresh()
				}
			},
		})
		refresh.Disabled(l.signals.Refreshing)

		l.bulkActions()
	})
}

// managerFilter is the multi-select manager filter: a button naming the filter
// now, over a panel of the managers with what each contributes.
func (l *View) managerFilter() {
	pal := l.pal
	trigger := kit.DropdownButton(kit.DropdownButtonOptions{
		Palette: pal,
		Label:   func() string { return l.managerLabel(l.enabled.Get(), l.selected.Get()) },
		Title:   locales.SearchManagers(),
		Open:    l.managersOpen,
	})
	kit.Popover(trigger, kit.PopoverOptions{Palette: pal, Open: l.managersOpen}, func(panel ui.Element) {
		ui.Dynamic(func() {
			l.signals.ManagersVersion.Get()
			counts := l.counts.Get()
			enabled := l.enabled.Peek()
			selected := l.selected.Peek()
			ui.Column().Style(s.Gap(1), s.MinWidth(190)).Children(func() {
				kit.PopoverHeader(pal, locales.SearchManagers())
				all := ui.NewSignal(len(enabled) > 0 && len(selected) == len(enabled))
				perBox := make(map[string]*ui.Signal[bool], len(enabled))
				syncBoxes := func() {
					en := l.enabled.Peek()
					sel := l.selected.Peek()
					all.Set(len(en) > 0 && len(sel) == len(en))
					for id, sig := range perBox {
						sig.Set(slices.Contains(sel, id))
					}
				}
				kit.PopoverCheckRow(pal, all, locales.PackagesAllManagers()+" ("+strconv.Itoa(counts.total)+")").OnChange(func() {
					l.setAllManagers(all.Peek())
					syncBoxes()
				})
				for _, info := range l.Data.Managers {
					if !info.Enabled {
						continue
					}
					id := info.ID
					on := ui.NewSignal(slices.Contains(selected, id))
					perBox[id] = on
					kit.PopoverCheckRow(pal, on, info.Name+" ("+strconv.Itoa(counts.by[id])+")").OnChange(func() {
						l.setManager(id, on.Peek())
						syncBoxes()
					})
				}
			})
		})
	})
}

// managerLabel names the current filter in the trigger.
func (l *View) managerLabel(enabled, selected []string) string {
	switch {
	case len(enabled) > 0 && len(selected) == len(enabled):
		return locales.PackagesAllManagers()
	case len(selected) == 1:
		return l.Data.Name(selected[0])
	default:
		return locales.ManagerCount(len(selected))
	}
}

// bulkActions are the bar's two actions. They stay in the bar without a
// selection, disabled: a toolbar that grows two buttons when a row is chosen
// moves everything beside them, and the user cannot see what is possible before
// choosing.
func (l *View) bulkActions() {
	pal := l.pal
	// Only packages that can actually be updated go to the manager: a mixed
	// selection would otherwise update what is already current.
	updatable := ui.NewMemoFunc(func() []manager.Package { return l.bulkPackages(true) }, samePackages)
	removable := ui.NewMemoFunc(func() []manager.Package { return l.bulkPackages(false) }, samePackages)

	l.actionButton(icons.CircleArrowUp(), locales.PackagesBulkUpdate(), canAct(updatable), l.updateRefusal, func(el ui.Element) {
		if l.OnBulkUpdate != nil {
			l.OnBulkUpdate(updatable.Peek(), flight.OriginOf(el))
		}
	})
	if !l.AllowRemove {
		return
	}
	remove := l.actionButton(icons.Trash(), locales.PackagesBulkUninstall(), canAct(removable), l.removeRefusal, func(ui.Element) {
		targets := removable.Peek()
		if len(targets) == 0 {
			return
		}
		l.bulkTargets.Set(targets)
		l.bulkOpen.Set(true)
	})
	remove.Style(s.TextColor(pal.Danger))
}

// canAct reports whether a bulk action has anything to act on, which is what
// enables its button.
func canAct(targets *ui.Memo[[]manager.Package]) func() bool {
	return func() bool { return len(targets.Get()) > 0 }
}

// actionButton is an icon button of a row or of the bar: disabled while it has
// nothing it can act on, with a tip that says why. The tip hangs on the slot
// around the button rather than on the button, so that a disabled button, which
// is the one that needs the reason, shows it: a tip on the button itself would
// be the inner one.
func (l *View) actionButton(icon *ui.SVG, label string, enabled func() bool, reason func() string, onClick func(el ui.Element)) ui.Element {
	slot := parts.ActionSlot()
	var button ui.Element
	slot.Children(func() {
		button = kit.IconButton(kit.IconButtonOptions{
			Palette: l.pal,
			Icon:    icon,
			OnClick: func() {
				if enabled() {
					onClick(button)
				}
			},
		})
		// The button names itself for assistive technology, and the slot
		// carries the tip: kit gives a labeled icon button one of its own,
		// which would win as the inner one.
		button.Label(label)
		// Disabled is true while the button is off, which is while it has
		// nothing it can act on.
		button.Disabled(func() bool { return !enabled() })
	})
	slot.Tooltip(func() string {
		if enabled() {
			return label
		}
		return reason()
	})
	return button
}

// allManagersOff reports whether every package belongs to a manager that is
// turned off, which is why none of them can be updated.
func (l *View) allManagersOff(pkgs []manager.Package) bool {
	if len(pkgs) == 0 {
		return false
	}
	for _, pkg := range pkgs {
		if l.Data.Enabled(pkg.Manager) {
			return false
		}
	}
	return true
}

// updateRefusal says why the bulk update cannot run, for the tip that explains
// the disabled button.
func (l *View) updateRefusal() string {
	chosen := l.chosenRows(l.rows.Get())
	switch {
	case len(chosen) == 0:
		return locales.ActionSelectPackages()
	case l.allManagersOff(chosen):
		return locales.ActionManagerOff()
	case l.Data.AnyRunning(chosen):
		return locales.ActionWorking()
	default:
		return locales.ActionUpToDate()
	}
}

// removeRefusal says why the bulk uninstall cannot run.
func (l *View) removeRefusal() string {
	if len(l.chosenRows(l.rows.Get())) == 0 {
		return locales.ActionSelectPackages()
	}
	return locales.ActionWorking()
}

// body is the table, or what stands in for it: an error, a first scan, or an
// empty page.
func (l *View) body() {
	ui.DynamicOn(func() bodyMode { return l.mode.Get() }, func(mode bodyMode) {
		switch mode {
		case errorBody:
			parts.Placeholder(func() string {
				return locales.PackagesLoadError(l.signals.LoadError.Get())
			})
		case scanningBody:
			// Nothing cached yet: say what is happening instead of claiming the
			// inventory is empty.
			parts.Placeholder(locales.PackagesScanning())
		case emptyBody:
			if l.OutdatedOnly {
				parts.Placeholder(locales.OutdatedEmpty())
				return
			}
			parts.Placeholder(locales.PackagesEmpty())
		default:
			l.tableBody()
		}
	})
}

// tableBody is the table itself, in the page's own inset.
func (l *View) tableBody() {
	ui.Column().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Padding(0, 12, 8, 12)).Children(func() {
		tb := kit.Table(l.rows, inventory.Key, kit.TableOptions[manager.Package, string]{
			Palette:   l.pal,
			Columns:   l.columns(),
			Cell:      l.cell,
			RowHeight: 54,
			Label:     locales.NavPackages(),
			Round:     true,
		})
		tb.Sort(l.sortOrder).
			SelectMany(l.chosen).
			RowLabel(func(pkg manager.Package) string { return pkg.Name }).
			// A click on the row opens its page (the cells carry that), and
			// Return or a double click on the row the keyboard is on does too:
			// the checkboxes are what the bulk actions act on, and a click
			// never changes them.
			OnActivate(l.open).
			// A right click keeps the rows chosen as they are, for the menu to
			// act on the row it landed on.
			MenuKeepsSelection().
			// Rows move when a column sorts them: keeping the offset, rather
			// than the item at the top, stops the table from scrolling along
			// with it to wherever the sort puts it.
			KeepOffset(true).
			CellMenu(func(m *ui.Menu, pkg manager.Package, _ int) { l.rowMenu(m, pkg) }).
			HeaderCell(l.headerCell)
		l.table = tb
	})
}

// headerCell fills the header of the checkbox column with the box that chooses
// every row shown, and the package header with the selection's count, where the
// user looks after ticking rows.
func (l *View) headerCell(cell ui.Element, col int) {
	switch col {
	case selectColumn:
		cell.Style(s.Gap(0), s.Padding(0), s.Justify(s.Center), s.Align(s.Center))
		cell.Children(func() { l.selectAllBox() })
	case packageColumn:
		cell.Children(func() {
			ui.Show(func() bool { return len(l.chosenRows(l.rows.Get())) > 0 }, func() {
				kit.BadgeFunc(l.pal, kit.BadgeNeutral, func() string {
					rows := l.rows.Get()
					return locales.CommonSelectionCount(len(l.chosenRows(rows)), len(rows))
				})
			})
		})
	}
}

// selectAllBox is the header's box: ticking it chooses every row shown, and it
// follows the choice, so that ticking the last row by hand ticks it too.
func (l *View) selectAllBox() ui.Element {
	all := ui.NewSignal(l.allChosenNow())
	ui.Watch(all.Get, func(v, _ bool) {
		// The box follows the choice as well as driving it, so it acts only
		// when the choice does not already say what it shows: otherwise
		// unticking one row would clear them all as the box unticked itself.
		if v != l.allChosenNow() {
			l.toggleAll(v)
		}
	})
	ui.Watch(l.allChosen, func(v, _ bool) { all.Set(v) })
	return kit.Checkbox(l.pal, all, "").Label(locales.PackagesSelectAll())
}

// allChosen reports whether every row the page shows is chosen, following the
// rows and the choice: the header's box is ticked while it is true.
func (l *View) allChosen() bool {
	rows := l.rows.Get()
	if len(rows) == 0 {
		return false
	}
	for _, pkg := range rows {
		if !l.chosen.Has(inventory.Key(pkg)) {
			return false
		}
	}
	return true
}

// allChosenNow is allChosen read once, for the box's starting value.
func (l *View) allChosenNow() bool {
	rows := l.rows.Peek()
	if len(rows) == 0 {
		return false
	}
	for _, pkg := range rows {
		if !l.chosen.PeekHas(inventory.Key(pkg)) {
			return false
		}
	}
	return true
}

// toggleAll chooses every row the page shows, or takes them all out.
func (l *View) toggleAll(on bool) {
	for _, pkg := range l.rows.Peek() {
		l.chosen.Set(inventory.Key(pkg), on)
	}
}

// followedSignal is the signal a box that shows a choice needs: it follows
// follow, so that a select-all or Cmd+A ticks it, and writes what the user
// clicked back through set. The page's choice lives in its own set, so the box
// cannot hold it directly.
func followedSignal(initial bool, follow func() bool, set func(bool)) *ui.Signal[bool] {
	on := ui.NewSignal(initial)
	ui.Watch(on.Get, func(v, _ bool) { set(v) })
	ui.Watch(follow, func(v, _ bool) { on.Set(v) })
	return on
}

// cell makes one field of a row.
func (l *View) cell(pkg manager.Package, col int) {
	switch col {
	case selectColumn:
		key := inventory.Key(pkg)
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.Center), s.Align(s.Center)).Children(func() {
			kit.Checkbox(l.pal, followedSignal(l.chosen.PeekHas(key), func() bool { return l.chosen.Has(key) }, func(on bool) {
				l.chosen.Set(key, on)
			}), "").Label(pkg.Name)
		})
	case actionsColumn:
		l.rowActions(pkg)
	default:
		// The cell fills its column, so a click anywhere in the row reads its
		// package: the pointer does not have to find the text, and the
		// checkboxes stay the only thing that changes what the bar acts on.
		field := ui.Row().Style(s.Grow(1), s.AlignSelf(s.Stretch), s.MinWidth(0))
		if col == packageColumn+managerField {
			// The manager's column centers what it holds.
			field.Style(s.Justify(s.Center))
		}
		field.OnClick(func() { l.open(pkg) })
		field.Children(func() {
			parts.Cell(pkg, col-packageColumn, l.Data.Name, inventory.MarkNone)
		})
	}
}

// rowActions are a row's buttons, under the same rules as its menu.
func (l *View) rowActions(pkg manager.Package) {
	ui.Row().Style(s.Gap(2), s.Align(s.Center), s.Justify(s.End)).Children(func() {
		canUpdate := func() bool {
			l.signals.Version.Get()
			return pkg.Outdated && l.Data.Capabilities(pkg.Manager).Update && l.Data.Running(pkg) == ""
		}
		l.actionButton(icons.CircleArrowUp(), locales.ActionsUpdate(), canUpdate, func() string {
			l.signals.Version.Get()
			switch {
			case l.Data.Running(pkg) != "":
				return locales.ActionWorking()
			case !l.Data.Enabled(pkg.Manager):
				return locales.ActionManagerOff()
			case !l.Data.Capabilities(pkg.Manager).Update:
				return locales.ActionUnsupported()
			case !pkg.Outdated:
				return locales.ActionUpToDate()
			}
			return ""
		}, func(el ui.Element) {
			if l.OnUpdate != nil {
				l.OnUpdate(pkg, flight.OriginOf(el))
			}
		})

		if !l.AllowRemove {
			return
		}
		canRemove := func() bool {
			l.signals.Version.Get()
			return l.Data.Capabilities(pkg.Manager).Uninstall && l.Data.Running(pkg) == ""
		}
		remove := l.actionButton(icons.Trash(), locales.ActionsUninstall(), canRemove, func() string {
			l.signals.Version.Get()
			switch {
			case l.Data.Running(pkg) != "":
				return locales.ActionWorking()
			case !l.Data.Enabled(pkg.Manager):
				return locales.ActionManagerOff()
			case !l.Data.Capabilities(pkg.Manager).Uninstall:
				return locales.ActionUnsupported()
			}
			return ""
		}, func(ui.Element) {
			l.uninstallTarget.Set(pkg)
			l.uninstallOpen.Set(true)
		})
		remove.Style(s.TextColor(l.pal.Danger))
	})
}

// rowMenu is a package row's context menu. It offers the page the row opens and
// the actions its buttons carry, under the same rules those buttons follow, so
// a right click is never a way around a disabled control.
func (l *View) rowMenu(m *ui.Menu, pkg manager.Package) {
	m.Item(locales.PackagesMenuOpen()).OnClick(func() { l.open(pkg) })
	m.Item(locales.PackagesMenuCopyName()).OnClick(func() {
		if l.ctx != nil {
			l.ctx.WriteClipboard(pkg.Name)
		}
	})
	m.Separator()
	caps := l.Data.Capabilities(pkg.Manager)
	running := l.Data.Running(pkg)
	canUpdate := pkg.Outdated && caps.Update && running == ""
	m.Item(locales.ActionsUpdate()).Disabled(!canUpdate).OnClick(func() {
		if l.OnUpdate != nil {
			// The flight starts at the tasks button's own target; a menu has no
			// press point to fly from, and Origin zero leaves the icon out.
			l.OnUpdate(pkg, flight.Origin{})
		}
	})
	if !l.AllowRemove {
		return
	}
	canRemove := caps.Uninstall && running == ""
	m.Item(locales.ActionsUninstall()).Disabled(!canRemove).OnClick(func() {
		l.uninstallTarget.Set(pkg)
		l.uninstallOpen.Set(true)
	})
}

// open shows one package's page in the dialog and asks for its facts. Opening
// the page already showing reads nothing again: a double click lands two
// clicks on the same row.
func (l *View) open(pkg manager.Package) {
	if current, ok := l.Page.Pkg(); ok && l.Page.Open.Peek() &&
		current.Name == pkg.Name && current.Manager == pkg.Manager {
		return
	}
	l.Page.Show(pkg)
	if l.OnDetail == nil {
		return
	}
	l.Page.Loading()
	l.OnDetail(pkg)
}

// SetDetail installs what was read about a package. An answer for a package the
// dialog has moved on from is dropped there.
func (l *View) SetDetail(pkg manager.Package, detail manager.Detail, err error) {
	l.Page.Apply(pkg, detail, err)
}

// uninstallDialog asks before removing one package; the removal is the danger
// button's click.
func (l *View) uninstallDialog() {
	pal := l.pal
	kit.Dialog(pal, l.uninstallOpen, func(panel ui.Element) {
		pkg := l.uninstallTarget.Peek()
		panel.Style(s.Width(420))
		kit.DialogTitle(pal, locales.UninstallTitle())
		ui.Text(locales.UninstallMessage(pkg.Name, l.Data.Name(pkg.Manager))).Style(
			s.FontSize(12), s.TextColor(pal.TextMuted), s.Wrap(true),
		)
		kit.DialogActions(func() {
			kit.OutlineButton(pal, locales.CommonCancel(), func() { l.uninstallOpen.Set(false) })
			var remove ui.Element
			remove = kit.DangerButton(pal, locales.UninstallConfirm(), func() {
				l.uninstallOpen.Set(false)
				if l.OnRemove != nil {
					l.OnRemove(pkg, flight.OriginOf(remove))
				}
			})
		})
	})
}

// bulkDialog asks before removing the chosen packages.
func (l *View) bulkDialog() {
	pal := l.pal
	kit.Dialog(pal, l.bulkOpen, func(panel ui.Element) {
		targets := l.bulkTargets.Peek()
		panel.Style(s.Width(440))
		kit.DialogTitle(pal, locales.UninstallBulkTitle())
		ui.Text(locales.UninstallBulkMessage(len(targets))).Style(
			s.FontSize(12), s.TextColor(pal.TextMuted), s.Wrap(true),
		)
		kit.DialogActions(func() {
			kit.OutlineButton(pal, locales.CommonCancel(), func() { l.bulkOpen.Set(false) })
			var remove ui.Element
			remove = kit.DangerButton(pal, locales.UninstallConfirm(), func() {
				l.bulkOpen.Set(false)
				if l.OnBulkRemove != nil {
					l.OnBulkRemove(targets, flight.OriginOf(remove))
				}
			})
		})
	})
}
