// Manager categories: one page per manager the backend registered, showing what
// it is, what it holds and what it can do, and the two settings that change it —
// whether UniPac uses it, and which executable it runs.
//
// The rows are built from inventory.Data, never from a list the interface keeps:
// a manager the registry drops loses its page, and one it adds gets a page with
// no code here changing. Each row's switch and path are signals, so a save that
// answers with another value moves them, and a rescan that changes the manager
// list rebuilds the rows with the drafts the user is typing kept.
package settings

import (
	"strings"

	"github.com/RUBisco0211/unipac/source/backend/core/manager"
	"github.com/RUBisco0211/unipac/source/locales"
	"github.com/RUBisco0211/unipac/source/views/inventory"
	"github.com/RUBisco0211/unipac/source/views/kit"
	"github.com/RUBisco0211/unipac/source/views/parts"
	"github.com/RUBisco0211/unipac/source/views/uiassets"
	"github.com/RUBisco0211/unipac/source/views/uiassets/icons"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// managerState is what the manager categories keep between builds: one row per
// manager, the drafts being typed into a path field, and the counts the
// inventory gives.
type managerState struct {
	rows []managerRow
	seen int
	// counts is how many installed packages each manager contributes, built from
	// the inventory version it was counted at.
	counts     map[string]int
	countsSeen int
	// detecting says the running job is a full re-probe, so only that action
	// reports it as detecting.
	detecting *ui.Signal[bool]
	// saving tracks whether a settings write is currently in flight so a path
	// applied while another write runs stays queued for its own completion.
	saving bool
}

// managerRow is one manager's state: the switch the user sees, the path they are
// typing, and the path last saved. The fields are what the backend reported; the
// signals are what the controls show, which a save moves back to the fields.
type managerRow struct {
	info      manager.Info
	enabled   bool
	saved     string
	submitted string
	pending   bool
	queued    bool
	on        *ui.Signal[bool]
	draft     *ui.Signal[string]
	// savedPath is the saved executable path as a signal, so that the Apply
	// beside the field turns itself off the moment a save takes the path.
	savedPath *ui.Signal[string]
}

// ensure makes the state's signals, which a page built as a literal leaves out.
func (m *managerState) ensure() {
	if m.detecting == nil {
		m.detecting = ui.NewSignal(false)
	}
}

// sync rebuilds the rows when the backend reported a different manager list. An
// unapplied path edit is carried over, so a rebuild never eats typing.
func (m *managerState) sync(data *inventory.Data) {
	m.ensure()
	if m.rows != nil && m.seen == data.ManagersVersion {
		return
	}
	m.seen = data.ManagersVersion

	type pendingPath struct {
		submitted string
		queued    bool
	}
	drafts := make(map[string]string, len(m.rows))
	pendings := make(map[string]pendingPath, len(m.rows))
	for _, row := range m.rows {
		if row.draft.Peek() != row.saved {
			drafts[row.info.ID] = row.draft.Peek()
		}
		if row.pending {
			pendings[row.info.ID] = pendingPath{submitted: row.submitted, queued: row.queued}
		}
	}
	rows := make([]managerRow, 0, len(data.Managers))
	for _, info := range data.Managers {
		saved := data.Overrides[info.ID]
		row := managerRow{
			info:      info,
			enabled:   !saved.Disabled,
			saved:     saved.ExecPath,
			savedPath: ui.NewSignal(saved.ExecPath),
		}
		if p, ok := pendings[info.ID]; ok {
			row.pending = true
			row.submitted = p.submitted
			row.queued = p.queued
		}
		path := saved.ExecPath
		if draft, ok := drafts[info.ID]; ok {
			path = draft
		}
		row.on = ui.NewSignal(row.enabled)
		row.draft = ui.NewSignal(path)
		rows = append(rows, row)
	}
	m.rows = rows
}

// beginSave marks a settings write as in flight and promotes any path applied
// while an earlier write was running so the upcoming completion owns it.
func (m *managerState) beginSave() {
	m.saving = true
	for i := range m.rows {
		m.rows[i].queued = false
	}
}

// restore installs what the backend kept for every manager after a save: the
// switch it reports, and the path. A path the user is still typing is theirs to
// keep — only a field they never touched, or one the backend's own path moved,
// follows it.
func (m *managerState) restore(data *inventory.Data) {
	for i := range m.rows {
		row := &m.rows[i]
		saved := data.Overrides[row.info.ID]
		current := row.draft.Peek()
		// A path applied while another write was already running is still
		// queued behind it: leave its draft and pending state for its own
		// completion unless the backend already reflects it.
		if row.pending && row.queued && saved.ExecPath != row.submitted {
			row.enabled, row.saved = !saved.Disabled, saved.ExecPath
			row.on.Set(row.enabled)
			row.savedPath.Set(saved.ExecPath)
			continue
		}
		// Preserve edits the user typed after clicking Apply: only replace the
		// draft if it was untouched or still matches what we submitted.
		if current == row.saved || (row.pending && strings.TrimSpace(current) == row.submitted) {
			row.draft.Set(saved.ExecPath)
		}
		row.pending = false
		row.queued = false
		row.submitted = ""
		row.enabled, row.saved = !saved.Disabled, saved.ExecPath
		row.on.Set(row.enabled)
		row.savedPath.Set(saved.ExecPath)
	}
}

// countsFor counts the inventory's rows per manager, rebuilt only when the
// inventory changed: a refresh must move the numbers, and a frame that changes
// nothing must not walk the rows again.
func (m *managerState) countsFor(data *inventory.Data) map[string]int {
	if m.counts != nil && m.countsSeen == data.Version {
		return m.counts
	}
	counts := make(map[string]int, len(data.Managers))
	for _, pkg := range data.Rows {
		counts[pkg.Manager]++
	}
	m.counts, m.countsSeen = counts, data.Version
	return counts
}

// managerCategories is one category per manager, in registry order, under the
// managers section of the sidebar.
func (v *View) managerCategories(p kit.Palette) []kit.SettingsCategory {
	categories := make([]kit.SettingsCategory, 0, len(v.managers.rows))
	for i := range v.managers.rows {
		categories = append(categories, v.managerCategory(p, &v.managers.rows[i]))
	}
	return categories
}

// managerCategory is one manager's page, in two areas: what a user can change
// about it, then what the page reports about it. They are apart because they are
// read differently — a form on one side, a report on the other — and each area is
// a group, which is what gives it its heading and the rule under it.
func (v *View) managerCategory(p kit.Palette, row *managerRow) kit.SettingsCategory {
	info := row.info
	// The prefix keeps a manager ID from colliding with a category of the app's
	// own settings. The ID itself is a keyword rather than a title: it is what an
	// adapter calls itself, and it is worth finding "brew" even though the page
	// shows the name the backend reported.
	logo := uiassets.ManagerLogo(info.ID)
	subtitle := ""
	if info.Version != "" {
		subtitle = "v" + strings.TrimPrefix(info.Version, "v")
	}
	return kit.SettingsCategory{
		ID:    "manager:" + info.ID,
		Label: info.Name,
		// A colored brand mark rather than a themed glyph: the category is the
		// manager, and its artwork names it faster than its name does.
		Image:    logo,
		Badge:    func() { managerStatusDot(p, row) },
		Hero:     func() { settingsHero(p, logo, info.Name, subtitle, false) },
		Keywords: []string{info.ID, info.Name},
		Groups: []kit.SettingsGroup{
			{Title: locales.SettingsManagersConfigure(), Rows: v.managerSettingRows(p, row)},
			{Title: locales.SettingsManagersInfo(), Rows: v.managerInfoRows(p, row)},
		},
	}
}

// managerStatusDot is a compact non-text indicator at the trailing edge of a
// manager's sidebar row: a solid green dot when enabled, and a faint hollow
// ring when disabled or unavailable.
func managerStatusDot(p kit.Palette, row *managerRow) {
	hollow := s.Of(
		s.Background(s.Transparent),
		s.BorderWidth(1.5),
		s.BorderColor(p.TextFaint),
	)
	if !row.info.Available {
		// Avoid creating a Dynamic effect that never reads a signal when the
		// manager is unavailable.
		ui.Box().Style(s.Size(7), s.Radius(99), s.Shrink(0), hollow)
		return
	}
	ui.Box().Style(
		s.Size(7), s.Radius(99), s.Shrink(0),
		s.Dynamic(func() s.Attr {
			if row.on.Get() {
				return s.Background(p.Success)
			}
			return hollow
		}),
	)
}

// managerSettingRows is what a user can change about one manager: whether UniPac
// uses it, and which executable it runs. The switch comes first, above the path,
// because turning a manager off is the coarser of the two decisions.
func (v *View) managerSettingRows(p kit.Palette, row *managerRow) []kit.SettingsRow {
	info := row.info
	id := info.ID
	return []kit.SettingsRow{
		{
			Label:    locales.SettingsManagerEnabled(),
			Keywords: []string{id, "use", "enable", "disable"},
			Control: func() {
				onUserChange(row.on, &row.enabled, func(on bool) {
					if v.OnSetManagerEnabled != nil {
						v.OnSetManagerEnabled(id, on)
					}
				})
				el := kit.Switch(p, row.on, "")
				el.Label(locales.SettingsEnableManager(info.Name))
			},
		},
		{
			Label:    locales.SettingsManagerExecutable(),
			Keywords: []string{id, "executable", "path", "shell"},
			// A path is long: it takes the row's width rather than the space left
			// of it.
			Stacked: true,
			Control: func() { v.executableControl(p, row) },
		},
	}
}

// managerInfoRows is what the page says about one manager: whether its
// executable answered, what version it is, how many packages it contributes, and
// what it can do. Nothing here changes anything.
func (v *View) managerInfoRows(p kit.Palette, row *managerRow) []kit.SettingsRow {
	info := row.info
	id := info.ID
	return []kit.SettingsRow{
		{
			Label:    locales.SettingsManagerStatus(),
			Keywords: []string{id, "status", "detected"},
			// A badge rather than a colored word: answered or not is the same
			// question the capability badges answer, so it is read the same way —
			// green for the one, red for the other.
			Control: func() {
				text, kind := locales.SettingsManagerAvailable(), kit.BadgeSuccess
				if !info.Available {
					text, kind = locales.SettingsNotFound(), kit.BadgeDanger
				}
				kit.Badge(p, kind, text)
			},
		},
		{
			Label:    locales.SettingsManagerVersion(),
			Keywords: []string{id, "version", "release"},
			// The version wears the same tag a package row gives its own.
			Control: func() { parts.VersionMark(info.Version).Style(s.Shrink(0)) },
		},
		{
			Label:    locales.SettingsManagerPackages(),
			Keywords: []string{id, "packages", "count", "installed"},
			Control: func() {
				// The count follows the inventory: a scan or a finished task
				// moves it here as it moves the tables in the other window.
				ui.Text(func() string {
					v.signals.Version.Get()
					return v.packageCount(id)
				}).Style(s.FontSize(12), s.SingleLine(true), s.Shrink(0))
			},
		},
		// The address is the link itself, clicked in place as on a web page,
		// rather than a button beside it.
		linkRow(locales.SettingsManagerWebsite(),
			[]string{id, "website", "homepage", "docs", "documentation"},
			func() { v.websiteLink(p, info) },
		),
		{
			Label:    locales.SettingsCapabilities(),
			Keywords: []string{id, "capabilities", "support", "actions"},
			// The badges wrap, so they need the row's whole width.
			Stacked: true,
			Control: func() { parts.CapabilityBadges(info.Capabilities) },
		},
	}
}

// websiteLink opens one manager's own documentation.
func (v *View) websiteLink(p kit.Palette, info manager.Info) {
	if info.Website == "" || v.OnOpenURL == nil {
		factValue(parts.OrDash(info.Website))
		return
	}
	url := info.Website
	link := kit.LinkButton(p, url, func() { v.OnOpenURL(url) })
	link.Style(s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0))
	link.Tooltip(locales.SettingsManagerWebsiteOpen())
}

// packageCount says how many installed packages a manager contributes, which is
// how a user sees that detection works and what turning a manager off would take
// away.
func (v *View) packageCount(id string) string {
	return locales.SettingsPackageCount(v.managers.countsFor(v.Data)[id])
}

// executableControl is the path field: the saved override, with the detected path
// as its muted placeholder, so an empty field means "detect automatically".
// Apply stays visible and disabled until the draft differs, and the field
// submits on Enter.
func (v *View) executableControl(p kit.Palette, row *managerRow) {
	ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
		kit.TextField(kit.TextFieldOptions{
			Palette:     p,
			Value:       row.draft,
			Placeholder: pathHint(row),
			Label:       locales.SettingsExecPathLabel(row.info.Name),
			Grow:        true,
			OnSubmit:    func() { v.applyPath(row) },
		})
		apply := kit.GhostButton(p, locales.SettingsApply(), func() { v.applyPath(row) })
		apply.Label(locales.SettingsApplyPathFor(row.info.Name))
		apply.Disabled(func() bool {
			return strings.TrimSpace(row.draft.Get()) == row.savedPath.Get()
		})
	})
}

// pathHint shows what automatic detection resolves to, so an empty field is not
// an empty answer.
func pathHint(row *managerRow) string {
	if row.info.ExecPath != "" {
		return row.info.ExecPath
	}
	return locales.SettingsPathAuto()
}

// applyPath sends the draft when it differs from what the backend reports. The
// value is checked by the backend, which rejects a path it cannot run and says
// so above the surface.
func (v *View) applyPath(row *managerRow) {
	path := strings.TrimSpace(row.draft.Peek())
	if path == row.savedPath.Peek() || v.OnSetManagerPath == nil {
		return
	}
	row.submitted = path
	row.pending = true
	row.queued = v.managers.saving
	v.OnSetManagerPath(row.info.ID, path)
}

// reloadAction builds the trailing control of the managers section: probe every
// manager again, for a tool installed while the app was open. It says what it is
// doing while the job runs, and the save's outcome ends it.
func (v *View) reloadAction(p kit.Palette) func() {
	return func() {
		button := kit.IconButton(kit.IconButtonOptions{
			Palette: p,
			Icon:    icons.RefreshCw(),
			Label:   locales.SettingsRedetect(),
			Variant: kit.IconButtonCompact,
			OnClick: func() {
				if v.OnReloadManagers == nil {
					return
				}
				v.managers.detecting.Set(true)
				v.OnReloadManagers()
			},
		})
		button.Label(func() string {
			if v.managers.detecting.Get() {
				return locales.SettingsDetecting()
			}
			return locales.SettingsRedetect()
		})
	}
}
