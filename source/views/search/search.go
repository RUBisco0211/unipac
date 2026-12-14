// Package search is the search page: it asks the adapters that advertise search
// for packages and lists what they return.
package search

import (
	"slices"
	"strconv"
	"strings"
	"time"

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

// View is the search page. It is retained: Build runs once, and everything that
// moves afterwards is bound to the signals below — the query, the managers it
// is asked of, the results, and what a search or a lookup is doing. Handlers
// write them; nothing is reread frame by frame, and nothing polls.
type View struct {
	Data      *inventory.Data
	Submit    func(query string, managerIDs []string)
	OnInstall func(manager.Package, flight.Origin)
	OnUpdate  func(manager.Package, flight.Origin)
	// OnInstallVersion installs one version of a package, the one chosen in the
	// version dialog.
	OnInstallVersion func(manager.Package, string, flight.Origin)
	// OnVersions asks the shell for a package's versions. The page passes the
	// sequence number it registered, and the answer comes back to SetVersions.
	OnVersions func(manager.Package, int)
	// OnDetail asks for a package's own page; SetDetail installs the answer. A
	// search result is not installed here, so its page is read from the registry
	// rather than from a local copy.
	OnDetail  func(manager.Package)
	OnOpenURL func(string)
	OnReveal  func(string)
	// Page is the package page a row opens in a dialog.
	Page parts.PackagePage

	// pal is the wash Build was given, kept for the elements made later in the
	// page — a cell as its row mounts, a dialog as it opens.
	pal kit.Palette
	// signals is the inventory's reactive face: a row follows its version and
	// busy count, which say what a result is and what is running for it.
	signals inventory.Signals

	query *ui.Signal[string]
	// searching, ran, results, resultQuery, searchError and truncated say what
	// the page holds: a search in flight, that one has run, what it answered,
	// the query it answered, why it failed, and whether a manager had more to
	// give than it could.
	searching   *ui.Signal[bool]
	ran         *ui.Signal[bool]
	results     *ui.Signal[[]manager.Package]
	resultQuery *ui.Signal[string]
	searchError *ui.Signal[string]
	truncated   *ui.Signal[bool]
	// activeQuery is the last query sent to the backend, including one still in
	// flight. A manager change reruns this query, not the query that produced
	// the visible results.
	activeQuery string
	// seq counts the searches started, so an answer to an older one is dropped.
	seq int

	// managersOpen opens the filter's menu, and managerFilter is the set of
	// enabled, searchable managers to ask. The backend receives the selection;
	// results are never narrowed here. filter changes as the set does, so what
	// names it and what stands in for it follow.
	managersOpen  *ui.Signal[bool]
	filter        *ui.Signal[int]
	managerFilter map[string]bool
	// managerAll says the last filter change meant "every searchable manager",
	// so a manager enabled later joins it.
	managerAll  bool
	filterReady bool
	// seenManagers is the manager list the results were last checked against.
	seenManagers int

	// sortOrder is how the table orders the results, and selected the key of the
	// row the user chose, which the table writes and the page follows to open
	// the row's own page.
	sortOrder *ui.Signal[ui.SortOrder]
	selected  *ui.Signal[string]

	// mode is what the body shows, derived from the search's state.
	mode *ui.Memo[bodyMode]

	// pageShown says a result has been opened. The package page draws its header
	// from the package it holds, so its dialog is declared when one arrives
	// rather than before.
	pageShown *ui.Signal[bool]

	// versions caches each package's version lookup for the page's life, and
	// picker is the dialog that chooses one of them.
	versions map[string]*versionState
	picker   picker
}

// ensure makes the page's signals, and the inventory's, which a View built as
// a literal leaves out. A signal is made once and then followed, so this runs in
// the page's body and in its handlers alike.
func (v *View) ensure() {
	if v.query != nil {
		return
	}
	if v.Data != nil {
		v.signals = v.Data.Bind()
	}
	v.query = ui.NewSignal("")
	v.searching = ui.NewSignal(false)
	v.ran = ui.NewSignal(false)
	v.results = ui.NewSignalFunc([]manager.Package(nil), samePackages)
	v.resultQuery = ui.NewSignal("")
	v.searchError = ui.NewSignal("")
	v.truncated = ui.NewSignal(false)
	v.managersOpen = ui.NewSignal(false)
	v.filter = ui.NewSignal(0)
	v.sortOrder = ui.NewSignal(ui.SortOrder{Column: "name"})
	v.selected = ui.NewSignal("")
	v.pageShown = ui.NewSignal(false)
	v.picker.ensure()
}

// Build draws the page. Call it once, in the window's view body: what arrives
// later is bound below.
func (v *View) Build(pal kit.Palette) {
	v.ensure()
	v.pal = pal
	v.mode = ui.NewMemo(v.bodyMode)

	// A manager turned off takes its results with it, whether or not a search
	// is still running, and the filter keeps only what can still answer.
	ui.Watch(v.signals.ManagersVersion.Get, func(int, int) { v.syncManagers() })
	// A click on a row opens its own page. The table's choice is the row, so a
	// click on another row is the next page and a second click on the same one
	// is no change. Skip the initial value on mount so returning to Search does
	// not reopen a closed dialog for the previously selected row.
	firstSelection := true
	ui.Watch(v.selected.Get, func(key, prev string) {
		if firstSelection {
			firstSelection = false
			return
		}
		if key == "" || key == prev {
			return
		}
		v.openKey(key)
	})

	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(12)).Children(func() {
		ui.Column().Style(s.NoShrink(true), s.Gap(10), s.Padding(12, 16, 10, 16)).Children(func() {
			v.toolbar()
			ui.Show(func() bool { return v.searchError.Get() != "" }, func() {
				ui.Text(func() string {
					return locales.SearchError(v.searchError.Get())
				}).Style(s.FontSize(12), s.TextColor(pal.Danger))
			})
		})
		// The bar is painted on the body's own box, so it spans the results and
		// takes no room: the placeholder or the table does not move when a
		// search starts or ends.
		body := ui.Column().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0))
		body.Children(v.body)
		ui.Watch(v.searching.Get, func(on, _ bool) {
			if on {
				// The bar is named for assistive technology while it runs, and
				// painted on the body, where it takes no room.
				body.Label(locales.SearchProgress())
				parts.LoadingBar(body)
				return
			}
			body.Label("")
			body.Draw(nil)
		})
	})
	v.versionDialog()
	// A result is not installed here, so the page shows no location.
	ui.Show(v.pageShown, func() {
		v.Page.Build(parts.PackagePageOptions{
			Palette:   pal,
			OnOpenURL: v.OnOpenURL,
			OnReveal:  v.OnReveal,
		})
	})
}

// samePackages compares the results the page holds, so that the same answer
// again wakes nothing.
func samePackages(a, b []manager.Package) bool { return slices.Equal(a, b) }

// syncManagers drops results from managers that were turned off since the
// search ran, so an install button cannot outlive the setting that allowed it,
// and reconciles the filter with the new manager list. It runs when the list
// changes, never in a body, because it writes the results and the filter.
func (v *View) syncManagers() {
	v.ensure()
	if v.seenManagers == v.Data.ManagersVersion && v.filterReady {
		return
	}
	v.seenManagers = v.Data.ManagersVersion
	v.results.Set(v.enabledResults(v.results.Peek()))
	if !v.filterReady {
		v.resetManagerFilter()
		return
	}
	// Keep choices for managers that can still search. A newly searchable
	// manager follows "all" only; a narrowed selection stays narrowed.
	previousAll := v.managerAll
	next := make(map[string]bool)
	for _, info := range v.searchableManagers() {
		if previousAll || v.managerFilter[info.ID] {
			next[info.ID] = true
		}
	}
	v.managerFilter = next
	v.managerAll = v.allManagersSelected()
	v.bumpFilter()
}

// resetManagerFilter starts with every manager that can search, which is what
// "All managers" means; the user unchecks to narrow the backend query.
func (v *View) resetManagerFilter() {
	next := make(map[string]bool)
	for _, info := range v.searchableManagers() {
		next[info.ID] = true
	}
	v.managerFilter = next
	v.managerAll = true
	v.filterReady = true
	v.bumpFilter()
}

// bumpFilter says the filter's choice changed, so what names it is read again
// and the search it decides is rerun.
func (v *View) bumpFilter() {
	v.filter.Update(func(n int) int { return n + 1 })
}

// searchableManagers lists the managers that are in use and can search.
func (v *View) searchableManagers() []manager.Info {
	out := make([]manager.Info, 0, len(v.Data.Managers))
	for _, info := range v.Data.Managers {
		if info.Enabled && info.Capabilities.Search {
			out = append(out, info)
		}
	}
	return out
}

// allManagersSelected reports whether every searchable manager is asked.
func (v *View) allManagersSelected() bool {
	managers := v.searchableManagers()
	if len(managers) == 0 {
		return false
	}
	for _, info := range managers {
		if !v.managerFilter[info.ID] {
			return false
		}
	}
	return true
}

// selectedManagerIDs is nil for "all enabled managers" and a non-nil, possibly
// empty slice when the user narrowed the set. The registry tells the two apart.
func (v *View) selectedManagerIDs() []string {
	managers := v.searchableManagers()
	if v.allManagersSelected() {
		return nil
	}
	ids := make([]string, 0, len(managers))
	for _, info := range managers {
		if v.managerFilter[info.ID] {
			ids = append(ids, info.ID)
		}
	}
	return ids
}

// managerFilterLabel names the filter in the trigger: every manager that can
// search, the one chosen alone, or how many are.
func (v *View) managerFilterLabel() string {
	managers := v.searchableManagers()
	selected := 0
	only := ""
	for _, info := range managers {
		if v.managerFilter[info.ID] {
			selected++
			only = info.Name
		}
	}
	switch {
	case len(managers) > 0 && selected == len(managers):
		return locales.PackagesAllManagers()
	case selected == 1:
		return only
	default:
		return locales.ManagerCount(selected)
	}
}

// setManager adds a manager to the filter or takes it out, and asks the backend
// again with the new set.
func (v *View) setManager(id string, on bool) {
	v.managerFilter[id] = on
	v.managerAll = v.allManagersSelected()
	v.bumpFilter()
	v.rerunSearch()
}

// setAllManagers asks every searchable manager, or none of them, which is the
// difference between "all" and an empty selection.
func (v *View) setAllManagers(on bool) {
	for _, info := range v.searchableManagers() {
		v.managerFilter[info.ID] = on
	}
	v.managerAll = on
	v.bumpFilter()
	v.rerunSearch()
}

// rerunSearch asks the backend again with the new manager set, for the last
// query submitted, whether its results have arrived or not.
func (v *View) rerunSearch() {
	query := strings.TrimSpace(v.activeQuery)
	if query == "" || v.Submit == nil {
		return
	}
	v.Submit(query, v.selectedManagerIDs())
}

// enabledResults keeps the packages whose manager is still in use. A search can
// return after a manager was turned off, so this also runs when results land,
// not only when the manager list changes. It copies rather than compacting what
// it is given: the slice may be the one a signal holds.
func (v *View) enabledResults(results []manager.Package) []manager.Package {
	kept := make([]manager.Package, 0, len(results))
	for _, pkg := range results {
		if v.Data.Enabled(pkg.Manager) {
			kept = append(kept, pkg)
		}
	}
	return kept
}

// toolbar is the query field, the managers it is asked of, and the button that
// starts the search. A second submission is allowed while one runs: the
// sequence number drops the slower, older result.
func (v *View) toolbar() {
	pal := v.pal
	ui.Row().Style(
		s.Width(s.Fill), s.NoShrink(true), s.Align(s.Center), s.Gap(8), s.Wrap(true),
	).Children(func() {
		field := kit.TextField(kit.TextFieldOptions{
			Palette:     pal,
			Value:       v.query,
			Icon:        icons.Search(),
			Placeholder: locales.SearchField(),
			Label:       locales.SearchField(),
			Width:       340,
			OnSubmit:    v.submit,
		})
		parts.SearchField(field, v.query)

		v.managersMenu()

		search := kit.IconButton(kit.IconButtonOptions{
			Palette: pal, Icon: icons.Search(), Label: locales.SearchAction(),
			OnClick: v.submit,
		})
		search.Disabled(func() bool { return strings.TrimSpace(v.query.Get()) == "" })
	})
}

// managersMenu is the multi-select manager filter: a button naming the set the
// backend is asked with, over a panel of every manager that can search. The
// menu stays open while the user narrows the set.
func (v *View) managersMenu() {
	label := func() string {
		v.signals.ManagersVersion.Get()
		v.filter.Get()
		return v.managerFilterLabel()
	}
	trigger := kit.DropdownButton(kit.DropdownButtonOptions{
		Palette: v.pal,
		Label:   label,
		Title:   locales.SearchManagers(),
		Open:    v.managersOpen,
		Width:   180,
	})
	kit.Popover(trigger, kit.PopoverOptions{Palette: v.pal, Open: v.managersOpen}, func(panel ui.Element) {
		panel.Style(s.Width(210), s.Gap(1))
		kit.PopoverHeader(v.pal, locales.SearchManagers())

		ui.DynamicOn(v.signals.ManagersVersion.Get, func(int) {
			// Rebuild the rows when managers change while the popover is open.
			managers := v.searchableManagers()
			checked := make(map[string]*ui.Signal[bool], len(managers))
			all := ui.NewSignal(v.allManagersSelected())
			kit.PopoverCheckRow(v.pal, all, locales.PackagesAllManagers()).OnChange(func() {
				on := all.Peek()
				for _, info := range managers {
					checked[info.ID].Set(on)
				}
				v.managerAll = on
				v.setAllManagers(on)
			})
			for _, info := range managers {
				id := info.ID
				on := ui.NewSignal(v.managerFilter[id])
				checked[id] = on
				kit.PopoverCheckRow(v.pal, on, info.Name).OnChange(func() {
					v.setManager(id, on.Peek())
					all.Set(v.allManagersSelected())
				})
			}
		})
	})
}

// submit asks the backend for what is typed, with the managers the filter
// names.
func (v *View) submit() {
	query := strings.TrimSpace(v.query.Peek())
	if query == "" || v.Submit == nil {
		return
	}
	v.activeQuery = query
	v.Submit(query, v.selectedManagerIDs())
}

// bodyMode is what the page's body shows in place of the table.
type bodyMode int

const (
	// rowsBody is the table itself.
	rowsBody bodyMode = iota
	// hintBody is the page before a search.
	hintBody
	// searchingBody says a search is running.
	searchingBody
	// emptyBody says the search found nothing.
	emptyBody
)

// bodyMode picks what the body shows, in the order a search goes through them.
func (v *View) bodyMode() bodyMode {
	switch {
	case v.searching.Get():
		return searchingBody
	case !v.ran.Get():
		return hintBody
	case len(v.results.Get()) == 0:
		return emptyBody
	}
	return rowsBody
}

// body is the table, or what stands in for it: a search running, the hint
// before one, or an answer that matched nothing.
func (v *View) body() {
	ui.DynamicOn(v.mode.Get, func(m bodyMode) {
		switch m {
		case searchingBody:
			parts.Placeholder(locales.SearchSearching())
		case hintBody:
			parts.Placeholder(locales.SearchHint())
		case emptyBody:
			// Name the query the results belong to, not what is typed now.
			parts.Placeholder(locales.SearchNoResults(v.resultQuery.Peek()))
		default:
			v.tableBody()
		}
	})
}

// tableBody is the table itself: what a manager had to give, and the rows.
func (v *View) tableBody() {
	ui.Column().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Gap(4)).Children(func() {
		ui.Show(v.truncated, func() {
			// The list is what a manager had to give within its limit, so say
			// so rather than looking like the whole answer.
			ui.Text(locales.SearchTruncated(strconv.Itoa(manager.MaxSearchResults))).Style(
				s.FontSize(12), s.TextColor(v.pal.TextMuted), s.NoShrink(true),
				s.Padding(0, 16, 6, 16),
			)
		})
		// The same padding either side as the package tables, for the header's
		// first cell and the rows together.
		ui.Box().Style(
			s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Padding(0, 12, 8, 12),
		).Children(func() {
			tb := kit.Table(v.rows, inventory.Key, kit.TableOptions[manager.Package, string]{
				Palette:   v.pal,
				Columns:   v.columns(),
				Cell:      v.cell,
				RowHeight: 54,
				Label:     locales.NavSearch(),
				Round:     true,
			})
			tb.Sort(v.sortOrder).
				// A click chooses a row, and that opens it: nothing else on this
				// page uses the table's choice, so it is free for that.
				Select(v.selected).
				RowLabel(func(pkg manager.Package) string { return pkg.Name }).
				OnActivate(v.open).
				// Rows move when a column sorts them: keeping the offset, rather
				// than the item at the top, stops the table from scrolling along
				// with it to wherever the sort puts it.
				KeepOffset(true)
		})
	})
}

// actionsColumn is the column the row's install button is built in: the shared
// search fields come first.
var actionsColumn = len(parts.SearchFields())

// columns are the table's: the shared search fields, then the row's action.
func (v *View) columns() []ui.TableColumn {
	columns := parts.SearchFields()
	return append(columns, ui.TableColumn{
		Title: locales.TableActions(), ID: "actions", Width: 88, Fixed: true, Align: s.Center,
	})
}

// rows is the table's items: the results as the sort order wants them, which
// the table follows as either changes.
func (v *View) rows() []manager.Package {
	results := v.results.Get()
	order := v.sortOrder.Get()
	out := slices.Clone(results)
	slices.SortStableFunc(out, func(a, b manager.Package) int {
		var cmp int
		switch order.Column {
		case "manager":
			cmp = strings.Compare(
				strings.ToLower(v.Data.Name(a.Manager)),
				strings.ToLower(v.Data.Name(b.Manager)),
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
	return out
}

// cell makes one column of a result's row.
func (v *View) cell(pkg manager.Package, col int) {
	switch {
	case col == actionsColumn:
		v.actionCell(pkg)
	case col > 0:
		parts.Cell(pkg, parts.SearchFieldIndex[col], v.Data.Name, inventory.MarkNone)
	default:
		// The mark beside the name says what the inventory holds, and changes
		// as tasks finish: the row is remade for it rather than drawing a face
		// that went stale.
		ui.Dynamic(func() {
			v.signals.Version.Get()
			parts.Cell(pkg, parts.SearchFieldIndex[col], v.Data.Name, v.Data.SearchMark(pkg))
		})
	}
}

// actionCell is the install button, or the update one for a package the
// inventory holds at another version: the row already says which it is. It
// follows the inventory, which is what says whether a result is installed and
// what is running for it.
func (v *View) actionCell(pkg manager.Package) {
	ui.Dynamic(func() {
		v.signals.Version.Get()
		v.signals.Busy.Get()
		caps := v.Data.Capabilities(pkg.Manager)
		updating := v.Data.SearchMark(pkg) == inventory.MarkUpdate
		running := v.Data.Running(pkg)
		working := running != "" && running == actionName(updating)
		canAct := running == "" && capability(caps, updating)
		slot := parts.ActionSlot()
		slot.Children(func() {
			button := v.actionButton(updating, working)
			button.Disabled(!canAct)
			button.OnClick(func() {
				if canAct {
					v.install(pkg, updating, flight.OriginOf(button), caps)
				}
			})
		})
		switch {
		case working:
			// Its own label already says it is working.
		case !v.Data.Enabled(pkg.Manager):
			parts.ActionTooltip(slot, canAct, locales.ActionManagerOff())
		case !capability(caps, updating):
			parts.ActionTooltip(slot, canAct, locales.ActionUnsupported())
		case running != "":
			parts.ActionTooltip(slot, canAct, locales.ActionWorking())
		}
	})
}

// actionButton is the row's button: an arrow down to install, an arrow up to
// update, and a turning loader while either runs.
func (v *View) actionButton(updating, working bool) ui.Element {
	pal := v.pal
	switch {
	case updating && working:
		return spinning(kit.IconButton(kit.IconButtonOptions{
			Palette: pal, Icon: icons.Loader(), Label: locales.ActionsUpdating(),
		}))
	case updating:
		return kit.IconButton(kit.IconButtonOptions{
			Palette: pal, Icon: icons.CircleArrowUp(), Label: locales.ActionsUpdate(),
		})
	case working:
		return spinning(kit.IconButton(kit.IconButtonOptions{
			Palette: pal, Icon: icons.Loader(), Label: locales.ActionsInstalling(),
		}))
	default:
		return kit.IconButton(kit.IconButtonOptions{
			Palette: pal, Icon: icons.Download(), Label: locales.ActionsInstall(),
		})
	}
}

// spinning turns a button whose icon says it is working. The button is a circle
// around a glyph, so rotating it reads as the glyph turning, and its own hover
// and disabled faces come along; a button that is working is disabled, so the
// turn costs nothing the pointer would use. It rests upright where the desktop
// asks for less motion.
func spinning(button ui.Element) ui.Element {
	turn := ui.Loop(900*time.Millisecond, ui.Linear)
	return button.Style(s.Rotate(func() float32 { return turn.Get() * 360 }))
}

// openKey opens the page of the row keyed key, when it is still a result.
func (v *View) openKey(key string) {
	for _, pkg := range v.results.Peek() {
		if inventory.Key(pkg) == key {
			v.open(pkg)
			return
		}
	}
}

// open shows one result's page and asks for its facts.
func (v *View) open(pkg manager.Package) {
	v.pageShown.Set(true)
	v.Page.Show(pkg)
	if v.OnDetail == nil {
		return
	}
	v.Page.Loading()
	v.OnDetail(pkg)
}

// SetDetail installs what was read about a package; a dialog that has moved on
// to another package drops it.
func (v *View) SetDetail(pkg manager.Package, detail manager.Detail, err error) {
	v.Page.Apply(pkg, detail, err)
}

// run runs what the row's action does.
func (v *View) run(pkg manager.Package, updating bool, at flight.Origin) {
	if updating {
		if v.OnUpdate != nil {
			v.OnUpdate(pkg, at)
		}
		return
	}
	if v.OnInstall != nil {
		v.OnInstall(pkg, at)
	}
}

// install runs the row's install, which is a choice of version for a manager
// that can list them and a plain install for one that cannot.
func (v *View) install(pkg manager.Package, updating bool, at flight.Origin, caps manager.Capabilities) {
	if !updating && v.pickable(caps) {
		v.openVersions(pkg)
		return
	}
	v.run(pkg, updating, at)
}

// actionName is the operation the inventory marks a package busy with.
func actionName(updating bool) string {
	if updating {
		return "update"
	}
	return "install"
}

// capability reports what a manager claims for the action the row offers.
func capability(caps manager.Capabilities, updating bool) bool {
	if updating {
		return caps.Update
	}
	return caps.Install
}

// BeginQuery registers a new search and returns its sequence number. The caller
// passes that number back to Apply, so a slower earlier result cannot replace a
// newer one.
func (v *View) BeginQuery() int {
	v.ensure()
	v.seq++
	v.searching.Set(true)
	v.searchError.Set("")
	return v.seq
}

// Apply installs the outcome of the search started by BeginQuery, unless a newer
// query has started since.
func (v *View) Apply(seq int, query string, result manager.SearchResult, err error) {
	v.ensure()
	if seq != v.seq {
		return
	}
	v.apply(query, result, err)
}

// apply installs the outcome of a background search.
func (v *View) apply(query string, result manager.SearchResult, err error) {
	v.activeQuery = query
	v.resultQuery.Set(query)
	v.truncated.Set(result.Truncated)
	v.results.Set(v.enabledResults(result.Packages))
	if err != nil {
		v.searchError.Set(err.Error())
	} else {
		v.searchError.Set("")
	}
	v.ran.Set(true)
	v.searching.Set(false)
	// Do not mark the manager list as seen here: a manager change may have
	// happened while the search was in flight, and the next frame must reconcile
	// the filter against the new list.
}
