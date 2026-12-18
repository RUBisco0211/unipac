// Package settings is the settings page: the app's own settings and the package
// managers' overrides, in one searchable surface.
//
// The surface is the kit's: the categories on the wash at the left, a search
// field over them, and the chosen category's rows in a floating card. The
// categories are the app's own — General, Notifications, Tasks and About — then
// one per manager the backend registered. The manager categories come from the
// registry in inventory.Data, never from a list the interface keeps, so
// installing a new adapter is enough to show it here.
//
// The page is retained: Build runs once, and every control the user moves is
// bound to a signal. What the backend last reported stays a plain field, which
// a save's answer installs; a control whose signal a save put back does not send
// that value again, which is what keeps a reverted write from saving itself. One
// page holds the whole config file, so one write guard and one error line cover
// both the app's settings and the managers'.
package settings

import (
	"slices"
	"strings"

	"github.com/RUBisco0211/unipac/source/backend/tasks"
	"github.com/RUBisco0211/unipac/source/backend/util"
	"github.com/RUBisco0211/unipac/source/locales"
	"github.com/RUBisco0211/unipac/source/views/inventory"
	"github.com/RUBisco0211/unipac/source/views/kit"
	"github.com/RUBisco0211/unipac/source/views/parts"
	"github.com/RUBisco0211/unipac/source/views/uiassets"
	"github.com/RUBisco0211/unipac/source/views/uiassets/icons"
	"github.com/egoist/mygo/i18n"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// categoryGeneral is the ID of the category the page opens on: it holds what a
// user changes most.
const categoryGeneral = "general"

// View is the settings page. It holds what the backend last reported, the
// signals the controls show, and the drafts being typed into a path field.
type View struct {
	Data *inventory.Data

	OnSetAutoScan      func(on bool)
	OnSetLogLevel      func(level string)
	OnSetLanguage      func(tag string)
	OnSetTheme         func(value string)
	OnSetBackground    func(value string)
	OnSetProxy         func(value string)
	OnSetNotifyEnabled func(on bool)
	OnSetNotify        func(kind tasks.Kind, succeeded, on bool)
	OnSetNotifyUpdates func(on bool)
	// OnSetAutoCheck and OnSetAutoDownload save the updater's own preferences,
	// and OnCheckUpdates asks for a check now, which opens the update window.
	OnSetAutoCheck    func(on bool)
	OnSetAutoDownload func(on bool)
	OnCheckUpdates    func()
	// OnOpenPath opens a file or folder in the desktop's own application.
	OnOpenPath func(path string)
	// OnOpenURL opens a web address in the browser.
	OnOpenURL func(url string)
	// OnClearHistory drops the tasks that have an outcome.
	OnClearHistory func()

	OnSetManagerEnabled func(id string, enabled bool)
	OnSetManagerPath    func(id, path string)
	OnReloadManagers    func()

	// AutoScan is the saved startup behavior; the shell reads it to decide
	// whether to scan on launch.
	AutoScan bool
	// notify is what the app announces with a system notification; the shell
	// reads it before showing one. In-app toasts are not part of it.
	notify Notify
	// notifyKinds is the operations the backend offers a switch for, in the order
	// the row shows them.
	notifyKinds []tasks.Kind
	logLevel    string
	levels      []string
	language    string
	languages   []string
	theme       string
	// background is the saved wash, one of backgrounds; "" is the default, which
	// is what a config that names none holds. Both windows draw in it, so it is
	// the one setting a save moves on the main window too.
	background  string
	backgrounds []string
	// proxy is the proxy every manager's tool and the app's own requests go
	// through, and proxyDraft the address being typed into the field; empty
	// follows the environment the app was started with.
	proxy string
	// systemProxy is what the desktop is configured with, offered when the
	// environment has nothing.
	systemProxy string

	// about is what the build is and where it keeps its files, loaded once when
	// the page is built.
	about inventory.About
	// updatesEnabled is whether this build can update itself. A build that cannot
	// offers no switch: the updater would never check, so the rows would answer a
	// question that does not arise.
	updatesEnabled bool
	// autoCheck and autoDownload are the updater's preferences, which live in its
	// own file rather than in the config: its window offers the same switches.
	autoCheck    bool
	autoDownload bool

	// pal and ctx are what Build was given, kept for the elements made after the
	// page is built — a dialog as it opens, a clipboard write.
	pal kit.Palette
	ctx *ui.Context
	// signals is the inventory's reactive face, read in bindings rather than in
	// this package's bodies: a rescan or a task moves what a manager's count says.
	signals inventory.Signals

	// The signals the controls are bound to, one per saved field, seeded from it
	// and put back to it by a save's answer. err is the last write's failure as
	// the error itself worded it, wrapped for the line when the line is made.
	err              *ui.Signal[string]
	active           *ui.Signal[string]
	query            *ui.Signal[string]
	clearOpen        *ui.Signal[bool]
	backgroundSig    *ui.Signal[string]
	autoScanSig      *ui.Signal[bool]
	themeSig         *ui.Signal[string]
	languageSig      *ui.Signal[string]
	logLevelSig      *ui.Signal[string]
	proxyDraft       *ui.Signal[string]
	proxySaved       *ui.Signal[string]
	notifyEnabledSig *ui.Signal[bool]
	notifyUpdatesSig *ui.Signal[bool]
	autoCheckSig     *ui.Signal[bool]
	autoDownloadSig  *ui.Signal[bool]
	// outcomes are the two switches of each finished operation, by kind.
	outcomes map[tasks.Kind]*outcomeSignals
	// managers is what the manager categories keep between builds: one row per
	// registered manager, its saved path and switch, and the counts the inventory
	// gives.
	managers managerState
}

// outcomeSignals are one operation's two switches: it finished, or it failed.
type outcomeSignals struct {
	success, failure *ui.Signal[bool]
}

// New builds the page from the values the app started with.
func New(service inventory.Service, d *inventory.Data) *View {
	return &View{
		Data:           d,
		AutoScan:       service.AutoScanOnLaunch(),
		notify:         NotifyFrom(service),
		notifyKinds:    service.NotificationKinds(),
		logLevel:       service.LogLevel(),
		levels:         service.LogLevels(),
		language:       service.Language(),
		languages:      service.Languages(),
		theme:          service.Theme(),
		background:     service.Background(),
		backgrounds:    service.Backgrounds(),
		proxy:          service.Proxy(),
		systemProxy:    service.SystemProxy(),
		about:          service.About(),
		updatesEnabled: service.UpdatesEnabled(),
		autoCheck:      service.AutoCheckUpdates(),
		autoDownload:   service.AutoDownloadUpdates(),
	}
}

// Snapshot is the settings state the backend reports after a write. It comes
// from the backend either way, so a failed write puts the controls back.
type Snapshot struct {
	AutoScan   bool
	LogLevel   string
	Language   string
	Theme      string
	Background string
	Proxy      string
	// Notify is which finished operations are announced.
	Notify Notify
}

// ensure makes the signals the controls are bound to, seeded from what the
// backend last reported, and only those that are missing: a signal asked for
// before the page is made — the wash, which both windows read — is the one the
// page then binds.
func (v *View) ensure() {
	if v.err == nil {
		v.err = ui.NewSignal("")
	}
	if v.active == nil {
		v.active = ui.NewSignal(categoryGeneral)
	}
	if v.query == nil {
		v.query = ui.NewSignal("")
	}
	if v.clearOpen == nil {
		v.clearOpen = ui.NewSignal(false)
	}
	if v.backgroundSig == nil {
		v.backgroundSig = ui.NewSignal(v.background)
	}
	if v.autoScanSig == nil {
		v.autoScanSig = ui.NewSignal(v.AutoScan)
	}
	if v.themeSig == nil {
		v.themeSig = ui.NewSignal(v.theme)
	}
	if v.languageSig == nil {
		v.languageSig = ui.NewSignal(v.language)
	}
	if v.logLevelSig == nil {
		v.logLevelSig = ui.NewSignal(v.logLevel)
	}
	if v.proxyDraft == nil {
		v.proxyDraft = ui.NewSignal(v.proxy)
	}
	if v.proxySaved == nil {
		v.proxySaved = ui.NewSignal(v.proxy)
	}
	if v.notifyEnabledSig == nil {
		v.notifyEnabledSig = ui.NewSignal(v.notify.Enabled)
	}
	if v.notifyUpdatesSig == nil {
		v.notifyUpdatesSig = ui.NewSignal(v.notify.Updates)
	}
	if v.autoCheckSig == nil {
		v.autoCheckSig = ui.NewSignal(v.autoCheck)
	}
	if v.autoDownloadSig == nil {
		v.autoDownloadSig = ui.NewSignal(v.autoDownload)
	}
	if v.outcomes == nil {
		v.outcomes = make(map[tasks.Kind]*outcomeSignals, len(v.notifyKinds))
		for _, kind := range v.notifyKinds {
			outcome := &outcomeSignals{}
			if switches := v.notify.ForKind(kind); switches != nil {
				outcome.success = ui.NewSignal(switches.Success)
				outcome.failure = ui.NewSignal(switches.Failure)
			}
			v.outcomes[kind] = outcome
		}
	}
	v.managers.ensure()
}

// Build makes the page. It runs once, inside the window's view; pal is the
// wash's palette, which the window used before making the page.
func (v *View) Build(pal kit.Palette) {
	v.setup(pal)
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinWidth(0), s.MinHeight(0)).Children(func() {
		ui.DynamicOn(v.surfaceKey, v.surface)
	})
}

// setup makes the state the page's bindings read: the inventory's signals, the
// controls' signals, and the rows of the manager categories.
func (v *View) setup(pal kit.Palette) {
	v.pal = pal
	v.ctx = ui.Current()
	v.signals = v.Data.Bind()
	v.ensure()
	v.managers.sync(v.Data)
	// What a save answers with publishes the inventory, and the manager rows
	// take the paths and switches the backend kept: a refused edit goes back,
	// one it took stays, and typing that has not been applied is kept.
	ui.Watch(v.signals.Version.Get, func(int, int) { v.managers.restore(v.Data) })
}

// surfaceKey is what remakes the surface: the wash it is painted in, and the
// manager list it has a category for. Choosing another wash repaints the page in
// that wash's colors at once, rather than on the window's next build.
type surfaceKey struct {
	wash     string
	managers int
}

func (v *View) surfaceKey() surfaceKey {
	return surfaceKey{v.backgroundSig.Get(), v.signals.ManagersVersion.Get()}
}

// surface makes the surface in the wash the user chose, under the error line of
// the write before it.
func (v *View) surface(key surfaceKey) {
	// The categories follow the registry: a manager the backend added or
	// dropped arrives with the list the key was made from.
	v.managers.sync(v.Data)
	p := v.pal
	if key.wash != "" {
		p = kit.PaletteFor(key.wash)
	}
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinWidth(0), s.MinHeight(0)).Children(func() {
		ui.Show(v.saveFailed, func() {
			ui.Row().Style(s.NoShrink(true), s.Padding(8, 16, 2, 16)).Children(func() {
				ui.Text(func() string { return locales.SettingsSaveError(v.err.Get()) }).Style(
					s.FontSize(12), s.TextColor(p.Danger), s.Wrap(true),
				)
			})
		})
		kit.Settings(kit.SettingsOptions{
			Palette: p,
			Key:     "settings",
			Sections: []kit.SettingsSection{
				{
					Title: locales.NavSettings(),
					Categories: []kit.SettingsCategory{
						v.generalCategory(p),
						v.notifyCategory(p),
						v.tasksCategory(p),
						v.aboutCategory(p),
					},
				},
				{
					Title:      locales.NavManagers(),
					Action:     v.reloadAction(p),
					Categories: v.managerCategories(p),
				},
			},
			// The chosen category is the page's, not the surface's: choosing
			// another wash remakes the surface, and the page the user was on
			// stays the one showing.
			Active:            v.active,
			Query:             v.query,
			SearchPlaceholder: locales.SettingsSearch(),
			SearchLabel:       locales.SettingsSearch(),
			EmptyText:         locales.SettingsSearchEmpty(),
		})
	})
	v.clearDialog(p)
}

// saveFailed reports whether the last write left an error to show, which is what
// makes the line above the surface.
func (v *View) saveFailed() bool { return v.err.Get() != "" }

// BeginSave opens one settings write: the error line of the write before it
// goes, since the page is about to report this one. The shell owns the
// sequencing; writes queue, so no control is disabled while one runs.
func (v *View) BeginSave() {
	v.ensure()
	v.err.Set("")
	v.managers.beginSave()
}

// Revert puts the controls back on what the backend last reported, without
// ending the write: a change dropped because another write is running is not
// an error. The manager rows come back to what the backend kept too: a refused
// path edit must not stay on screen as if it had been saved, and a manager the
// write left as it was shows as it was.
func (v *View) Revert(saved Snapshot) {
	v.ensure()
	v.AutoScan = saved.AutoScan
	v.logLevel = saved.LogLevel
	v.language = saved.Language
	v.theme = saved.Theme
	v.background = saved.Background
	v.proxy = saved.Proxy
	v.notify = saved.Notify
	v.autoScanSig.Set(saved.AutoScan)
	v.logLevelSig.Set(saved.LogLevel)
	v.languageSig.Set(saved.Language)
	v.themeSig.Set(saved.Theme)
	v.backgroundSig.Set(saved.Background)
	v.proxyDraft.Set(saved.Proxy)
	v.proxySaved.Set(saved.Proxy)
	v.notifyEnabledSig.Set(saved.Notify.Enabled)
	v.notifyUpdatesSig.Set(saved.Notify.Updates)
	for kind, signals := range v.outcomes {
		if switches := saved.Notify.ForKind(kind); switches != nil && signals != nil {
			signals.success.Set(switches.Success)
			signals.failure.Set(switches.Failure)
		}
	}
	// A manager's override is written to the same file, so a refused one goes back
	// here as the app's own settings do. A write that took does not know it yet:
	// the list it changed arrives with the shell's next write to the inventory,
	// which restores the rows again from what the backend now reports.
	v.managers.restore(v.Data)
}

// EndSave installs what the backend now reports and the write's error, if any.
func (v *View) EndSave(err error, saved Snapshot) {
	v.ensure()
	v.managers.saving = false
	v.managers.detecting.Set(false)
	v.Revert(saved)
	if err != nil {
		v.err.Set(err.Error())
	}
}

// Background is the wash both windows draw in. The page holds it because a
// reverted write has to put the old one back, and because the window that is
// not this one draws it too.
func (v *View) Background() string { return v.background }

// BackgroundSig is the wash as a signal: a window bound to it repaints as soon
// as the user chooses another, so both windows change together rather than on
// the next save's answer.
func (v *View) BackgroundSig() *ui.Signal[string] {
	v.ensure()
	return v.backgroundSig
}

// generalCategory is the app's own behavior: how it looks, how it speaks, how it
// starts, and how it updates itself.
func (v *View) generalCategory(p kit.Palette) kit.SettingsCategory {
	return kit.SettingsCategory{
		ID:       categoryGeneral,
		Label:    locales.SettingsGeneral(),
		Icon:     icons.Settings(),
		Keywords: []string{"general", "application", "app"},
		Groups:   []kit.SettingsGroup{{Rows: v.generalRows(p)}},
	}
}

// generalRows is the General category's rows, in the order the page reads them:
// what the window looks like, then what the app does.
func (v *View) generalRows(p kit.Palette) []kit.SettingsRow {
	rows := []kit.SettingsRow{
		{
			Label:    locales.SettingsAppearance(),
			Keywords: []string{"theme", "appearance", "light", "dark"},
			Control:  func() { v.appearanceControl(p) },
		},
		{
			Label:       locales.SettingsBackground(),
			Description: locales.SettingsBackgroundDesc(),
			Keywords:    []string{"color", "colour", "background", "gradient", "wash"},
			// Ten presets, each with the color it names, need the row's width.
			Stacked: true,
			Control: func() { v.backgroundControl(p) },
		},
		{
			Label:    locales.SettingsLanguage(),
			Keywords: []string{"language", "locale"},
			Control:  func() { v.languageControl(p) },
		},
		{
			Label:       locales.SettingsStartupScan(),
			Description: locales.SettingsStartupScanDesc(),
			Keywords:    []string{"scan", "startup", "launch"},
			Control: func() {
				onUserChange(v.autoScanSig, &v.AutoScan, v.OnSetAutoScan)
				v.namedSwitch(p, v.autoScanSig, locales.SettingsStartupScanToggle())
			},
		},
		{
			Label:       locales.SettingsLogLevel(),
			Description: locales.SettingsLogLevelDesc(),
			Keywords:    []string{"log", "level", "debug", "verbose"},
			Control:     func() { v.logLevelControl(p) },
		},
		{
			Label:    locales.SettingsProxy(),
			Keywords: []string{"proxy", "network", "http", "socks", "mirror"},
			// A field and two buttons do not fit beside a title; stacked, they
			// get the row's width.
			Stacked: true,
			Control: func() { v.proxyControl(p) },
		},
	}
	return append(rows, v.updateRows(p)...)
}

// updateRows is the app's own updater: the way to ask now, and the two
// preferences the update window offers too. A build that cannot replace itself
// gets the button alone — the updater would never check, so its switches would
// answer a question that does not arise — and the window says why when the
// button is pressed.
func (v *View) updateRows(p kit.Palette) []kit.SettingsRow {
	rows := []kit.SettingsRow{{
		Label:       locales.AboutCheckUpdates(),
		Description: v.updatesDescription(),
		Keywords:    []string{"update", "upgrade", "newer", "latest", "version"},
		Control: func() {
			kit.Button(kit.ButtonOptions{
				Palette: p,
				Label:   locales.AboutCheckNow(),
				OnClick: func() {
					if v.OnCheckUpdates != nil {
						v.OnCheckUpdates()
					}
				},
			})
		},
	}}
	if !v.updatesEnabled {
		return rows
	}
	return append(rows,
		kit.SettingsRow{
			Label:       locales.AboutAutoCheck(),
			Description: locales.AboutAutoCheckDesc(),
			Keywords:    []string{"update", "automatic", "background", "check", "daily"},
			Control: func() {
				onUserChange(v.autoCheckSig, &v.autoCheck, v.OnSetAutoCheck)
				v.namedSwitch(p, v.autoCheckSig, locales.AboutAutoCheckToggle())
			},
		},
		kit.SettingsRow{
			Label:       locales.AboutAutoDownload(),
			Description: locales.AboutAutoDownloadDesc(),
			Keywords:    []string{"update", "automatic", "install", "quiet", "restart"},
			Control: func() {
				onUserChange(v.autoDownloadSig, &v.autoDownload, v.OnSetAutoDownload)
				v.namedSwitch(p, v.autoDownloadSig, locales.AboutAutoDownloadToggle())
			},
		},
	)
}

// updatesDescription says why the update rows are only partly there: a build that
// cannot replace itself has no background check to switch.
func (v *View) updatesDescription() string {
	if v.updatesEnabled {
		return ""
	}
	return locales.AboutUpdatesUnavailable()
}

// namedSwitch makes a switch that shows its track alone, named for assistive
// technology by what moving it does: the row's title beside it already says the
// setting, and a control named exactly like its caption reads twice.
func (v *View) namedSwitch(p kit.Palette, on *ui.Signal[bool], name string) {
	el := kit.Switch(p, on, "")
	el.Label(name)
}

// appearanceControl is the appearance: the system's, or one the user pinned.
// The palette follows the frame's dark state, so nothing else changes with it.
func (v *View) appearanceControl(p kit.Palette) {
	onUserChange(v.themeSig, &v.theme, v.OnSetTheme)
	kit.Select(kit.SelectOptions[string]{
		Palette: p,
		Value:   v.themeSig,
		Options: []string{"", "light", "dark"},
		Label:   appearanceLabel,
		Title:   locales.SettingsAppearance(),
		Width:   150,
	})
}

// backgroundControl is the wash the windows are painted with. Each preset shows
// the gradient it names as a small dot, so the choice reads as a palette rather
// than as ten names.
func (v *View) backgroundControl(p kit.Palette) {
	onUserChange(v.backgroundSig, &v.background, v.OnSetBackground)
	ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Wrap(true), s.Align(s.Center)).Children(func() {
		for _, wash := range v.backgrounds {
			v.backgroundChoice(p, wash)
		}
	})
}

// backgroundChoice is one preset in the palette: the dot of its gradient and what
// the catalogs call it, in a pill of its own that lifts when chosen. A window
// drawn in the default shows that preset chosen, though nothing is saved yet.
func (v *View) backgroundChoice(p kit.Palette, wash string) {
	chosen := func() bool { return v.washID(v.backgroundSig.Get()) == wash }
	name := washLabel(wash)
	el := ui.ButtonBase()
	el.Label(name)
	el.Style(
		s.Height(26), s.Padding(0, 9), s.Gap(6), s.Radius(13),
		s.Align(s.Center), s.Cursor(s.CursorDefault), s.FontSize(12),
		ui.Animate(&ui.Transition{Colors: true, Shadow: true, Animation: ui.Snappy}),
		s.Dynamic(func() s.Attr {
			if chosen() {
				return s.Of(
					kit.Pill(p),
					s.BorderWidth(1), s.BorderColor(p.Accent),
					s.Shadow(p.RaiseShadow), s.TextColor(p.Text),
				)
			}
			return s.Of(
				s.Background(s.Transparent),
				s.BorderWidth(1), s.BorderColor(s.Transparent),
				s.Hover(s.Background(p.RowHover)), s.TextColor(p.TextMuted),
			)
		}),
	)
	el.Children(func() {
		washDot(wash)
		ui.Text(name).Style(s.SingleLine(true))
	})
	el.OnClick(func() { v.backgroundSig.Set(wash) })
}

// washID is the wash a value names: the value itself when this build offers it,
// and the default for one it does not, or for none at all — which is the wash
// the windows draw.
func (v *View) washID(value string) string {
	if slices.Contains(v.backgrounds, value) {
		return value
	}
	return kit.DefaultWash
}

// washDot paints a wash small: its own three stops, paired for the light and the
// dark appearance, rather than its palette. A palette is made for the wash a
// window shows, and ten of them would spend the colors the style tables tell
// apart.
func washDot(wash string) ui.Element {
	w := kit.WashByID(wash)
	stops := make([]ui.GradientStop, 0, len(w.Light))
	for i := range w.Light {
		stops = append(stops, ui.GradientStop{
			Color: s.LightDark(w.Light[i], w.Dark[i]),
			At:    float32(i) / float32(len(w.Light)-1),
		})
	}
	return ui.Box().Style(
		s.Size(12), s.Radius(6), s.Shrink(0),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border),
		ui.GradientFill(ui.LinearGradient{Stops: stops, Angle: 160, Oklab: true}),
	)
}

// logLevelControl chooses how much the app writes to its log file.
func (v *View) logLevelControl(p kit.Palette) {
	onUserChange(v.logLevelSig, &v.logLevel, v.OnSetLogLevel)
	kit.Select(kit.SelectOptions[string]{
		Palette: p,
		Value:   v.logLevelSig,
		Options: v.levels,
		Label:   logLevelLabel,
		Title:   locales.SettingsLogLevel(),
		Width:   130,
	})
}

// languageControl chooses the language the app speaks, or follows the desktop.
func (v *View) languageControl(p kit.Palette) {
	onUserChange(v.languageSig, &v.language, v.OnSetLanguage)
	kit.Select(kit.SelectOptions[string]{
		Palette: p,
		Value:   v.languageSig,
		Options: append([]string{""}, v.languages...),
		Label: func(tag string) string {
			if tag == "" {
				return systemLanguageLabel(v.languageSig.Peek())
			}
			return languageLabel(tag)
		},
		Title: locales.SettingsLanguage(),
		// Wide enough for the system choice to name the language it follows.
		Width: 200,
	})
}

// proxyControl is the proxy every manager's tool and the app's own requests go
// through. Empty follows the environment the app was started with, which is what
// a user who configured one there expects. The field is a draft like a manager's
// path: Enter or Apply sends it, and a write that answers with another value puts
// the field back. The other button fills in the desktop's own proxy, for the case
// where System Settings has one and the environment the app inherited does not.
func (v *View) proxyControl(p kit.Palette) {
	ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
		kit.TextField(kit.TextFieldOptions{
			Palette:     p,
			Value:       v.proxyDraft,
			Placeholder: locales.SettingsProxyPlaceholder(),
			Label:       locales.SettingsProxy(),
			Grow:        true,
			OnSubmit:    v.applyProxy,
		})
		use := kit.GhostButton(p, locales.SettingsProxyUseSystem(), func() {
			v.proxyDraft.Set(v.systemProxy)
			v.applyProxy()
		})
		use.Label(locales.SettingsProxyUseSystem())
		if v.systemProxy != "" {
			// The tip says what the button will fill in; the button itself
			// stays short, so the row does not grow with the address.
			use.Tooltip(v.systemProxy)
		}
		use.Disabled(func() bool {
			return v.systemProxy == "" || strings.TrimSpace(v.proxyDraft.Get()) == v.systemProxy
		})
		apply := kit.GhostButton(p, locales.SettingsApply(), v.applyProxy)
		apply.Label(locales.SettingsProxyApply())
		apply.Disabled(func() bool {
			return strings.TrimSpace(v.proxyDraft.Get()) == v.proxySaved.Get()
		})
	})
}

// applyProxy sends the draft when it differs from what the backend reports. The
// value is checked by the backend, which rejects an address it cannot use and
// says so above the surface.
func (v *View) applyProxy() {
	value := strings.TrimSpace(v.proxyDraft.Peek())
	if value == v.proxy || v.OnSetProxy == nil {
		return
	}
	v.OnSetProxy(value)
}

// notifyCategory is the notifications page: the master switch first, then which
// of them the app sends. Every switch here is about system notifications — what
// the app says while the window is not in front. An in-app toast is the window
// saying what just happened, and none of these turn it off.
func (v *View) notifyCategory(p kit.Palette) kit.SettingsCategory {
	return kit.SettingsCategory{
		ID:    "notifications",
		Label: locales.SettingsNotifications(),
		Icon:  icons.Bell(),
		Groups: []kit.SettingsGroup{
			{Rows: []kit.SettingsRow{{
				Label:    locales.SettingsNotifyMaster(),
				Keywords: []string{"notifications", "system", "announce", "silence"},
				Control: func() {
					onUserChange(v.notifyEnabledSig, &v.notify.Enabled, v.OnSetNotifyEnabled)
					v.namedSwitch(p, v.notifyEnabledSig, locales.SettingsNotifyMasterToggle())
				},
			}}},
			{
				Title: locales.SettingsNotifyOperations(),
				Rows:  v.notifyOperationRows(p),
			},
			{
				Title: locales.SettingsNotifyUpdates(),
				Rows: []kit.SettingsRow{{
					Label:       locales.SettingsNotifyUpdatesOn(),
					Description: locales.SettingsNotifyUpdatesDesc(),
					Keywords:    []string{"updates", "outdated", "newer version", "scan"},
					Control: func() {
						onUserChange(v.notifyUpdatesSig, &v.notify.Updates, v.OnSetNotifyUpdates)
						sw := kit.Switch(p, v.notifyUpdatesSig, "")
						sw.Label(locales.SettingsNotifyUpdatesToggle())
						// The switches under the master one are read-only while
						// it is off: the choices are kept, not forgotten, so
						// turning notifications back on restores what they were.
						sw.Disabled(func() bool { return !v.notifyEnabledSig.Get() })
					},
				}},
			},
		},
	}
}

// notifyOperationRows is one row per operation, each with the two outcomes it
// can end in: a user may want to hear about a failed uninstall without hearing
// about every update that finished.
func (v *View) notifyOperationRows(p kit.Palette) []kit.SettingsRow {
	rows := make([]kit.SettingsRow, 0, len(v.notifyKinds))
	for _, kind := range v.notifyKinds {
		k := kind
		signals := v.outcomes[k]
		if signals == nil || signals.success == nil {
			continue
		}
		rows = append(rows, kit.SettingsRow{
			Label:    notifyLabel(k),
			Keywords: []string{string(k), "success", "failure"},
			// Two choices need the row's width; stacked, they line up under the
			// operation they belong to instead of beside its title.
			Stacked: true,
			Control: func() {
				ui.Row().Style(s.Gap(4), s.Wrap(true), s.Align(s.Center)).Children(func() {
					v.outcomeBox(p, k, signals, true)
					v.outcomeBox(p, k, signals, false)
				})
			},
		})
	}
	return rows
}

// outcomeBox is one outcome's check box.
func (v *View) outcomeBox(p kit.Palette, kind tasks.Kind, signals *outcomeSignals, succeeded bool) {
	value, label := signals.failure, locales.SettingsNotifyFailure()
	if succeeded {
		value, label = signals.success, locales.SettingsNotifySuccess()
	}
	switches := v.notify.ForKind(kind)
	if switches == nil {
		return
	}
	saved := &switches.Failure
	if succeeded {
		saved = &switches.Success
	}
	onUserChange(value, saved, func(on bool) {
		if v.OnSetNotify != nil {
			v.OnSetNotify(kind, succeeded, on)
		}
	})
	box := kit.Checkbox(p, value, label)
	// Three "Failure" boxes on one page would read the same to a screen reader:
	// the accessible name says which operation it belongs to.
	box.Label(locales.SettingsNotifyOutcome(notifyLabel(kind), label))
	box.Disabled(func() bool { return !v.notifyEnabledSig.Get() })
}

// Notifies reports whether a finished operation of this kind and outcome is
// announced. The master switch is read here, so no caller has to remember it.
func (v *View) Notifies(kind tasks.Kind, succeeded bool) bool {
	outcome := v.notify.ForKind(kind)
	if outcome == nil || !v.notify.Enabled {
		return false
	}
	if succeeded {
		return outcome.Success
	}
	return outcome.Failure
}

// NotifiesUpdates reports whether a scan that finds updates says so, under the
// master switch.
func (v *View) NotifiesUpdates() bool {
	return v.notify.Enabled && v.notify.Updates
}

// Notify is what the app announces with a system notification: the master
// switch, each finished operation by how it ended, and a scan that finds updates.
// It is the page's state and part of a Snapshot, so the shell can report what the
// backend says after a write.
type Notify struct {
	Enabled   bool
	Install   Outcome
	Update    Outcome
	Uninstall Outcome
	Updates   bool
}

// Outcome is one operation's two switches: it finished, or it failed.
type Outcome struct {
	Success, Failure bool
}

// ForKind is the switches of one operation, nil for a kind this build does not
// know. Exported because the shell's tests read what a write answered with.
func (n *Notify) ForKind(kind tasks.Kind) *Outcome {
	switch kind {
	case tasks.KindInstall:
		return &n.Install
	case tasks.KindUpdate:
		return &n.Update
	case tasks.KindUninstall:
		return &n.Uninstall
	}
	return nil
}

// NotifyFrom reads the switches the backend reports, which is what the page
// starts with and what a write answers with.
func NotifyFrom(service inventory.Service) Notify {
	notify := Notify{
		Enabled: service.NotificationsEnabled(),
		Updates: service.NotifyUpdates(),
	}
	for _, kind := range service.NotificationKinds() {
		if outcome := notify.ForKind(kind); outcome != nil {
			outcome.Success = service.Notifications(kind, true)
			outcome.Failure = service.Notifications(kind, false)
		}
	}
	return notify
}

// notifyLabel names an operation in the notifications list, the way the tasks
// page names it.
func notifyLabel(kind tasks.Kind) string {
	switch kind {
	case tasks.KindInstall:
		return locales.TasksKindInstall()
	case tasks.KindUpdate:
		return locales.TasksKindUpdate()
	case tasks.KindUninstall:
		return locales.TasksKindUninstall()
	default:
		return string(kind)
	}
}

// tasksCategory is the tasks page: what the app keeps of the jobs it ran, and
// the one action that drops it.
func (v *View) tasksCategory(p kit.Palette) kit.SettingsCategory {
	return kit.SettingsCategory{
		ID:       "tasks",
		Label:    locales.SettingsTasks(),
		Icon:     icons.ListTodo(),
		Keywords: []string{"tasks", "console", "history"},
		Groups: []kit.SettingsGroup{{
			Footer: locales.SettingsTasksDesc(),
			Rows: []kit.SettingsRow{{
				Label:    locales.SettingsHistory(),
				Keywords: []string{"tasks", "history", "console", "clear"},
				Control: func() {
					clear := kit.Button(kit.ButtonOptions{
						Palette: p,
						Label:   locales.SettingsClearHistory(),
						OnClick: func() { v.clearOpen.Set(true) },
					})
					clear.Style(s.TextColor(p.Danger))
				},
			}},
		}},
	}
}

// clearDialog says what clearing drops and asks once. The confirm is a danger
// button, not a hold: the history is a record, not the package the record is
// about, and it stops growing back the moment the app runs again.
func (v *View) clearDialog(p kit.Palette) {
	kit.Dialog(p, v.clearOpen, func(panel ui.Element) {
		panel.Label(locales.SettingsClearHistory())
		panel.Style(s.Width(420))
		kit.DialogTitle(p, locales.SettingsClearHistory())
		ui.Text(locales.SettingsClearHistoryMessage()).Style(
			s.FontSize(12), s.TextColor(p.TextMuted), s.Wrap(true),
		)
		kit.DialogActions(func() {
			kit.OutlineButton(p, locales.CommonCancel(), func() { v.clearOpen.Set(false) })
			kit.DangerButton(p, locales.SettingsClearHistoryConfirm(), func() {
				v.clearOpen.Set(false)
				if v.OnClearHistory != nil {
					v.OnClearHistory()
				}
			})
		})
	})
}

// aboutCategory is what this build is and where it keeps its files. Each fact is
// a row of its own so the search field can reach it; a fact that is a place
// rather than a word carries the way to it, and the path itself is the row's
// value so a long one is cut rather than pushing the row wide.
func (v *View) aboutCategory(p kit.Palette) kit.SettingsCategory {
	subtitle := ""
	if v.about.Version != "" {
		subtitle = "v" + strings.TrimPrefix(v.about.Version, "v")
	}
	return kit.SettingsCategory{
		ID:       "about",
		Label:    locales.SettingsAbout(),
		Icon:     icons.Info(),
		Hero:     func() { settingsHero(p, uiassets.AppLogo(), "UniPac", subtitle, true) },
		Keywords: []string{"about", "version", "build"},
		Groups:   []kit.SettingsGroup{{Rows: v.aboutRows(p)}},
	}
}

// settingsHero renders a centered large icon with title and optional subtitle
// at the top of a settings category page (About and package managers).
func settingsHero(p kit.Palette, logo ui.ImageSource, title, subtitle string, rounded bool) {
	if logo == nil {
		return
	}
	ui.Column().Style(
		s.Width(s.Fill), s.Align(s.Center), s.Gap(6),
		s.Padding(6, 0, 4, 0),
	).Children(func() {
		img := ui.Image(func() ui.ImageSource { return logo }).Fit(ui.Contain).Style(
			s.Width(64), s.Height(64), s.Shrink(0),
		)
		if rounded {
			img.Style(s.Radius(14), s.Overflow(s.Clip))
		}
		if title != "" {
			ui.Text(title).Style(
				s.FontSize(16), s.FontWeight(s.Semibold), s.TextColor(p.Text),
				s.Padding(4, 0, 0, 0),
			)
		}
		if subtitle != "" {
			ui.Text(subtitle).Style(
				s.FontSize(12), s.TextColor(p.TextMuted),
			)
		}
	})
}

// aboutRows is the About category's rows.
func (v *View) aboutRows(p kit.Palette) []kit.SettingsRow {
	rows := []kit.SettingsRow{
		{
			Label:    locales.AboutVersion(),
			Keywords: []string{"version", "build"},
			Control:  func() { factValue(parts.OrDash(v.about.Version)) },
		},
		{
			Label:    locales.AboutGo(),
			Keywords: []string{"go", "runtime", "built"},
			Control:  func() { factValue(parts.OrDash(v.about.Go)) },
		},
	}
	for _, module := range v.about.Modules {
		name, version, _ := strings.Cut(module, " ")
		rows = append(rows, kit.SettingsRow{
			Label:    name,
			Keywords: []string{"module", "dependency", "toolkit"},
			Control:  func() { factValue(parts.OrDash(version)) },
		})
	}
	rows = append(rows,
		linkRow(locales.AboutDataDir(), []string{"data", "folder", "path", "storage"}, func() { v.dataDirLink(p) }),
		linkRow(locales.AboutRepository(), []string{"github", "repository", "source", "browser"}, func() { v.repositoryLink(p) }),
		// The report is the one thing here that is done rather than read, so it
		// is the last row of the category, drawn as its own button.
		kit.SettingsRow{
			Label:    locales.AboutCopy(),
			Keywords: []string{"copy", "diagnostics", "report", "bug", "clipboard"},
			Control:  func() { v.copyDiagnosticsButton(p) },
		},
	)
	return rows
}

// linkRow is a fact the user can act on, drawn as the address itself: a link to
// click in place, as on a web page, rather than a button beside it.
func linkRow(title string, keywords []string, link func()) kit.SettingsRow {
	return kit.SettingsRow{
		Label:    title,
		Keywords: keywords,
		Control:  link,
	}
}

// dataDirLink is the folder the app writes to, which the file manager opens. A
// link is a text node, so its visible words are its address and its name for
// assistive technology: the tooltip says what clicking it does.
func (v *View) dataDirLink(p kit.Palette) {
	if v.about.DataDir == "" || v.OnOpenPath == nil {
		ui.Text(parts.OrDash(v.about.DataDir)).Style(s.FontSize(12), s.NoShrink(true))
		return
	}
	path := v.about.DataDir
	// The row shows the folder under ~, so the address has room; the tooltip and
	// the click carry the whole of it. A long address loses its start, not its
	// end: the folder the app writes to is what the name has to keep in view.
	link := kit.LinkButton(p, util.ShortPath(path), func() { v.OnOpenPath(path) })
	link.Style(s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0))
	link.Tooltip(locales.AboutOpen(locales.AboutDataDir()))
}

// repositoryLink is where the source lives, which the browser opens.
func (v *View) repositoryLink(p kit.Palette) {
	if v.about.Repository == "" || v.OnOpenURL == nil {
		ui.Text(parts.OrDash(v.about.Repository)).Style(s.FontSize(12), s.NoShrink(true))
		return
	}
	url := v.about.Repository
	link := kit.LinkButton(p, url, func() { v.OnOpenURL(url) })
	link.Style(s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0))
	link.Tooltip(locales.AboutRepositoryOpen())
}

// factValue is a read-only answer where a control would be: one line, and its own
// width, so the title beside it gives way instead of squeezing the answer into an
// ellipsis.
func factValue(value string) {
	ui.Text(value).Style(s.FontSize(12), s.SingleLine(true), s.Shrink(0), s.Ellipsis("…"))
}

// copyDiagnosticsButton is the control that puts the build and every manager's
// state on the clipboard, which is what a bug report opens with.
func (v *View) copyDiagnosticsButton(p kit.Palette) {
	btn := kit.Button(kit.ButtonOptions{
		Palette: p,
		Label:   locales.AboutCopy(),
		Icon:    icons.Copy(),
		OnClick: v.copyDiagnostics,
	})
	btn.Style(s.Shrink(0))
}

// copyDiagnostics puts the report on the clipboard and says it did.
func (v *View) copyDiagnostics() {
	if v.ctx == nil {
		return
	}
	v.ctx.WriteClipboard(v.diagnostics())
	kit.ToastInfo(v.ctx, locales.ToastDiagnosticsCopied())
}

// diagnostics is what a user pastes into a bug report: the build, where it keeps
// its files, and what each manager claims.
func (v *View) diagnostics() string {
	var b strings.Builder
	line := func(label, value string) {
		b.WriteString(label + ": " + value + "\n")
	}
	line("UniPac", v.about.Version)
	line(locales.AboutGo(), v.about.Go)
	for _, module := range v.about.Modules {
		name, version, _ := strings.Cut(module, " ")
		line(name, version)
	}
	line(locales.AboutDataDir(), v.about.DataDir)
	line(locales.AboutRepository(), v.about.Repository)
	counts := v.managers.countsFor(v.Data)
	for _, info := range v.Data.Managers {
		state := "off"
		switch {
		case !info.Available:
			state = "missing"
		case info.Enabled:
			state = "on"
		}
		fields := []string{info.Name, info.Version, state,
			locales.SettingsPackageCount(counts[info.ID])}
		if missing := parts.UnsupportedCapabilities(info.Capabilities); missing != "" {
			fields = append(fields, missing)
		}
		b.WriteString(strings.Join(fields, " · ") + "\n")
	}
	return b.String()
}

// SetUpdatePreferences puts the updater's choices into the rows after they changed
// elsewhere — its own window offers the same two switches — and reports whether
// either moved. It runs on the UI thread.
func (v *View) SetUpdatePreferences(autoCheck, autoDownload bool) bool {
	if v.autoCheck == autoCheck && v.autoDownload == autoDownload {
		return false
	}
	v.autoCheck, v.autoDownload = autoCheck, autoDownload
	v.ensure()
	v.autoCheckSig.Set(autoCheck)
	v.autoDownloadSig.Set(autoDownload)
	return true
}

// onUserChange sends a control's change to the backend as the user makes it,
// and takes the value into the field at once: a surface remade while the write
// is in flight — choosing a background repaints this one at once — finds the
// control and the field agreeing, and sends nothing twice. A save's answer still
// decides what the field holds, so a refused write puts the control back, and a
// signal a save put back is not sent again, which keeps a reverted write from
// saving itself.
func onUserChange[T comparable](sig *ui.Signal[T], field *T, set func(T)) {
	ui.Watch(sig.Get, func(value, prev T) {
		if value == prev || value == *field || set == nil {
			return
		}
		*field = value
		set(value)
	})
}

// appearanceLabel names one appearance choice. The empty value is the system's.
func appearanceLabel(value string) string {
	switch value {
	case "light":
		return locales.AppearanceLight()
	case "dark":
		return locales.AppearanceDark()
	default:
		return locales.AppearanceSystem()
	}
}

// washLabels name the backgrounds the catalogs offer. A wash this build does not
// know reads as the default rather than showing the raw token.
var washLabels = map[string]func() string{
	"amber": locales.BackgroundAmber,
	"mist":  locales.BackgroundMist,
	"sand":  locales.BackgroundSand,
	"slate": locales.BackgroundSlate,
	"paper": locales.BackgroundPaper,
}

// washLabel names one background preset the way the choice shows it.
func washLabel(value string) string {
	if label, ok := washLabels[value]; ok {
		return label()
	}
	return locales.BackgroundAmber()
}

// logLevelLabels name the levels the backend offers. A level this build does
// not know reads as unknown rather than showing the raw token.
var logLevelLabels = map[string]func() string{
	"debug": locales.LogLevelDebug,
	"info":  locales.LogLevelInfo,
	"warn":  locales.LogLevelWarn,
	"error": locales.LogLevelError,
}

func logLevelLabel(level string) string {
	if label, ok := logLevelLabels[level]; ok {
		return label()
	}
	return locales.LogLevelUnknown()
}

// languageLabel names a language in that language, so a reader can find their
// own even when the app currently shows another. The empty tag is the system
// choice, which the app's own language names.
func languageLabel(tag string) string {
	if tag == "" {
		return locales.SettingsLanguageSystem()
	}
	// CLDR knows zh-CN as 中文; the app's Chinese catalog is Simplified, so name
	// it by its script instead.
	if tag == "zh-CN" {
		tag = "zh-Hans"
	}
	if name := i18n.Autonym(tag); name != "" {
		return name
	}
	return tag
}

// systemLanguageLabel names the choice that follows the desktop. While the app
// follows it, the language it shows is the desktop's answer, so the choice says
// which language that is. With a language pinned the app cannot see what the
// desktop would have chosen, and the choice stays plain rather than guess.
func systemLanguageLabel(chosen string) string {
	if chosen != "" {
		return locales.SettingsLanguageSystem()
	}
	current := i18n.Locale()
	if current == "" {
		return locales.SettingsLanguageSystem()
	}
	return locales.SettingsLanguageSystemNamed(languageLabel(current))
}
