// Package views holds UniPac's native interface: the window shells that compose
// the pages, the background jobs they start, and the quit and notification
// handling around them. The pages themselves are separate packages; see
// views/inventory, views/parts, views/list, views/search, views/settings and
// views/tasks.
//
// The interface is retained: a window's view runs once, and everything that
// moves afterwards is bound to a signal. A job off the UI thread publishes
// through Window.Update, which runs it on the UI thread with the window's
// context; nothing invalidates a window by hand, and nothing rereads state in a
// build pass.
package views

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/RUBisco0211/unipac/source/backend/core/manager"
	"github.com/RUBisco0211/unipac/source/backend/tasks"
	"github.com/RUBisco0211/unipac/source/backend/util"
	"github.com/RUBisco0211/unipac/source/locales"
	"github.com/RUBisco0211/unipac/source/views/dock"
	"github.com/RUBisco0211/unipac/source/views/flight"
	"github.com/RUBisco0211/unipac/source/views/inventory"
	"github.com/RUBisco0211/unipac/source/views/kit"
	"github.com/RUBisco0211/unipac/source/views/list"
	"github.com/RUBisco0211/unipac/source/views/parts"
	"github.com/RUBisco0211/unipac/source/views/search"
	"github.com/RUBisco0211/unipac/source/views/settings"
	taskspage "github.com/RUBisco0211/unipac/source/views/tasks"
	"github.com/RUBisco0211/unipac/source/views/uiassets/icons"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Page identifies the page shown in the content area.
type Page int

const (
	PagePackages Page = iota
	PageOutdated
	PageSearch
	PageTasks
)

// pageMotion is how the content area changes page: the arriving page fades in
// from just below, and the page that leaves is gone at once.
//
// There is no Exit on purpose. A table does not find its width until it is laid
// out, so a copy of the page on its way out would draw a narrower table for the
// length of the transition. Size and Position stay out of the transition for the
// same reason: a page whose table finds its width a frame after the switch takes
// that width at once, and only the pose rises.
var pageMotion = ui.Animate(&ui.Transition{
	Animation: ui.Animation{Duration: 200 * time.Millisecond},
	Colors:    true,
	Opacity:   true,
	Pose:      true,
})

// samePages compares the slices the history signal holds, so that setting it
// again wakes nothing.
func samePages(a, b []Page) bool { return slices.Equal(a, b) }

// UI is the retained state of the main window.
type UI struct {
	svc inventory.Service
	// data is the inventory the pages read and the jobs change, and inv its
	// signals, which the shell's own counts bind to.
	data *inventory.Data
	inv  inventory.Signals

	win *mygo.Window
	// settingsWin is the settings window, nil until it is first asked for and
	// again once it is closed. Settings are a config file changed now and then,
	// not a page of the package lists.
	settingsWin *mygo.Window

	// sideWidth is the sidebar's width, kept here rather than in the shell so
	// that it survives the shell being remade in another wash, and sideHidden
	// whether the user put the sidebar away, for the same reason.
	sideWidth  *ui.Signal[float32]
	sideHidden *ui.Signal[bool]

	// page is the page showing, history the pages visited, and cursor where in
	// that history the window is. backDisabled and forwardDisabled are what the
	// header's arrows are disabled by, which is the ends of the history.
	page            *ui.Signal[Page]
	history         *ui.Signal[[]Page]
	cursor          *ui.Signal[int]
	backDisabled    *ui.Signal[bool]
	forwardDisabled *ui.Signal[bool]

	installed *list.View
	outdated  *list.View
	search    *search.View
	tasks     *taskspage.View
	settings  *settings.View
	// wash is the wash both windows draw in: the settings page's own signal, so
	// choosing another one repaints both windows at once. The windows' shells are
	// remade in it, which is why the page state lives on the pages, not on the
	// shells.
	wash *ui.Signal[string]

	// openSettings shows the settings window. It is a field rather than a method
	// call so a test can watch the sidebar item and the shortcut without a native
	// window behind them; Run installs it.
	openSettings func()

	// saving says a settings write is running; pendingSaves holds the writes
	// that arrived meanwhile, which run in order when it lands.
	saving       bool
	pendingSaves []func()
	// saved, when set, is called as a write lands, on the goroutine that
	// publishes its answer: a test uses it to know the write is over rather
	// than to leave its goroutine running into the next test.
	saved func()

	// quitOpen shows the window's own quit dialog, and quitPending says how many
	// tasks it is about. quitAccepted is set once the user chose to leave
	// anyway, so the close and quit handlers stop standing in the way.
	quitOpen     *ui.Signal[bool]
	quitPending  int
	quitAccepted atomic.Bool
	// quitApp leaves the app. It is a field so a test can answer the dialog
	// without an event loop behind it.
	quitApp func()

	// elevationGate serialises administrator-privilege prompts so concurrent
	// tasks never overwrite each other's dialog.
	elevationGate  chan struct{}
	elevSeq        atomic.Uint64
	elevOpen       *ui.Signal[bool]
	elevReq        *ui.Signal[util.ElevationRequest]
	elevBiometrics *ui.Signal[bool]
	elevRemember   *ui.Signal[bool]
	// elevActiveID is the request ID currently shown on the UI thread.
	elevActiveID uint64
	elevMu       sync.Mutex
	elevOwnerID  uint64
	elevAnswer   chan elevationDecision
	// restoreWindow brings the main window back from minimized/hidden state
	// before showing an in-app modal dialog; Run installs bringWindowToFront.
	restoreWindow func()
	// Platform elevation hooks; Run installs the real util implementations and
	// tests override them without touching OS prompts or Keychain.
	promptPassword         func(ctx context.Context, title, message string) (string, error)
	biometricsAvailable    func() bool
	authenticateBiometrics func(ctx context.Context, reason string) error
	hasSavedPassword       func() bool
	loadSavedPassword      func() (string, error)
	savePassword           func(password string) error
	deleteSavedPassword    func() error

	// tasksButton is the header's tasks button, which the flight from a task's
	// control lands on, and jobFlight carries a package icon there.
	tasksButton ui.Element
	jobFlight   flight.Flight

	// toasts changes as a job queues an outcome, so the window shows it in the
	// frame that follows, on the thread that may add toasts.
	toasts *ui.Signal[int]

	// knownTasks is the last state seen for each task, so the listener can tell
	// a task that just finished from one whose history was loaded.
	knownTasks map[string]tasks.State

	// announcedUpdates is how many updates the last system notification named, so
	// a scan that finds the same number again stays quiet.
	announcedUpdates int
	// notifyUpdates tells the user that this many packages have a newer version.
	// It is a field so a test can answer it without the system's notifications;
	// Run installs the real one.
	notifyUpdates func(count int)
}

// New builds the window state. Everything the pages need is loaded here, so no
// view has to touch the backend.
func New(service inventory.Service) *UI {
	data := inventory.New(service)
	u := &UI{
		svc:             service,
		data:            data,
		inv:             data.Bind(),
		sideWidth:       ui.NewSignal[float32](kit.SidebarDefault),
		sideHidden:      ui.NewSignal(false),
		page:            ui.NewSignal(PagePackages),
		history:         ui.NewSignalFunc([]Page{PagePackages}, samePages),
		cursor:          ui.NewSignal(0),
		backDisabled:    ui.NewSignal(true),
		forwardDisabled: ui.NewSignal(true),
		quitOpen:        ui.NewSignal(false),
		elevationGate:   make(chan struct{}, 1),
		elevOpen:        ui.NewSignal(false),
		elevReq:         ui.NewSignal(util.ElevationRequest{}),
		elevBiometrics:  ui.NewSignal(false),
		elevRemember:    ui.NewSignal(true),
		toasts:          ui.NewSignal(0),
	}
	u.installed = &list.View{
		Data:         u.data,
		AllowRemove:  true,
		OnRefresh:    u.Refresh,
		OnUpdate:     u.Update,
		OnRemove:     u.Remove,
		OnBulkUpdate: u.BulkUpdate,
		OnBulkRemove: u.BulkRemove,
		OnDetail:     u.PackageDetail,
		OnOpenURL:    u.OpenURL,
		OnReveal:     u.RevealPath,
	}
	u.outdated = &list.View{
		Data:         u.data,
		OutdatedOnly: true,
		OnRefresh:    u.Refresh,
		OnUpdate:     u.Update,
		OnBulkUpdate: u.BulkUpdate,
		OnDetail:     u.PackageDetail,
		OnOpenURL:    u.OpenURL,
		OnReveal:     u.RevealPath,
	}
	u.search = &search.View{
		Data:             u.data,
		Submit:           u.Search,
		OnInstall:        u.Install,
		OnUpdate:         u.Update,
		OnVersions:       u.Versions,
		OnInstallVersion: u.InstallVersion,
		OnDetail:         u.PackageDetail,
		OnOpenURL:        u.OpenURL,
		OnReveal:         u.RevealPath,
	}
	u.tasks = &taskspage.View{
		Data: u.data,
		// The dock opens to the height of about six rows of output, and its edge
		// is what changes it. Label names the edge for assistive technology.
		Console:  dock.State{Label: locales.TasksResizePanel()},
		OnRetry:  u.RetryTask,
		OnCancel: u.CancelTask,
		OnSelect: u.loadTaskOutput,
	}
	u.tasks.Apply(service.ListTasks())
	u.knownTasks = taskStates(u.tasks.All())
	u.settings = settings.New(service, u.data)
	u.settings.OnSetAutoScan = u.SetAutoScanOnLaunch
	u.settings.OnSetLogLevel = u.SetLogLevel
	u.settings.OnSetLanguage = u.SetLanguage
	u.settings.OnSetTheme = u.SetTheme
	u.settings.OnSetNotifyEnabled = u.SetNotificationsEnabled
	u.settings.OnSetNotify = u.SetNotifications
	u.settings.OnSetNotifyUpdates = u.SetNotifyUpdates
	u.settings.OnSetBackground = u.SetBackground
	u.settings.OnSetProxy = u.SetProxy
	u.settings.OnSetManagerEnabled = u.SetManagerEnabled
	u.settings.OnSetManagerPath = u.SetManagerExecPath
	u.settings.OnReloadManagers = u.ReloadManagers
	u.settings.OnOpenPath = u.OpenPath
	u.settings.OnOpenURL = u.OpenURL
	u.settings.OnClearHistory = u.ClearTaskHistory
	u.settings.OnSetAutoCheck = u.SetAutoCheckUpdates
	u.settings.OnSetAutoDownload = u.SetAutoDownloadUpdates
	u.settings.OnCheckUpdates = u.CheckForUpdates
	u.wash = u.settings.BackgroundSig()
	// The update window offers the same two choices, so the page is told when
	// they change rather than owning them.
	service.SetUpdateListener(u.applyUpdatePreferences)
	return u
}

// Run creates the main window. Call it on the UI thread from WhenReady.
func (u *UI) Run() {
	// MainWindowOptions hands the shell the wash it is given; the wash is a
	// setting the user changes while the window is open, so the view is made
	// here instead, following the settings page's signal.
	options := kit.MainWindowOptions("UniPac", 1180, 780, kit.SidebarShellOptions{
		Vibrancy: true,
		StateKey: "main",
	})
	// The kit's floor suits a window with less in it; the package table needs
	// the room the shell has always asked for.
	options.MinWidth, options.MinHeight = 1024, 620
	options.Content = ui.View(u.mainView)
	win := mygo.NewWindow(options)
	u.win = win
	u.openSettings = u.showSettings
	win.OnClose(func(e *mygo.CloseEvent) {
		if u.quitAccepted.Load() {
			return
		}
		pending := u.svc.UnfinishedTasks()
		slog.Info("views: window close requested", "pending", pending)
		if pending > 0 {
			e.PreventDefault()
			u.askToQuit(pending)
		}
	})
	// Cmd+Q and the app menu quit without asking the window first.
	mygo.App.OnBeforeQuit(func(e *mygo.QuitEvent) {
		if u.quitAccepted.Load() {
			return
		}
		pending := u.svc.UnfinishedTasks()
		slog.Info("views: quit requested", "pending", pending)
		if pending > 0 {
			e.PreventDefault()
			u.askToQuit(pending)
		}
	})
	win.OnClosed(func() { mygo.App.Quit() })
	// Task output arrives off the UI thread; the listener posts one update for
	// each burst. It captures the window here, because u.win is only written on
	// the UI thread.
	u.svc.SetTaskListener(func() {
		list := u.svc.ListTasks()
		win.Update(func() {
			previous := u.knownTasks
			u.tasks.Apply(list)
			u.announceTaskResults(previous, list)
			u.knownTasks = taskStates(list)
		})
	})
	u.restoreWindow = func() { bringWindowToFront(win) }
	u.promptPassword = util.PromptSystemPassword
	u.biometricsAvailable = util.BiometricsAvailable
	u.authenticateBiometrics = util.AuthenticateBiometrics
	u.hasSavedPassword = util.HasSavedElevationPassword
	u.loadSavedPassword = util.LoadSavedElevationPassword
	u.savePassword = util.SaveElevationPassword
	u.deleteSavedPassword = util.DeleteSavedElevationPassword
	u.svc.SetElevationHandler(func(ctx context.Context, req util.ElevationRequest) (string, error) {
		return u.handleElevation(win.Update, ctx, req)
	})
	u.notifyUpdates = u.systemNotifyUpdates
	mygo.App.OnNotificationClick(func(id string) {
		if id == "unipac-updates" {
			win.Update(func() { u.openOutdated() })
			return
		}
		taskID, ok := strings.CutPrefix(id, "unipac-task-")
		if !ok {
			return
		}
		win.Update(func() { u.openTask(taskID) })
	})
	slog.Debug("views: main window created")
	if u.settings.AutoScan {
		u.Refresh()
	}
}

// mainView makes the main window as the wash changes: the shell in that wash,
// with the page it shows kept by the page's own state.
func (u *UI) mainView() {
	ui.DynamicOn(u.wash.Get, func(wash string) {
		kit.NewSidebarShell(u.sidebarOptions(wash))
	})
}

// sidebarOptions describes the main window's shell in a wash.
func (u *UI) sidebarOptions(wash string) kit.SidebarShellOptions {
	return kit.SidebarShellOptions{
		Wash:     wash,
		Vibrancy: true,
		StateKey: "main",
		Width:    u.sideWidth,
		// The sidebar hides behind Cmd+B and the button in its top row.
		SidebarHidden: u.sideHidden,
		ToggleLabel:   locales.SidebarToggle(),
		Sidebar:       func() { u.sidebar(wash) },
		Footer:        func() { u.sidebarFooter(wash) },
		Leading:       func(header ui.Element) { u.historyButtons(wash) },
		Title:         u.title,
		Header:        func(header ui.Element) { u.headerActions(wash) },
		Content:       func() { u.content(wash) },
	}
}

// sidebar is the window's navigation: the pages, and the counts beside the ones
// they can tell a number for.
func (u *UI) sidebar(wash string) {
	p := kit.PaletteFor(wash)
	kit.Sidebar(func() {
		kit.SidebarSection(kit.SidebarSectionOptions{
			Palette: p,
			Title:   locales.SidebarPackages(),
			Contents: func() {
				u.navItem(p, PagePackages, locales.NavPackages(), icons.Package(), nil)
				u.navItem(p, PageOutdated, locales.NavOutdated(), icons.CircleFadingArrowUp(), u.outdatedCount)
				u.navItem(p, PageSearch, locales.NavSearch(), icons.Search(), nil)
				u.navItem(p, PageTasks, locales.NavTasks(), icons.ListTodo(), u.runningCount)
			},
		})
	})
}

// sidebarFooter is the bottom of the navigation: the app's own entry, which
// opens the settings window and is never the page showing.
func (u *UI) sidebarFooter(wash string) {
	p := kit.PaletteFor(wash)
	ui.Box().Style(s.Padding(0, 0, 8, 0)).Children(func() {
		kit.Sidebar(func() {
			kit.SidebarSection(kit.SidebarSectionOptions{
				Palette: p,
				Title:   locales.SidebarApp(),
				Contents: func() {
					kit.SidebarItem(kit.SidebarItemOptions{
						Palette: p,
						Key:     "settings",
						Icon:    icons.Settings(),
						Label:   locales.NavSettings(),
						Active:  func() bool { return false },
						OnClick: func() {
							if u.openSettings != nil {
								u.openSettings()
							}
						},
					})
				},
			})
		})
	})
}

// navItem makes one navigation row, with a count when it has one.
func (u *UI) navItem(p kit.Palette, page Page, label string, icon *ui.SVG, count func() int) {
	options := kit.SidebarItemOptions{
		Palette: p,
		Key:     page,
		Icon:    icon,
		Label:   label,
		Active:  func() bool { return u.page.Get() == page },
		OnClick: func() { u.navigate(page) },
	}
	if count != nil {
		options.Badge = func() { countBadge(p, count) }
	}
	kit.SidebarItem(options)
}

// historyButtons are the card header's arrows, disabled at either end of the
// history.
func (u *UI) historyButtons(wash string) {
	p := kit.PaletteFor(wash)
	kit.IconButton(kit.IconButtonOptions{
		Palette:  p,
		Key:      "back",
		Icon:     icons.ChevronLeft(),
		Label:    locales.NavBack(),
		Disabled: u.backDisabled,
		OnClick:  u.back,
	})
	kit.IconButton(kit.IconButtonOptions{
		Palette:  p,
		Key:      "forward",
		Icon:     icons.ChevronRight(),
		Label:    locales.NavForward(),
		Disabled: u.forwardDisabled,
		OnClick:  u.forward,
	})
}

// headerActions is the card header's trailing group: the tasks button, with a
// compact corner badge showing how many tasks are running. The flight from a
// task's control lands on this button.
func (u *UI) headerActions(wash string) {
	p := kit.PaletteFor(wash)
	ui.ZStack().Style(s.Shrink(0)).Children(func() {
		button := parts.TitleButton(p, icons.ListTodo(), locales.NavTasks())
		button.Ref(&u.tasksButton)
		button.OnClick(func() { u.navigate(PageTasks) })
		ui.Show(func() bool { return u.runningCount() > 0 }, func() {
			ui.Box().PassThrough(true).Style(
				s.Position(s.Absolute), s.Top(-2), s.Right(-3),
				s.MinWidth(15), s.Height(15), s.Padding(0, 4), s.Radius(8),
				s.Align(s.Center), s.Justify(s.Center),
				s.Background(p.Accent), s.TextColor(p.AccentText),
				s.BorderWidth(1.5), s.BorderColor(p.Card),
				s.FontSize(9.5), s.FontWeight(s.Bold),
			).Children(func() {
				ui.Text(func() string { return strconv.Itoa(u.runningCount()) }).Style(s.SingleLine(true))
			})
		})
	})
}

// title is the page's name in the card header, which is the window's own title
// bar.
func (u *UI) title() string {
	return pageTitle(u.page.Get())
}

// pageTitle words a page once, for the card header and the navigation.
func pageTitle(page Page) string {
	switch page {
	case PageOutdated:
		return locales.NavOutdated()
	case PageSearch:
		return locales.NavSearch()
	case PageTasks:
		return locales.NavTasks()
	default:
		return locales.NavPackages()
	}
}

// countBadge shows a count in the accent as a pill, nothing at zero, and "99+"
// past it.
func countBadge(p kit.Palette, count func() int) {
	ui.Show(func() bool { return count() > 0 }, func() {
		ui.Box().Style(
			s.Height(18), s.MinWidth(18), s.Padding(0, 5), s.Radius(9), s.Shrink(0),
			s.Align(s.Center), s.Justify(s.Center), s.Background(p.Accent),
		).Children(func() {
			ui.Text(func() string {
				n := count()
				if n > 99 {
					return "99+"
				}
				return strconv.Itoa(n)
			}).Style(s.FontSize(10), s.FontWeight(s.Bold), s.TextColor(p.AccentText), s.SingleLine(true))
		})
	})
}

// outdatedCount is what the Outdated item's badge shows: packages with a newer
// version from a manager UniPac still uses.
func (u *UI) outdatedCount() int {
	// The rows change with the inventory's version; read it so the badge follows
	// a scan.
	u.inv.Version.Get()
	n := 0
	for _, pkg := range u.data.Rows {
		if pkg.Outdated && u.data.Enabled(pkg.Manager) {
			n++
		}
	}
	return n
}

// runningCount is what the Tasks item's and the header button's badges show.
func (u *UI) runningCount() int {
	if u.tasks == nil {
		return 0
	}
	n := 0
	for _, task := range u.tasks.AllSig().Get() {
		if task.State == tasks.StateRunning {
			n++
		}
	}
	return n
}

// content is the page area under the card's header: the page showing, the flight
// over it, and the window's dialogs.
func (u *UI) content(wash string) {
	c := ui.Current()
	p := kit.PaletteFor(wash)
	// A job queues its outcome off the UI thread; this is where it becomes a
	// toast, in the frame that follows it.
	ui.Watch(func() int { return u.toasts.Get() }, func(int, int) {
		for _, toast := range u.data.DrainToasts() {
			c.AddToast(u.toastFor(toast))
		}
	})
	// Settings are one keystroke away, and the console dock is the same kind of
	// one-keystroke panel on the page that has one. Shortcut asks the window
	// rather than the focused control, so neither needs the focus.
	ui.Shortcut(ui.Cmd, ui.KeyComma, func() {
		if u.openSettings != nil {
			u.openSettings()
		}
	})
	ui.Shortcut(ui.Cmd, ui.KeyJ, func() {
		if u.page.Peek() == PageTasks && u.tasks != nil {
			u.tasks.ToggleConsole()
		}
	})
	pageHost := ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinWidth(0), s.MinHeight(0))
	pageHost.Children(func() {
		ui.DynamicOn(func() Page { return u.page.Get() }, func(page Page) {
			// The root follows the page, so MyGo reads a switch as this page
			// leaving and the next arriving, and the arrival rises into place.
			root := ui.Box().Style(
				s.Width(s.Fill), s.Height(s.Fill), s.MinWidth(0), s.MinHeight(0),
				pageMotion, s.Enter(s.Opacity(0), s.Y(8)),
			)
			root.Children(func() {
				switch page {
				case PagePackages:
					u.installed.Build(p)
				case PageOutdated:
					u.outdated.Build(p)
				case PageSearch:
					u.search.Build(p)
				case PageTasks:
					u.tasks.Palette = p
					u.tasks.Build()
				}
			})
		})
		// Keep the flight mounted outside the page switch so navigating to
		// another page while an icon is in flight does not restart it.
		u.jobFlight.Draw(pageHost)
	})
	u.quitDialog(p)
	u.elevationDialog(p)
}

type elevationDecision struct {
	approved bool
	remember bool
}

// bringWindowToFront restores the main window when it was minimized or hidden
// and activates the app so an in-app modal dialog is immediately visible.
func bringWindowToFront(win *mygo.Window) {
	if win == nil {
		return
	}
	mygo.App.Show()
	if win.IsMinimized() {
		win.Restore()
	}
	if !win.IsVisible() {
		win.Show()
	}
	win.Focus()
}

// elevationDialog explains why a running package action needs administrator
// permission before handing off to the system password prompt.
func (u *UI) elevationDialog(p kit.Palette) {
	if u.elevOpen == nil || u.elevReq == nil {
		return
	}
	// Closing the dialog via backdrop press or Escape sets elevOpen to false;
	// resolve only the request that owns the currently displayed dialog.
	ui.Watch(u.elevOpen.Get, func(open, _ bool) {
		if !open {
			u.resolveElevation(u.elevActiveID, elevationDecision{})
		}
	})
	kit.Dialog(p, u.elevOpen, func(panel ui.Element) {
		req := u.elevReq.Peek()
		panel.Style(s.Width(440))
		kit.DialogTitle(p, locales.ElevationTitle())
		ui.Text(elevationNotice(req)).Style(
			s.FontSize(13), s.TextColor(p.TextMuted), s.Wrap(true),
		)
		if u.elevBiometrics != nil && u.elevRemember != nil && u.elevBiometrics.Peek() {
			kit.Checkbox(p, u.elevRemember, locales.ElevationRememberTouchID())
		}
		kit.DialogActions(func() {
			kit.GhostButton(p, locales.CommonCancel(), func() {
				ownerID := u.elevActiveID
				u.elevOpen.Set(false)
				u.resolveElevation(ownerID, elevationDecision{})
			})
			kit.PrimaryButton(p, locales.ElevationConfirm(), func() {
				ownerID := u.elevActiveID
				remember := u.elevBiometrics != nil && u.elevRemember != nil &&
					u.elevBiometrics.Peek() && u.elevRemember.Peek()
				u.elevOpen.Set(false)
				u.resolveElevation(ownerID, elevationDecision{approved: true, remember: remember})
			})
		})
	})
}

func (u *UI) isElevationOwner(ownerID uint64) bool {
	u.elevMu.Lock()
	defer u.elevMu.Unlock()
	return ownerID != 0 && u.elevOwnerID == ownerID
}

func (u *UI) resolveElevation(ownerID uint64, d elevationDecision) {
	if ownerID == 0 {
		return
	}
	u.elevMu.Lock()
	if u.elevOwnerID != ownerID {
		u.elevMu.Unlock()
		return
	}
	ch := u.elevAnswer
	u.elevOwnerID = 0
	u.elevAnswer = nil
	u.elevMu.Unlock()
	if ch != nil {
		select {
		case ch <- d:
		default:
		}
	}
}

// handleElevation prefers native Touch ID backed by the OS Keychain when a
// password was previously saved, and otherwise restores the main window, shows
// the in-app notice dialog, and hands off to the OS password prompt. Runs off
// the UI thread.
func (u *UI) handleElevation(dispatch func(func()), ctx context.Context, req util.ElevationRequest) (string, error) {
	select {
	case u.elevationGate <- struct{}{}:
		defer func() { <-u.elevationGate }()
	case <-ctx.Done():
		return "", ctx.Err()
	}

	biometricsAvail := u.biometricsAvailable
	if biometricsAvail == nil {
		biometricsAvail = util.BiometricsAvailable
	}
	authBiometrics := u.authenticateBiometrics
	if authBiometrics == nil {
		authBiometrics = util.AuthenticateBiometrics
	}
	hasSaved := u.hasSavedPassword
	if hasSaved == nil {
		hasSaved = util.HasSavedElevationPassword
	}
	loadSaved := u.loadSavedPassword
	if loadSaved == nil {
		loadSaved = util.LoadSavedElevationPassword
	}
	saveSaved := u.savePassword
	if saveSaved == nil {
		saveSaved = util.SaveElevationPassword
	}
	deleteSaved := u.deleteSavedPassword
	if deleteSaved == nil {
		deleteSaved = util.DeleteSavedElevationPassword
	}

	// Only invalidate a saved Keychain credential when the elevating tool
	// explicitly rejected the previous password, not on a second unrelated
	// privileged call inside the same command.
	if req.Retry {
		if err := deleteSaved(); err != nil {
			slog.Warn("views: failed to clear stale elevation password", "error", err)
		}
	}

	action := elevationActionLabel(req.Action)
	canBiometrics := biometricsAvail()
	if !req.Retry && canBiometrics && hasSaved() {
		reason := locales.ElevationBiometricReason(action, req.Package, req.Manager)
		if err := authBiometrics(ctx, reason); err == nil {
			if secret, loadErr := loadSaved(); loadErr == nil {
				return secret, nil
			} else {
				slog.Warn("views: failed to load saved elevation password", "error", loadErr)
			}
		} else if ctx.Err() != nil {
			return "", ctx.Err()
		}
	}

	reqID := u.elevSeq.Add(1)
	ch := make(chan elevationDecision, 1)
	u.elevMu.Lock()
	u.elevOwnerID = reqID
	u.elevAnswer = ch
	u.elevMu.Unlock()

	dispatch(func() {
		if !u.isElevationOwner(reqID) {
			return
		}
		if u.restoreWindow != nil {
			u.restoreWindow()
		}
		u.elevActiveID = reqID
		u.elevReq.Set(req)
		if u.elevBiometrics != nil {
			u.elevBiometrics.Set(canBiometrics)
		}
		u.elevOpen.Set(true)
	})

	var decision elevationDecision
	select {
	case decision = <-ch:
	case <-ctx.Done():
		u.elevMu.Lock()
		if u.elevOwnerID == reqID {
			u.elevOwnerID = 0
			u.elevAnswer = nil
		}
		u.elevMu.Unlock()
		dispatch(func() {
			if u.elevActiveID == reqID {
				u.elevOpen.Set(false)
			}
		})
		return "", ctx.Err()
	}

	if !decision.approved {
		return "", util.ErrElevationCancelled
	}

	prompt := u.promptPassword
	if prompt == nil {
		prompt = util.PromptSystemPassword
	}
	msg := locales.ElevationSystemPrompt(action, req.Package, req.Manager)
	secret, err := prompt(ctx, locales.ElevationTitle(), msg)
	if err != nil {
		return "", err
	}
	if decision.remember {
		if saveErr := saveSaved(secret); saveErr != nil {
			slog.Warn("views: failed to save elevation password to Keychain", "error", saveErr)
		}
	}
	return secret, nil
}

func elevationNotice(req util.ElevationRequest) string {
	action := elevationActionLabel(req.Action)
	if req.Retry {
		return locales.ElevationRetryMessage(action, req.Package, req.Manager)
	}
	return locales.ElevationMessage(action, req.Package, req.Manager)
}

func elevationActionLabel(action string) string {
	return parts.Operation(tasks.Kind(action))
}

// quitDialog asks about the tasks a quit would stop, and answers it: keep
// running, or quit and let the tasks be marked cancelled.
func (u *UI) quitDialog(p kit.Palette) {
	kit.Dialog(p, u.quitOpen, func(panel ui.Element) {
		panel.Style(s.Width(420))
		kit.DialogTitle(p, locales.TasksQuitTitle())
		ui.Text(locales.TasksQuitMessage(u.quitPending)).Style(
			s.FontSize(13), s.TextColor(p.TextMuted), s.Wrap(true),
		)
		kit.DialogActions(func() {
			kit.GhostButton(p, locales.TasksQuitCancel(), func() {
				u.quitOpen.Set(false)
				u.quitPending = 0
			})
			kit.DangerButton(p, locales.TasksQuitConfirm(), u.confirmQuit)
		})
	})
}

// Refresh rescans installed packages off the UI thread and publishes the rows
// through Window.Update. A request that arrives mid-scan is remembered and runs
// once more when it finishes, so a task that lands during a scan is not left
// showing pre-task rows; only one extra scan is queued, never a stack.
func (u *UI) Refresh() {
	if u.win == nil {
		return
	}
	if !u.data.BeginRefresh() {
		return
	}
	slog.Debug("views: refresh started")
	win := u.win
	go func() {
		refreshErr := u.svc.UpdateCache()
		rows, loadErr := u.svc.GetCachedPackages()
		win.Update(func() {
			if u.data.FinishRefresh(rows, refreshErr, loadErr) {
				u.Refresh()
			}
			// The settings page counts the same rows per manager, so a refresh
			// moves its numbers through the inventory's signals.
			u.announceUpdatesAvailable()
		})
	}()
}

// Search runs a keyword search off the UI thread and publishes the results.
// managerIDs narrows it in the backend; nil asks every enabled manager.
func (u *UI) Search(query string, managerIDs []string) {
	if u.win == nil || query == "" {
		return
	}
	// A newer query wins: the sequence number drops a slow earlier result.
	seq := u.search.BeginQuery()
	win := u.win
	go func() {
		result, err := u.svc.SearchPackages(query, managerIDs)
		win.Update(func() {
			u.search.Apply(seq, query, result, err)
		})
	}()
}

// Install, Update and Remove run one package operation and refresh the
// inventory when it finishes. Operations on different packages run
// independently; the backend serializes one manager at a time.
func (u *UI) Install(pkg manager.Package, at flight.Origin) {
	u.runTask("install", []manager.Package{pkg}, at, func() (manager.ActionResult, error) {
		return u.svc.InstallPackage(pkg, manager.ActionOptions{})
	})
}

func (u *UI) Update(pkg manager.Package, at flight.Origin) {
	u.runTask("update", []manager.Package{pkg}, at, func() (manager.ActionResult, error) {
		return u.svc.UpdatePackage(pkg, manager.ActionOptions{})
	})
}

// InstallVersion installs the version chosen in the search page's dialog; an
// empty version asks for the newest, the way a plain install does.
func (u *UI) InstallVersion(pkg manager.Package, version string, at flight.Origin) {
	u.runTask("install", []manager.Package{pkg}, at, func() (manager.ActionResult, error) {
		return u.svc.InstallPackage(pkg, manager.ActionOptions{Version: version})
	})
}

// PackageDetail reads a package's own page, off the UI thread, and hands it to the
// page that asked: the list pages show it in the panel beside their table. A
// failure comes back with the local facts that were read, so the panel shows what
// is known and one line about the rest.
func (u *UI) PackageDetail(pkg manager.Package) {
	if u.win == nil || u.svc == nil {
		return
	}
	win := u.win
	go func() {
		detail, err := u.svc.PackageDetail(pkg.Manager, pkg.Name, pkg.Version)
		win.Update(func() {
			// A manager whose listing prints no description gets one here, so
			// the table says what the package is from now on.
			u.data.Describe(pkg, detail.Summary)
			// The answer goes to every page that could have asked; a page whose
			// dialog is about another package drops it.
			u.installed.SetDetail(pkg, detail, err)
			u.outdated.SetDetail(pkg, detail, err)
			u.search.SetDetail(pkg, detail, err)
		})
	}()
}

// RevealPath shows a path in the file manager, which is how a package's page opens
// the folder its copy lives in.
func (u *UI) RevealPath(path string) {
	if path == "" {
		return
	}
	go mygo.Shell.ShowItemInFolder(path)
}

// Versions looks up the versions a package can be installed at, off the UI
// thread, and hands the answer back to the search page with the sequence number
// it asked under. A failure is logged: the page shows a line, not the tool's
// output.
func (u *UI) Versions(pkg manager.Package, seq int) {
	if u.win == nil || u.svc == nil {
		return
	}
	win := u.win
	go func() {
		versions, err := u.svc.ListPackageVersions(pkg.Manager, pkg.Name)
		if err != nil {
			slog.Warn("views: listing versions failed", "manager", pkg.Manager, "package", pkg.Name, "error", err)
		}
		win.Update(func() {
			u.search.SetVersions(pkg, seq, versions, err)
		})
	}()
}

func (u *UI) Remove(pkg manager.Package, at flight.Origin) {
	u.runTask("remove", []manager.Package{pkg}, at, func() (manager.ActionResult, error) {
		return u.svc.UninstallPackage(pkg, manager.ActionOptions{})
	})
}

func (u *UI) BulkUpdate(pkgs []manager.Package, at flight.Origin) {
	u.runTask("update", pkgs, at, func() (manager.ActionResult, error) {
		return u.svc.BatchUpdatePackages(pkgs, manager.ActionOptions{})
	})
}

func (u *UI) BulkRemove(pkgs []manager.Package, at flight.Origin) {
	u.runTask("remove", pkgs, at, func() (manager.ActionResult, error) {
		return u.svc.BatchUninstallPackages(pkgs, manager.ActionOptions{})
	})
}

// runTask runs one package operation off the UI thread and marks its packages as
// busy until it finishes, so their rows wait while other packages stay usable.
// The outcome becomes a toast, queued for the frame that shows it.
func (u *UI) runTask(op string, pkgs []manager.Package, at flight.Origin, fn func() (manager.ActionResult, error)) {
	if u.win == nil || !u.data.BeginTask(op, pkgs) {
		return
	}
	u.jobFlight.ToTasks(at, u.tasksButton.Bounds())
	win := u.win
	go func() {
		result, err := fn()
		// The task exists as soon as the action returns, so the toast can point
		// at it and the console it kept. Asked off the UI thread: ListTasks
		// copies its snapshots under its own lock.
		failed := err != nil || !result.Success
		var taskID string
		if failed && u.svc != nil {
			taskID = newestTask(u.svc.ListTasks(), pkgs)
		}
		win.Update(func() {
			u.data.EndTask(pkgs)
			switch {
			case result.Message == tasks.CancelledMessage && err == nil:
				// The cancel action already told the user.
			case failed:
				u.queueToast(failureToast(op, pkgs, taskID))
			default:
				u.queueToast(inventory.Toast{Title: successLabel(taskKind(op)), Tone: inventory.ToneSuccess})
			}
			if !u.quitAccepted.Load() {
				u.Refresh()
			}
		})
	}()
}

// queueToast queues a message for the window and wakes the frame that shows it.
func (u *UI) queueToast(t inventory.Toast) {
	u.data.QueueToast(t)
	u.toasts.Update(func(n int) int { return n + 1 })
}

// toastFor turns a queued message into the toast that shows it. One about a task
// offers to open it: the message is the outcome, and the console behind it is
// the task's, not something to repeat in a toast.
func (u *UI) toastFor(t inventory.Toast) ui.Toast {
	toast := ui.Toast{Title: t.Title, Type: t.Tone}
	if t.TaskID != "" {
		id := t.TaskID
		toast.Action = locales.ToastShowTask()
		toast.OnAction = func() { u.openTask(id) }
	}
	return toast
}

// failureToast is what a failed action says: which operation failed on what, and
// the way to its console. The command's output is the task's, not the toast's;
// it is often dozens of lines whose first ones are warnings.
func failureToast(op string, pkgs []manager.Package, taskID string) inventory.Toast {
	subject := ""
	switch len(pkgs) {
	case 1:
		subject = pkgs[0].Name
	default:
		subject = locales.ToastSeveralPackages(strconv.Itoa(len(pkgs)))
	}
	return inventory.Toast{
		Title:  failureLabel(taskKind(op), subject),
		Tone:   inventory.ToneError,
		TaskID: taskID,
	}
}

// newestTask is the task an action just created, found among the tasks of the
// packages it ran on: the action has returned, so its task is the newest one
// those packages have.
func newestTask(list []tasks.Snapshot, pkgs []manager.Package) string {
	type target struct{ manager, pkg string }

	want := make(map[target]struct{}, len(pkgs))
	for _, pkg := range pkgs {
		want[target{pkg.Manager, pkg.Name}] = struct{}{}
	}
	best, bestID := "", -1
	for _, task := range list {
		if _, ok := want[target{task.ManagerID, task.Package}]; !ok {
			continue
		}
		id, err := strconv.Atoi(task.ID)
		if err != nil {
			if best == "" {
				best = task.ID
			}
			continue
		}
		if id > bestID {
			best, bestID = task.ID, id
		}
	}
	return best
}

// navigate moves to a page and records it, so back and forward can replay the
// visits.
func (u *UI) navigate(page Page) {
	if page == u.page.Peek() {
		return
	}
	history := slices.Clone(u.history.Peek())
	cursor := u.cursor.Peek()
	if cursor < len(history)-1 {
		history = history[:cursor+1]
	}
	history = append(history, page)
	u.history.Set(history)
	u.cursor.Set(len(history) - 1)
	u.page.Set(page)
	u.syncHistory()
	if page == PageTasks && u.svc != nil {
		// The listener updates the page from any page; reloading on entry as
		// well makes the page independent of one call having landed.
		u.tasks.Apply(u.svc.ListTasks())
	}
}

// back and forward replay the visits the history kept.
func (u *UI) back() {
	if cursor := u.cursor.Peek(); cursor > 0 {
		u.cursor.Set(cursor - 1)
		u.page.Set(u.history.Peek()[cursor-1])
		u.syncHistory()
	}
}

func (u *UI) forward() {
	history := u.history.Peek()
	if cursor := u.cursor.Peek(); cursor < len(history)-1 {
		u.cursor.Set(cursor + 1)
		u.page.Set(history[cursor+1])
		u.syncHistory()
	}
}

// syncHistory puts the header's arrows on where the cursor is.
func (u *UI) syncHistory() {
	cursor := u.cursor.Peek()
	u.backDisabled.Set(cursor <= 0)
	u.forwardDisabled.Set(cursor >= len(u.history.Peek())-1)
}

// CancelTask stops one running or queued task and tells the user. The task
// listener moves the row to cancelled; the task's goroutine returns.
func (u *UI) CancelTask(task tasks.Snapshot) {
	if u.svc == nil || u.win == nil {
		return
	}
	win := u.win
	go func() {
		err := u.svc.CancelTask(task.ID)
		win.Update(func() {
			if err != nil {
				message := err.Error()
				switch {
				case errors.Is(err, tasks.ErrTaskNotFound):
					message = locales.TasksCancelMissing()
				case errors.Is(err, tasks.ErrTaskNotRunning):
					message = locales.TasksCancelFinished()
				}
				u.queueToast(inventory.Toast{Title: message, Tone: inventory.ToneError})
				return
			}
			u.queueToast(inventory.Toast{Title: locales.ToastCancelled(), Tone: inventory.ToneInfo})
		})
	}()
}

// loadTaskOutput fetches the selected task's console. Live output is loaded
// the same way as history, so a task listener update copies one selected
// console rather than every running task's full output on every frame.
func (u *UI) loadTaskOutput(id string) {
	if u.svc == nil || u.win == nil {
		return
	}
	if id == "" {
		u.tasks.ResetOutput()
		return
	}
	task, ok := u.tasks.TaskByID(id)
	if !ok {
		return
	}
	request, fetch := u.tasks.BeginOutput(id, task.OutputSeq)
	if !fetch {
		return
	}
	win := u.win
	go func() {
		output := u.svc.TaskOutput(id)
		win.Update(func() {
			if u.tasks.FinishOutput(id, request, output) {
				u.loadTaskOutput(id)
			}
		})
	}()
}

// openOutdated brings the Outdated page up, which is what the update
// notification is about.
func (u *UI) openOutdated() {
	if u.win == nil {
		return
	}
	u.navigate(PageOutdated)
	u.win.Show()
	u.win.Focus()
}

// openTask brings a task from a notification click into view.
func (u *UI) openTask(id string) {
	if u.svc == nil {
		return
	}
	u.tasks.Apply(u.svc.ListTasks())
	if !u.tasks.Reveal(id) {
		return
	}
	u.navigate(PageTasks)
	u.loadTaskOutput(id)
}

// announceTaskResults shows a system notification for each task that finished
// since the last listener update, unless Settings turned its operation off.
// Cancelled tasks are quiet: the user stopped them, or the app is quitting.
func (u *UI) announceTaskResults(previous map[string]tasks.State, list []tasks.Snapshot) {
	if u.quitAccepted.Load() {
		return
	}
	for _, task := range finishedTasks(previous, list) {
		if !u.notificationsOn(task.Kind, task.State == tasks.StateSucceeded) {
			continue
		}
		u.notifyTask(task)
	}
}

// notificationsOn reports whether a finished task of this kind and outcome should
// be announced. The setting follows the switches in Settings, and only system
// notifications answer to it: the window's toasts are not part of it.
func (u *UI) notificationsOn(kind tasks.Kind, succeeded bool) bool {
	return u.settings == nil || u.settings.Notifies(kind, succeeded)
}

// announceUpdatesAvailable says once, with a system notification, that a scan
// found packages with a newer version. It is not a toast: the window says what it
// just did, and this is for when nobody is looking at it. Announcing every scan
// would be noise, so it speaks when the number changes and stays quiet until it
// changes again.
func (u *UI) announceUpdatesAvailable() {
	if u.quitAccepted.Load() || u.settings == nil || !u.settings.NotifiesUpdates() {
		return
	}
	count := u.outdatedCount()
	if count == 0 {
		u.announcedUpdates = 0
		return
	}
	if count == u.announcedUpdates {
		return
	}
	u.announcedUpdates = count
	if u.notifyUpdates != nil {
		u.notifyUpdates(count)
	}
}

// systemNotifyUpdates tells the user that count packages have a newer version.
// Clicking it opens the Outdated page, which is the list it is about.
func (u *UI) systemNotifyUpdates(count int) {
	notification := mygo.NewNotification(mygo.NotificationOptions{
		ID:    "unipac-updates",
		Title: locales.NotificationUpdatesTitle(count),
		Body:  locales.NotificationUpdatesBody(),
		Group: "unipac.updates",
	})
	go func() {
		if !mygo.NotificationsSupported() {
			return
		}
		if err := notification.Show(); err != nil && !errors.Is(err, mygo.ErrNotificationsDenied) {
			slog.Debug("views: update notification failed", "error", err)
		}
	}()
}

// finishedTasks are the tasks that succeeded or failed since the previous
// snapshot. History loaded at startup is in previous, so it stays quiet; a task
// that came and went between two listener updates is new and does notify.
func finishedTasks(previous map[string]tasks.State, list []tasks.Snapshot) []tasks.Snapshot {
	var out []tasks.Snapshot
	for _, task := range list {
		if task.State != tasks.StateSucceeded && task.State != tasks.StateFailed {
			continue
		}
		state, seen := previous[task.ID]
		if seen && state != tasks.StateQueued && state != tasks.StateRunning {
			continue
		}
		out = append(out, task)
	}
	return out
}

func (u *UI) notifyTask(task tasks.Snapshot) {
	title, body := notificationText(task)
	notification := mygo.NewNotification(mygo.NotificationOptions{
		ID:    "unipac-task-" + task.ID,
		Title: title,
		Body:  body,
		Group: "unipac.tasks",
	})
	go func() {
		if !mygo.NotificationsSupported() {
			return
		}
		if err := notification.Show(); err != nil && !errors.Is(err, mygo.ErrNotificationsDenied) {
			slog.Debug("views: task notification failed", "error", err)
		}
	}()
}

func taskStates(list []tasks.Snapshot) map[string]tasks.State {
	states := make(map[string]tasks.State, len(list))
	for _, task := range list {
		states[task.ID] = task.State
	}
	return states
}

// notificationText says what the toast says, then what the task was about. The
// command's output stays in the task: a notification shows a line, not a
// console, and clicking it opens that task.
func notificationText(task tasks.Snapshot) (title, body string) {
	title = successLabel(task.Kind)
	if task.State == tasks.StateFailed {
		title = failureLabel(task.Kind, task.Package)
	}
	body = task.Package
	if task.ManagerName != "" {
		body += " · " + task.ManagerName
	}
	return title, body
}

// taskKind is the task an action records. The op strings are what the pages use
// to mark a row busy.
func taskKind(op string) tasks.Kind {
	switch op {
	case "install":
		return tasks.KindInstall
	case "remove":
		return tasks.KindUninstall
	default:
		return tasks.KindUpdate
	}
}

// successLabel and failureLabel word an outcome once, for the toast and the
// notification, so the two never disagree.
func successLabel(kind tasks.Kind) string {
	switch kind {
	case tasks.KindInstall:
		return locales.ToastInstalled()
	case tasks.KindUninstall:
		return locales.ToastUninstalled()
	default:
		return locales.ToastUpdated()
	}
}

func failureLabel(kind tasks.Kind, name string) string {
	switch kind {
	case tasks.KindInstall:
		return locales.ToastInstallFailed(name)
	case tasks.KindUninstall:
		return locales.ToastUninstallFailed(name)
	default:
		return locales.ToastUpdateFailed(name)
	}
}

// RetryTask runs a failed task's operation again. The new attempt is a new
// task: the failed one keeps its outcome and console.
func (u *UI) RetryTask(task tasks.Snapshot, at flight.Origin) {
	if u.svc == nil {
		return
	}
	version := task.NewVersion
	if version == "" {
		version = task.Version
	}
	opt := manager.ActionOptions{Version: version}
	pkg := manager.Package{
		Manager:       task.ManagerID,
		Name:          task.Package,
		Version:       task.Version,
		LatestVersion: task.NewVersion,
	}
	switch task.Kind {
	case tasks.KindInstall:
		u.runTask("install", []manager.Package{pkg}, at, func() (manager.ActionResult, error) {
			return u.svc.InstallPackage(pkg, opt)
		})
	case tasks.KindUpdate:
		u.runTask("update", []manager.Package{pkg}, at, func() (manager.ActionResult, error) {
			return u.svc.UpdatePackage(pkg, opt)
		})
	case tasks.KindUninstall:
		u.runTask("remove", []manager.Package{pkg}, at, func() (manager.ActionResult, error) {
			return u.svc.UninstallPackage(pkg, opt)
		})
	}
}

// askToQuit opens the window's quit dialog for the tasks still running. The
// dialog is the app's own, not a native one: a quit that stops work is
// destructive, and its confirm is a danger button. The event that asked is
// prevented before this, so the window stays.
func (u *UI) askToQuit(pending int) {
	if u.quitOpen.Peek() {
		return
	}
	if u.restoreWindow != nil {
		u.restoreWindow()
	}
	u.quitPending = pending
	u.quitOpen.Set(true)
}

// confirmQuit leaves: the tasks are stopped, which cancels the ones running, and
// the accepted flag lets the window close without asking again.
func (u *UI) confirmQuit() {
	u.quitOpen.Set(false)
	u.quitAccepted.Store(true)
	u.svc.StopTasks()
	if u.quitApp != nil {
		u.quitApp()
		return
	}
	mygo.App.Quit()
}

// SetManagerEnabled turns one manager on or off. The switch has already moved,
// so the save runs off the UI thread and only the outcome is reported back.
func (u *UI) SetManagerEnabled(id string, enabled bool) {
	u.saveSettings(true, func() error {
		return u.svc.SetManagerEnabled(id, enabled)
	})
}

// SetManagerExecPath saves a manager's executable path. The preflight that
// follows runs in the job, never in the builder.
func (u *UI) SetManagerExecPath(id, path string) {
	u.saveSettings(true, func() error {
		return u.svc.SetManagerExecPath(id, path)
	})
}

// ReloadManagers preflights every manager again, for a tool installed while the
// app was open.
func (u *UI) ReloadManagers() {
	u.saveSettings(true, func() error {
		return u.svc.ReloadManagers()
	})
}

func (u *UI) SetAutoScanOnLaunch(on bool) {
	u.saveSettings(false, func() error {
		return u.svc.SetAutoScanOnLaunch(on)
	})
}

func (u *UI) SetLogLevel(level string) {
	u.saveSettings(false, func() error {
		return u.svc.SetLogLevel(level)
	})
}

// SetAutoCheckUpdates saves whether the app asks the release feed for a newer
// version in the background. The updater keeps that choice in its own file, so
// there is no config write to queue and nothing to report back: the switch shows
// what the user just chose.
func (u *UI) SetAutoCheckUpdates(on bool) {
	u.svc.SetAutoCheckUpdates(on)
}

// SetAutoDownloadUpdates saves whether a version found in the background installs
// without asking.
func (u *UI) SetAutoDownloadUpdates(on bool) {
	u.svc.SetAutoDownloadUpdates(on)
}

// CheckForUpdates opens the update window now, which is what the menu item and
// the About row both do; the window answers with what it found, or with why this
// build cannot update itself.
func (u *UI) CheckForUpdates() {
	u.svc.CheckForUpdates()
}

// applyUpdatePreferences is what the updater calls when its choices change, in
// its own window as well as here; it runs on the UI thread. The page's switches
// are signals, so a change repaints the settings window without being asked.
func (u *UI) applyUpdatePreferences(autoCheck, autoDownload bool) {
	if u.settings == nil {
		return
	}
	u.settings.SetUpdatePreferences(autoCheck, autoDownload)
}

// OpenPath opens a file or folder in the desktop's own application, which is how
// the About section shows the data the app keeps.
func (u *UI) OpenPath(path string) {
	if path == "" {
		return
	}
	go func() {
		if err := mygo.Shell.OpenPath(path); err != nil {
			slog.Warn("views: could not open a path", "path", path, "error", err)
			if u.win == nil {
				return
			}
			u.win.Update(func() {
				u.queueToast(inventory.Toast{Title: err.Error(), Tone: inventory.ToneError})
			})
		}
	}()
}

// OpenURL opens a web address in the browser, which is how the About section
// links the project's repository.
func (u *UI) OpenURL(url string) {
	if url == "" {
		return
	}
	go func() {
		if err := mygo.Shell.OpenExternal(url); err != nil {
			slog.Warn("views: could not open a URL", "url", url, "error", err)
			if u.win == nil {
				return
			}
			u.win.Update(func() {
				u.queueToast(inventory.Toast{Title: err.Error(), Tone: inventory.ToneError})
			})
		}
	}()
}

// ClearTaskHistory drops the tasks that have an outcome, off the UI thread, and
// reloads the page so the rows leave with them.
func (u *UI) ClearTaskHistory() {
	if u.win == nil || u.svc == nil {
		return
	}
	win := u.win
	go func() {
		err := u.svc.ClearTaskHistory()
		list := u.svc.ListTasks()
		win.Update(func() {
			if err != nil {
				u.queueToast(inventory.Toast{Title: err.Error(), Tone: inventory.ToneError})
				return
			}
			u.tasks.Apply(list)
			u.queueToast(inventory.Toast{Title: locales.ToastHistoryCleared(), Tone: inventory.ToneInfo})
		})
	}()
}

// SetNotifications saves whether a finished operation of this kind and outcome is
// announced.
func (u *UI) SetNotifications(kind tasks.Kind, succeeded, on bool) {
	u.saveSettings(false, func() error {
		return u.svc.SetNotifications(kind, succeeded, on)
	})
}

// SetNotificationsEnabled saves the master notification switch. Turning it on
// asks the system whether the app may show notifications at all: a macOS app the
// user has not answered yet is prompted, and one they denied is walked to where
// the switch lives. The switch stays on either way — it is the app's choice, and
// the system's answer reaches it when it changes.
func (u *UI) SetNotificationsEnabled(on bool) {
	u.saveSettings(false, func() error {
		return u.svc.SetNotificationsEnabled(on)
	})
	if on {
		u.ensureNotificationPermission()
	}
}

// ensureNotificationPermission asks the system for notifications when it has not
// answered yet, and opens the settings page where the user changes their mind
// when it has said no.
//
// Notifications are not one of the permissions permissionflow's Check knows, so
// the app asks the only way the system offers: showing one. macOS prompts the
// first time and answers at once afterwards; Show's error says which. A denied
// answer is the system's switch to change, so the master switch stays on and the
// settings page where the user turns notifications back on opens. A system that
// keeps no such permission for apps asks for nothing.
func (u *UI) ensureNotificationPermission() {
	go func() {
		if !mygo.NotificationsSupported() {
			// Not packaged, or a system with no notification center: nothing
			// to ask, and the first Show will say so if it matters.
			return
		}
		probe := mygo.NewNotification(mygo.NotificationOptions{
			ID:     "unipac-permission-probe",
			Title:  locales.NotificationPermissionTitle(),
			Body:   locales.NotificationPermissionBody(),
			Silent: true,
		})
		if err := probe.Show(); err == nil {
			probe.Close()
			return
		} else if !errors.Is(err, mygo.ErrNotificationsDenied) {
			slog.Debug("views: the permission probe neither succeeded nor was denied", "error", err)
			return
		}
		// The system said no. Its settings, not the app's, hold the switch;
		// on macOS that page lives in System Settings' Notifications pane,
		// which the system's own deep link opens.
		if err := mygo.Shell.OpenExternal(notificationSettingsURL()); err != nil {
			slog.Debug("views: notification settings did not open", "error", err)
		}
	}()
}

// SetNotifyUpdates saves whether a scan that finds updates says so.
func (u *UI) SetNotifyUpdates(on bool) {
	u.saveSettings(false, func() error {
		return u.svc.SetNotifyUpdates(on)
	})
}

// SetTheme saves the appearance; the backend applies it to the window and to
// the next launch.
func (u *UI) SetTheme(value string) {
	u.saveSettings(false, func() error {
		return u.svc.SetTheme(value)
	})
}

// SetBackground saves the wash. Both windows follow the settings page's signal,
// so the next frame of each is already in it and nothing is applied here.
func (u *UI) SetBackground(value string) {
	u.saveSettings(false, func() error {
		return u.svc.SetBackground(value)
	})
}

// SetProxy saves the proxy every command and registry request goes through. The
// backend installs it for the next command, so the scans and actions that follow
// use it.
func (u *UI) SetProxy(value string) {
	u.saveSettings(false, func() error {
		return u.svc.SetProxy(value)
	})
}

func (u *UI) SetLanguage(tag string) {
	u.saveSettings(false, func() error {
		return u.svc.SetLanguage(tag)
	})
}

// saveSettings runs one settings write off the UI thread and publishes what the
// backend now reports. rescan asks for a new package scan, which is what makes
// a turned-off manager's rows leave the lists.
func (u *UI) saveSettings(rescan bool, fn func() error) {
	if u.settings == nil {
		return
	}
	if u.saving {
		// One write at a time touches the config file; the rest queue behind it
		// and run, in the order they were made, when it lands. Nothing is
		// dropped and no control is disabled while a write runs — disabling the
		// page on every change is what made it flash.
		u.pendingSaves = append(u.pendingSaves, func() { u.saveSettings(rescan, fn) })
		return
	}
	u.saving = true
	s := u.settings
	s.BeginSave()
	// The page is published in its own window; the lists it changes are in the
	// other one, which follows the same signals. Either may have closed by the
	// time the write lands, in which case what remains publishes plainly: the
	// state moves all the same.
	var settingsWin, mainWin *mygo.Window
	if u.settingsWin != nil {
		settingsWin = u.settingsWin
	}
	if u.win != nil {
		mainWin = u.win
	}
	go func() {
		err := fn()
		managers := u.svc.ListManagers()
		overrides := u.svc.ManagerOverrides()
		saved := settings.Snapshot{
			AutoScan:   u.svc.AutoScanOnLaunch(),
			LogLevel:   u.svc.LogLevel(),
			Language:   u.svc.Language(),
			Theme:      u.svc.Theme(),
			Background: u.svc.Background(),
			Proxy:      u.svc.Proxy(),
			Notify:     settings.NotifyFrom(u.svc),
		}
		publish := func(f func()) {
			switch {
			case settingsWin != nil:
				settingsWin.Update(f)
			case mainWin != nil:
				mainWin.Update(f)
			default:
				f()
			}
		}
		publish(func() {
			u.saving = false
			if err == nil {
				u.data.SetManagers(managers, overrides)
			}
			s.EndSave(err, saved)
			if rescan {
				u.Refresh()
			}
			u.runPendingSaves()
			if u.saved != nil {
				u.saved()
			}
		})
	}()
}

// runPendingSaves starts the first write that queued behind the one which just
// landed; the rest follow when it lands, one at a time, so the config file is
// never written twice at once and each write answers with the state it produced.
func (u *UI) runPendingSaves() {
	if u.saving || len(u.pendingSaves) == 0 {
		return
	}
	next := u.pendingSaves[0]
	u.pendingSaves = u.pendingSaves[1:]
	next()
}
