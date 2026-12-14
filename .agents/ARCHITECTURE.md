# UniPac Architecture

This document describes the architecture of `unipac` and the direction future agents should follow. `unipac` is the primary project. The old Tauri project is no longer a maintained target and should not be modified.

UniPac is a single Go program. MyGo owns the runtime: windows, menus, dialogs, notifications, i18n, and the GPU-drawn `ui` toolkit. Onevra supplies the themed controls and the window shell. There is no webview, no JavaScript, and no IPC boundary between the UI and the backend.

## History

The app was rebuilt from Wails v2 + Vue 3 into MyGo native UI + Onevra. Nothing
of the old stack remains, and these are the decisions worth not revisiting:

| Area | Now |
| --- | --- |
| Shell | `mygo.json`, `mygo.App`, `sidebar.NewShell`; no `wails.json` and no embedded frontend |
| UI | Go views in `views/`; no Vue, Vite, vue-router, vue-i18n or shadcn-vue |
| Boundary | Views call `App` methods directly; there is no generated binding layer |
| Dialogs | Onevra `Dialog` for the app's own questions, `mygo.Dialog` for native ones; the Wails dialog helper is gone |
| Go directive | `go 1.27.3` or newer |
| Module path | `github.com/RUBisco0211/unipac` |
| SQLite driver | `modernc.org/sqlite`, pure Go, so `CGO_ENABLED=0` builds actually run |

## High-Level Shape

- `main.go` configures the app: `mygo.App.WhenReady`, the main window, menus, theme, and shutdown hooks.
- `app.go` is the application service, in package main. Views call it through the
  `inventory.Service` interface the views declare, since package main cannot be imported.
- `backend/` owns package-manager discovery, command execution, cache persistence, config, and logging.
- `views/` owns presentation: the window shell, one package per page, the shared state and parts they compose, and the fixtures their tests share.
- `locales/` holds the ARB catalogs and the Go package MyGo generates from them.

Package main is the composition layer, not a place for backend policy: `main.go`
creates the window and starts the app, and `app.go` is the service the views
call. Anything that is not wiring goes in `backend/` or `views/`.

The repository root is the Go module root and the directory MyGo works in:
`go.mod`, `mygo.json` and `assets/` sit there. The app's Go packages are
under `source/`, which `mygo.json` names as its `main`. Paths in this document are
relative to `source/` unless they are configuration.

The intended dependency direction is:

`views` → `App` methods → `registry` / `cache` / `adapters` / `util`

Views must not import `backend/adapters`, `backend/cache`, or `backend/core/registry` directly. This replaces the old `src/lib/api.ts` boundary: the rule is unchanged, the mechanism is now a Go package boundary.

`backend/command` is the exception that proves the rule: it holds only the
`Limiter` that arbitrates package-manager commands, has no dependency beyond the
standard library, and is imported by package main. It sits in `backend/` because
it is command-execution policy, not presentation; it is not in `backend/tasks`
because a cache scan takes the same slots, and the task layer must not learn
about scans.

## Backend Modules

### App Boundary

`app.go` is the public backend API exposed to the views. It sits in package main,
so `views` declares the `Service` interface it needs and `NewApp()` satisfies it.

Exported methods:

- `Startup(ctx) error`, `Shutdown()`, `Cleanup()`
- `ListManagers() []manager.Info`
- `ListEnabledManagers() []manager.Info`
- `GetCachedPackages() ([]manager.Package, error)`
- `UpdateCache() error`
- `SearchPackages(keyword, managerIDs) (manager.SearchResult, error)`
- `GetPackageInfo(managerID, name) (string, error)`
- `ListPackageVersions(managerID, name) ([]string, error)`
- `InstallPackage(pkg, opt)`, `UpdatePackage(pkg, opt)`
- `UninstallPackage(pkg, opt)`
- `BatchUninstallPackages(pkgs, opt)`, `BatchUpdatePackages(pkgs, opt)`
- `ListTasks() []tasks.Snapshot`, `TaskOutput(id) tasks.Output`
- `SetTaskListener(fn)`, `CancelTask(id) error`, `ClearTaskHistory() error`
- `UnfinishedTasks() int`, `StopTasks()`
- `About() About`, which is the build and where it keeps its files
- settings: `ManagerOverrides`, `SetManagerEnabled`, `SetManagerExecPath`,
  `ReloadManagers`, `Language`/`Languages`/`SetLanguage`, `Theme`/`SetTheme`,
  `Notifications`/`SetNotifications`, `AutoScanOnLaunch`/
  `SetAutoScanOnLaunch`, `LogLevel`/`LogLevels`/`SetLogLevel`, and
  `HoldToConfirm`/`SetHoldToConfirm`

Every action method records a task per package around the adapter call, so its
command, outcome and console output outlive the call. The batch methods fan out
into one task per package; the adapters never receive a multi-package install,
update or uninstall from the UI. The task listener is how the interface learns
that output arrived; views register it once when the window opens.

`UnfinishedTasks` and `StopTasks` are the quit contract: the window asks the
backend whether queued or running tasks remain, and confirming a quit calls
`StopTasks`, which fails them and cancels their child processes.

`Startup` returns the stage that failed instead of reporting it itself, so each
entry point chooses how to tell the user. `Startup` does not scan packages; the
window opens on cached rows and the first refresh runs as a background job.

These methods are the coarse UI-facing operations. New package actions should be
added here first, and the views call them.

`App` methods run on whatever goroutine calls them. Slow operations such as
package scans and installs must be started from a job, never from a builder; see
Background Work.

### Manager Core

`backend/core/manager/` defines shared backend domain types:

- `Info`: manager metadata such as `id`, executable name, display name, enabled state, executable path, and capabilities.
- `Capabilities`: feature flags reported by an adapter.
- `Package`: normalized package data used by the registry, cache, views, and table.
- `Adapter`: interface implemented by package-manager integrations.
- `ActionResult` and `ActionOptions`: common command result and options types.
- `SearchResult` and `MaxSearchResults`: what one search returned, and whether a
  manager had more than the 200 it may contribute.

A proxy set in Settings reaches the managers' tools through the command runner
(`util.SetProxy`, `proxyEnvs`): every command runs with the upper- and lower-case
HTTP variables, npm's own pair and cargo's, because the tools disagree about the
names — npm reads the lower-case ones only, pip and uv the upper-case ones, cargo
needs its own. Setting them all is what lets one setting reach every manager
without each adapter carrying its own spelling, and a tool ignores the names it
does not read. An entry the environment already has is replaced rather than
duplicated, since a duplicated variable resolves to the first of the two. The
empty value leaves the environment untouched, which is what a user who set a
proxy there expects; the settings row offers the desktop's own proxy
(`util.SystemProxy`, `scutil --proxy`) for the case where System Settings has one
and the app's environment does not.

A system proxy's scheme is `http` whatever traffic it carries: `scutil`'s
`HTTPSProxy` names the proxy that HTTPS traffic goes through, not a proxy spoken to
over TLS, and it is reached over plain HTTP with CONNECT. Writing that entry as
`https://` made every request fail with `proxyconnect tcp: EOF` — including the
registry reads behind a package's page — so `proxyScheme` maps both of `scutil`'s
HTTP entries to `http` and only its SOCKS entry to `socks5`.

The backend manager registry is the source of truth for which package managers exist. The views must not maintain a parallel list of managers such as `brew`, `npm`, `pip`, or `cargo`.

### Registry

`backend/core/registry/registry.go` owns adapter registration and orchestration.

Current behavior:

- Builds adapter instances from `backend/adapters.GetAdapterConstructors()`.
- Applies the user's saved `manager.Settings` (`Disabled`, `ExecPath`) before preflighting.
- Runs adapter `Preflight()` and records both states: `Available` is whether the
  executable answered, `Enabled` is whether UniPac uses the manager (available
  and not turned off). A turned-off manager keeps `Available`, so the settings
  page can tell "off" from "missing".
- Returns all manager metadata through `ListManagers()`, sorted by display name
  (case-insensitively, ID breaking ties), because adapters live in a map whose
  iteration order changes between calls.
- A `sync.RWMutex` guards the adapter map and the `Info` values in it. A
  published adapter is never edited: `Apply` and `Reprobe` build new adapters and
  swap the map under the write lock, so a scan already running keeps reading the
  objects it started with, and a settings change never waits for it.
- `GetInstalledPackages` returns `reliable`, which is false when every enabled
  manager failed; `App.UpdateCache` uses it to keep the last good snapshot.
- Collects installed packages from enabled adapters with `ListInstalled` capability.
- `Apply(settings)` installs changed settings and preflights only a manager whose
  executable changed, so flipping a switch costs no subprocesses.
- `Reprobe()` preflights every manager again, for a tool installed while the app
  was open.

A search returns at most `manager.MaxSearchResults` (200) from each manager, and
says when a manager had more: Homebrew matches thousands of names for one letter,
and the table shows a few dozen. Each adapter asks its own tool for that many
(npm `--searchlimit`, cargo `--limit`) so the cap means the same everywhere.
Homebrew, which has no such flag, is asked for the details of a large result in
batches of 100 rather than in one command.

The registry should be the only backend component that knows about all adapters as a group. UI-level operations like search/install/update/uninstall should be added as registry methods that route by `manager.ID` and check `Capabilities`.

### Adapters

`backend/adapters/` contains concrete package-manager integrations.

- `index.go` statically registers adapter constructors. A constructor must stay
  cheap and free of I/O: the registry builds every adapter again on each
  settings change, and calls `Preflight` separately for the managers that need
  checking.
- `brew/` has the most complete implementation for listing installed packages and outdated data.
- `npm`, `pip`, `pipx`, `cargo`, and `uvtool` are partial implementations or stubs.

Adding a package manager should require backend-only changes:

1. Implement `manager.Adapter`.
2. Add the constructor to `backend/adapters/index.go`.
3. Ensure `Info.ID`, `Info.Name`, `ExecName`, and `Capabilities` are correct.
4. Let the views discover it through `App.ListManagers()`.

No hardcoded manager list is required anywhere in the UI.

### Cache

`backend/cache/` stores installed package snapshots in SQLite.

- Default path: `cache/package.db` under `util.AppRoot`.
- Schema table: `installed_package_cache`.
- `List()` returns cached packages.
- `UpdateCache()` currently deletes all rows and inserts the latest scan result.

Current behavior:

- `UpdateCache()` replaces the snapshot with what it is given, including an
  empty list. The caller decides whether an empty scan is trustworthy:
  `GetInstalledPackages` reports `reliable = false` when enabled managers were
  asked and every one of them failed, and `App.UpdateCache` then keeps the
  previous snapshot and reports the failure instead of storing an empty one.
- Startup initializes the cache but does not scan. The window opens on cached rows and the first scan runs as a background job.

### Tasks

`backend/tasks/` records what UniPac is doing. One task is one operation on one
package: an install, an update or an uninstall. A batch is a set of tasks, never
one task that mixes packages or managers. A target keeps both the old version
and the version the operation goes to, so the page can show an update as
`1.2.3 → 1.4.0`.

- `Manager.Begin` captures kind, target, manager display name and start time,
  writes a queued row, and returns a `*Task`.
- `Task.Start` moves it to running once the action limiter gives it a slot. It
  returns false when the task was cancelled while queued.
- `Task.Context()` carries a reporter. `App` passes the context to the registry,
  which binds it to the adapter copy that runs the command, so `util.Run`
  reports the command line, its executable path and every output line while it
  runs.
- `Task.Finish(ok, message)` is final: the first outcome wins, and later calls
  are ignored. Succeeded, failed and cancelled are all final.
- `Manager.Cancel(id)` stops a queued or running task: its state becomes
  cancelled, its message says so, and its context is cancelled, which kills the
  child process.
- `Manager.StopAll(message)` cancels every queued and running task. The quit flow
  uses it, so a task interrupted by a quit is recorded as cancelled, not failed.
- `Manager.List()` returns deep-copied snapshots, running first, then queued,
  then finished newest first. A snapshot carries metadata and `OutputSeq`, not
  the console; the page loads that separately with `Manager.Output(id)`.

#### Persistence

`cache/tasks.db` (SQLite, pure-Go driver) keeps one row per task: kind, state,
manager, package, old and new version, command, executable path, message,
started at, finished at and a truncation flag. Console output lives in
`package_task_output`, one row per line, so appending never rewrites a log and
the full console survives a restart. A single background writer drains the
store queue, so the command's output goroutine does not wait for each SQLite
transaction. `Manager.Output(id)` answers from memory for
a live task and from the store for a history task; the page loads it when the
task is selected. Output is capped at 20,000 lines per task, a safety bound a
package manager's console will not reach.

At startup `tasks.Init` marks every queued or running row cancelled with
`InterruptedMessage`: this process is the only one that can be running a task,
so such a row is a quit or crash leftover. The store keeps the newest 500 rows,
pruning older finished ones and their output at startup.

#### Concurrency

Every command is a child process through `os/exec`. `App` owns a
`command.Limiter` with two rules:

- at most `command.MaxConcurrentTasks` (8) package tasks run at once;
- at most one task per manager runs at once. That is about shared state, not
  about the packages: Homebrew holds a global lock, and npm and pip write the
  same global prefix, so a second command for the same manager would fail
  intermittently rather than finish sooner. The limit is the binding one in
  practice; the global cap only matters across several managers.

A task takes its manager slot before the global slot, so a batch for one
manager queues on that manager without consuming capacity other managers need.
A cache scan takes every enabled manager's slot for its duration; it waits for
running tasks, and new tasks wait for the scan, so a scan never overlaps a
package-manager command. This is why the limiter is owned by `App`: it is the
only layer that starts both.

A batch creates all its tasks as queued, then runs them through a worker pool;
the page therefore shows the whole selection immediately, with the waiting ones
marked queued. A queued task the user cancels never starts: the limiter's wait
uses the task's context.

The task layer never runs commands and never imports a concrete adapter. It sits
between `App` and the registry: `App` begins, starts, cancels and finishes tasks,
the registry carries the report context to the adapter, and the views only read
snapshots.

### Config and Logging

The app root is `com.rubisco.unipac` under the user's config directory, the same
directory for `mygo dev` and the shipped app: it is the bundle identifier from
`mygo.json`, and a test keeps the two equal. MyGo would otherwise name its own
directory after the binary (`UniPac`, `UniPac Dev`), so `App.Startup` points
`PathUserData` at the app root and the window state lands there too. A version
that ran under the old `unipac` directory is moved into it once, on first start;
a directory already in place is never overwritten.

`backend/config/config.go` loads or creates `unipac.json` under the app root. The
file is written to a temporary file beside it and renamed into place, so a crash
mid-write cannot leave a truncated config that the next load replaces with
defaults. A file that does not parse is the one exception, and it is not
replaced silently: it is renamed to `unipac.json.bad-<time>` beside itself, a
warning names both paths, and the app starts on defaults, so a hand edit that
broke the JSON can be recovered instead of lost. It
holds the cache and log settings, `startup.auto_scan` (nil means on, so an older
file keeps scanning), `hold_to_confirm` (nil means on: a destructive
confirmation holds rather than clicks), `language` (the tag chosen in Settings,
absent or empty to follow the system), `theme` (`light`, `dark`, or absent to
follow the system), `accent` (a theme color from `config.Accents()`, absent or
empty for the toolkit's own), `proxy` (the address every command and registry
request goes through, absent or empty to follow the environment), `notify` (what
a system notification says: the
master `enabled`, each finished operation's `success` and `failure`, and whether
`updates` waiting are announced; a nil field follows the single `notifications`
switch an older file carries, which settles into the per-outcome switches on the
next write, and every nil means on), and `managers`, a map of `manager.Settings` keyed by manager ID. Only user choices live there: an absent entry means "on, detected
automatically". The previous version snapshotted every `manager.Info` into the
file; that block is ignored on load and gone after the next save, because the
paths in it were auto-detected rather than chosen.

`SetManagerEnabled`, `SetManagerExecPath`, `SetAutoScan`, `SetHoldToConfirm`,
`SetLogLevel`, `SetTheme` and `SetLanguage` write a copy and only replace
`Instance` after the file write succeeds, so a failed save leaves the running app
on the values it started with.

Upgrading from the snapshot format is one-way and lossy on purpose: the old
`exec_path` values were auto-detected, not chosen, so they are not imported. On
macOS a GUI process launched from Finder may not have the terminal's `PATH`, so
a tool that used to resolve from a snapshot can show as missing after the
upgrade; the path field or "Detect again" in Settings fixes it.

`backend/logging/logging.go` initializes `slog` to stderr and app log file. It
creates its log directory and returns the real `OpenFile` error. `SetLevel`
rebuilds the default handler over the same writer, so the settings page changes
the log level without a restart.

### Util

`backend/util/` contains shared helpers for:

- App root and safe path creation, and moving the root a previous version used.
- `EnsureToolPath`, which gives the process the PATH the user's shell has.
- JSON file read/write, atomically.
- Command execution and line collection, with the reporting an adapter can mute
  for the probes that are not the command a task runs.
- Parallel collection.

Command helpers are backend-only. Views should request operations through `App` methods rather than constructing package-manager commands.

## UI Modules

### Shell, Window, and Theme

`sidebar.NewShell` from `github.com/oneo-me/onevra/source/shells/sidebar` provides the main window: a `Left` sidebar, a `Content` area, a `ContentTitle` header area, and toasts, which `ShellOptions.Toasts` places at the bottom right.

- Four sidebar entries map to the four pages: Packages, Outdated, Search, Tasks. Use `components.Sidebar` with `components.SidebarItem` inside `Left`; an entry with a count uses `components.SidebarItemWithSlots`, which puts the badge on the trailing edge after the label. Neither settings nor the package managers are pages: the App section's Settings entry opens a window of its own, and the managers are categories of the settings surface, which is how one search field reaches both the app's settings and every manager's override.
- Give the window a 1024 × 620 minimum; `sidebar.NewShell` defaults to 820 × 740,
  which is too narrow for the table. Keep the sidebar between 220 and 320 DIPs so
  the title bar controls fit and the table columns never overflow. Set `StateKey`
  so MyGo remembers bounds and maximized state.
- Pass `Theme: u.theme` (`views/theme.go`), which is `theme.Onevra` with the theme color saved in Settings in place of Onevra's terracotta: the accent, its hover and pressed tints, the text drawn on it, the selection and the focus ring. Both windows take it, and it runs every frame, so a saved color shows as soon as a window draws again — nothing applies it. The color's values are `parts.AccentColor`; `config.Accents()` is the list the choice offers, and an empty or unknown value keeps Onevra's own. Choose light/dark/system with `mygo.Theme.SetSource` before `App.Run` for a saved preference. Components never call `Context.SetTheme`: it repaints the root with the theme's opaque background, which covers the window material behind the sidebar and costs the blur.
- The app defines no native menus yet. The old `open_settings` Wails event and its
  `useWailsEvents.ts` listener are gone; settings is its own window, opened by the
  sidebar entry or Cmd+comma.
- A question about the app's own state is an Onevra `Dialog` built with the
  content, so it follows the theme and can ask for a hold; `mygo.Dialog` with the
  window as `Parent` is for the macOS-only cases, such as a sheet over the window.
  Every one of them goes through `parts.Dialog`, which blurs the window behind it
  and centers the panel: Onevra leaves twice as much room below a panel as above
  it, which read as too high for the app's short questions, so `centerPanel`
  adds a top margin — a margin of m moves the panel 2m/3, and a quarter of the
  spare space centers it — using the panel's height from the pass before.

### Views

`views/` is one package per page, plus the packages they share. The split
follows what a file *is*, so a page's state, its builder and its tests live
together, and nothing has to be found across a 900-line file:

| Package | Holds | Imports |
| --- | --- | --- |
| `views` | `UI`, `Page`, `New`, `Run`, the sidebar and title bar, navigation, the settings window, the background jobs, quit handling, task notifications and the main window's toasts (bottom right) | every view package below |
| `views/inventory` | `Service` (the interface `App` satisfies), `Data` (the shared package inventory, manager list, refresh and task gate) | `backend/core/manager`, `backend/tasks` |
| `views/uiassets` | the views' own embedded assets: the colored brand marks the interface shows beside a manager's name, in the settings sidebar and in the tables, one file per manager ID, decoded once and read by name | — |
| `views/dock` | a console dock along the bottom of a page: a header row that is always there, a body that opens above it, its height is a drag of its top edge, and a double click folds it away | `parts` |
| `views/parts` | the presentational pieces the pages share: package table columns and cells, badges, the loading bar, placeholders, dividers, row action slots, and task/kind labels | `manager`, `tasks`, `locales` |
| `views/list` | the installed and outdated page: query and manager filters, sorting, selection, the bulk bar, per-row actions, and the package page a row click opens | `inventory`, `parts`, `flight` |
| `views/search` | the search page: the query field, the manager selection, results marked with what is already installed or a newer version, install — or, for a manager that lists versions, a dialog choosing one — or update, and the package page a result opens | `inventory`, `parts`, `flight` |
| `views/settings` | the settings page: one `components.Settings` surface with the app's settings as categories (appearance, language, startup behavior, log level, the task history clear behind its dialog, About) and one category per registered manager, its facts, its path field, the capability badges, the re-probe section action, and the save state machine | `inventory`, `parts` |
| `views/tasks` | the tasks page: one row per package operation, filters, the retry action, and the console in a `dock` | `inventory`, `parts`, `dock`, `ansi`, `flight` |
| `views/ansi` | SGR parsing for the console: terminal colors, weights and decorations | standard library, `ui` |
| `views/flight` | the package icon that flies from a pressed control to the tasks button | `locales` |
| `views/internal/testui` | the fixtures the page tests share: inventory, task list, headless window | `inventory` |

Three rules keep the graph acyclic and the modules honest:

- Pages may import `inventory`, `parts`, `ansi`, `flight` and the backend domain
  packages. They never import each other, and never import `views` itself.
- `inventory` never imports a page or `parts`. Its fields are exported because
  every page reads them; only `inventory` writes them, through its methods.
- The shell owns the callbacks. A page takes its wiring as exported struct
  fields (`Data`, `OnRetry`, ...) and calls back into `App` through them; it
  never reaches for another page or for the window.

A page's exported API is its retained builder (`Build(pal kit.Palette)` or
`Build()`), plus the few state transitions the shell drives, such as
`search.View.BeginQuery`/`Apply` for a result that must not overwrite a newer
query, `settings.View.BeginSave`/`EndSave` for one write at a time, and
`tasks.View.BeginOutput`/`FinishOutput` for a console fetch. Everything else is
the page's own business, which also means the pages' tests are ordinary
in-package tests.

`views/internal/testui` exists because the pages are separate packages: each
page's tests need the same inventory and window, and a `_test.go` helper cannot
be imported across packages. `inventory`'s own tests keep a minimal local
fixture instead, because anything it imported would have to import it back.

The installed and outdated pages are the same `list.View` with `OutdatedOnly`
set, so a change to the table applies to both.

A row click opens the package's own page in a dialog (`parts.PackagePage`) on
all three tables: installed, outdated and search. The page is the same wherever
it opens, and the dialog is modal, so the table is read again by closing it. Its
panel is one selection scope: the summary wraps over several lines and a drag
takes all of them, so what a manager says about a package can be copied out.

On the installed and outdated pages the checkboxes own the choice the bulk
actions act on: the table's leading column holds a box per row and the header
holds the box that chooses every row shown, and the table's multi-selection is
the page's `ui.Set`, so the boxes, Cmd+A and the keys all change one choice. A
click on a row is free for reading it: the cell fills its column and takes the
press, so it opens the page and leaves the choice as the boxes left it.
`Table.OnActivate` (Enter or a double click) opens the row the keyboard is on.
The search page has no choice of its own, so the table's own selection is the
opened result and it stays marked.

The page is read once per package (`App.PackageDetail`, off the UI thread), and an
answer for a package the dialog has left behind is dropped by key. A search result
is not installed, so its page comes from the registry rather than from a local
copy — the python managers ask PyPI when there is no environment or site-packages
to read, and brew answers for a formula that is not installed from its own tap
data — and it has no location row at all, since there is no copy here to show.

While the facts are being read, each field keeps its shape: the summary is a
`components.Skeleton`, and every value a dim bar where its text will arrive, so the
dialog does not jump when the answer does. A row a manager cannot answer is a dash,
and a read that failed is silent: the shell logs it, and a page that said "not
found" under every field would read as an error the user has to fix.

The tables also know what their packages are: brew fills the installed list's
descriptions from one `brew info --json=v2 --installed` of its own tap data, npm
from `ls --long`, bun from the package.json beside each global, pip from the
metadata its `list --verbose` locates, and pipx and uv from the environments they
keep. cargo's listing prints names and versions only, so its rows are described
when a page is read.

Reading a page also describes its row: `Data.Describe` fills a row whose listing
said nothing, and the cache keeps the same text in `description` beside the page,
so the next launch's table has it without a visit. A row that already says what it
is keeps the words the scan gave it.

Switching pages plays a 200 ms fade and rise: the content area wraps the page in
a box keyed by `Page`, and `ui.ElementTransition` animates it in. The page that
leaves is gone at once, with no `Exit`: MyGo draws an exit from a copy of the
element tree re-laid out as an absolute element, and a virtualized table does not
keep its width in that copy, so the old page flashed with a narrower table as it
went. MyGo's router avoids the same thing by fading only the page coming in. The
transition animates colors alone, so the box takes the width the layout gives it
in the frame it gets it instead of growing into it, as the table would on the
frame after a switch. Only these pages animate: a settings category snaps
instead, for the reason its own section gives.

Rules for the retained MyGo 1.0 UI:

- Each page is a struct holding retained signals and state; its `Build(pal kit.Palette)` (or `Build()`) method mounts the element tree once per view mount, and mounted elements update reactively through signals, memos, and bindings.
- View builders run on the UI thread. No I/O, no command execution, no parsing, no blocking.
- Input signals and selection sets may survive remounts (such as page switches or wash changes), while derived `ui.Memo` and `ui.Watch` computations belong to the mounted view owner and must be recreated on each mount.
- Give stateful controls stable identity with `.Key(...)` where reconciliation needs it.
- Bind reactive attributes directly to signals, memos, or closures rather than reading signals once in the view body.
- Keep slow work out of the builder and publish results through `Window.Update`.

Actions are never hidden. A button whose manager lacks the capability stays
visible and disabled, and a tooltip names the reason: the manager is turned off,
it does not support the action, the package is already current, or another
action is running. MyGo
shows no tooltip on a disabled element, so the reason hangs on the wrapper row
that `parts.ActionSlot` builds, not on the button.

### Components

Onevra supplies the controls the pages need: `Sidebar` and `SidebarItem`, `Button`, `IconButton`, `HoldToConfirm`, `Text`, `TextBox`, `Checkbox`, `Switch`, `Select`, `Table`, `TableVirtualized`, `Tabs`, `Dialog`, `AlertDialog`, `Tooltip`, `Toasts`, `Progress`, `Badge`, `Avatar`, and `Icon` with `icons/lucide`.

Use MyGo's `ui` package for layout (`Box`, `Column`, `Row`, `Spacer`, `Grid`, `Overlay`), for text formatting (`ui.Textf`), and for anything Onevra has no equivalent for. Onevra intentionally omits `Divider`, `Meter`, `Form`, `Field`, `Toolbar` and `OutlineTable`; compose dividers from `Box` borders rather than adding a replacement widget.

### Manager Discovery

Views load manager metadata through `App.ListManagers()` and the user's saved
overrides through `App.ManagerOverrides()`, and keep both in `inventory.Data`:

- `Managers` and `Names`
- `Overrides`, a map of `manager.Settings`
- `ManagersVersion`, bumped when either changes, so the settings page rebuilds
  its rows only then

Manager IDs stay opaque: display the backend-provided `name` and gate actions on
capabilities. `Info.Available` says whether the executable answered;
`Info.Enabled` says whether UniPac uses the manager.

The old `frontend/src/lib/format.ts` `managerLabelMap` disappears with the frontend and must not be reintroduced in Go.

A package's own page is `manager.Detail`, read on demand rather than during a
scan (`Registry.PackageDetail`, `App.PackageDetail`): a scan covers hundreds of
packages per manager, a page covers one. Its facts are kept in the cache row they
describe — `installed_package_cache.detail`, JSON, with `detail_fetched_at` for a
ten-minute freshness — and a scan updates rows in place rather than replacing the
table, so the page survives the rescans that follow and an upgrade, which changes
the version, clears it. The table is created without those two columns by earlier
builds and gains them on open.

### Settings Window

Settings live in a second window (`views/settings_window.go`), a `plain.NewShell`
720 × 600 with a 420 × 400 minimum, titled with the page's name and remembering
its bounds under `StateKey: "settings"`. `components.Settings` fills it; the
shell supplies the theme and the drag behaviour, so the page brings only its
categories.

The surface runs behind the window's drag strip (`ContentBehindHeader`), so the
window's controls sit on its navigation column the way the main window's sit on
its sidebar, and the top of the window is the surface rather than a band of
background above it. The surface's own heading row, which is where Onevra draws
a title, is the clearance those controls need. That row's title is a zero-width
space: the page's name is the window's, and Onevra's `SettingsOptions` has no way
to hide the title — keep the workaround until it does. Because content runs
behind the strip, the window tells the page the chrome it draws over it
(`settings.View.TopInset`), which is what the error line pads itself by.

The window is created the first time the sidebar's Settings entry or Cmd+comma
asks for it, and destroyed when it is closed, rather than created hidden and
shown. MyGo asks every window to close when the app quits, so a window that hides
instead of closing has to tell a quit from a click and answer both; closing for
real leaves the quit path alone. Nothing is lost with the window: MyGo restores
its bounds, and the surface's own state — the chosen category, the query, a
path being typed — lives on the page, which the shell keeps for the life of the
app. A refresh repaints both windows, because the settings window counts the same
package rows per manager that the lists show.

The settings page is one `components.Settings` surface, from
`github.com/oneo-me/onevra/source/components`: a category sidebar with a search
field that reaches every row of every category, one category's content at a time,
and a narrow layout that swaps the sidebar for a selector and stacks each row.
Onevra decides that layout; the page supplies the catalog. Do not hand-build a
sidebar or a search field again — the reason the app has no managers page is that
this surface searches settings and manager overrides together.

A category switch snaps; it does not play the main window's fade and rise. The
element that changes identity on a switch is Onevra's: the content column keyed
on `SettingsState.Category`, inside the surface's own scroll view.
`SettingsOptions` has no option for a transition there, and MyGo attaches one to
an element's own builder, so there is no hook that could give it one from here.
The two ways to fake it are worse than the snap: a keyed box around the whole
surface rebuilds the category sidebar and the search field on every switch, so
the fade would cover the navigation too, and `HideSidebar` with a one-category
catalog means hand-building the sidebar this page must not have. If Onevra ever
takes a content transition, this page only has to pass it: a field on
`settings.View` that the shell fills with the transition the main window's pages
use.

A place on the About category and a manager's website are links, not addresses
with a button beside them: the address itself is the control, in the accent color,
with the tooltip naming what clicking it does. A link is a text node in MyGo, so
its visible words are also its name for assistive technology — the address is what
a reader wants to see and what a screen reader reads.

The catalog is two sidebar sections. The first is the app's settings:

- General — the appearance (the system's, or a pinned light or dark one, applied
  with `mygo.Theme.SetSource` before the window opens and again when it changes),
  the theme color (a dot of each color beside its name, from the list the backend
  offers),
  the language (the app's languages plus System, named in their own language),
  startup behavior (scanning on launch, and whether a destructive confirmation is
  a hold or a click), the log level, and the proxy.
- Notifications — the master switch (off silences everything below without
  forgetting it), then Finished operations with a Success and a Failure checkbox
  per operation, then the updates switch. Every switch here is about system
  notifications; the window's toasts are not part of it.
- Tasks — the sentence saying what the history holds, and the danger button that
  opens a dialog asking once about clearing the finished task history.
- About — the app's version (from `mygo.App.Version`, which the build links in
  from `mygo.json`), the Go it was built with, the toolkit versions from the
  build's own module info, the data folder with a button that opens it, and the
  project's repository with one that opens it in the browser, plus the button
  that copies the lot — every manager's name, version, state, package count and
  gaps — into a bug report.

The second section has one category per manager in `Data.Managers`, built by the
loop in `managerCategories`: installing an adapter is enough to add its page, and
no interface code names a manager. A category's `Leading` is the brand mark.

A manager's page is two areas, because it is two things to read: the two controls
that change the manager, then everything the page reports about it. Each area is a
`SettingsGroup`, which is what gives it a heading and the rule under it. The first
holds Enabled and Executable with its path field and Apply, and comes first
because it is what a user opened the page to change. The second holds Status,
Version, Packages (counted from `Data.Rows` and rebuilt only when `Data.Version`
changes), Website and Capabilities, and changes nothing. Website is the address
the adapter declares in its `Info`, drawn as a link to click in place, as the About
category's folder and repository are; `adapters`' own test asks every registered adapter
for one, so a new adapter cannot silently leave the row empty. Status is a badge, not a colored
word: a check in green when the executable answered, a cross in red when it did
not, which is how the capability badges below it are read too. Version wears the
same tag mark a package row gives its installed version (`parts.VersionMark`), so
a version looks like a version wherever the app shows one. The group IDs are `settings` and `info`; the headings are
Configuration and Details, and each area's rows are named by the backend's words.

Each fact is a row of its own rather than one key-value block, so the search
field can reach it: searching "executable" finds every manager's path field,
whatever page it is on. Every row is the surface's own row — title on the leading
side, answer on the trailing edge — so a manager's page reads as one list rather
than two layouts stacked on each other. A read-only answer is one line that keeps
its own width (`factValue`), which is what makes the title beside it give way
instead of squeezing the value into an ellipsis; a control that needs the row's
whole width, the path field and the capability badges, is `Stacked`. A place
rather than a word — the data folder, the repository — is the row's caption,
where it wraps instead of pushing the row wide.

Row keywords carry what the titles do not, such as a manager's ID and the words a
user might type for a fact. The categories' IDs are `general`, `tasks`, `about`
and `manager:<id>`, so a manager ID cannot collide with the app's own category,
and the chosen category survives a rescan because it is an ID and not a position.

Detecting every manager again is the managers section's `SectionActions` control:
it is about the managers as a whole, so it sits beside that section's heading
rather than on every manager's page or in the window's title bar. It is an
`IconButtonCompact`, which Onevra sizes for a section heading without raising it.
In the narrow layout it moves beside the category selector, where it is still
reachable.

Capabilities are badges, one per capability in the adapter guide's order: a check
in green for what the manager offers and a cross in red for what it does not. That
is where a button disabled elsewhere in the window has its reason, and it costs a
glance instead of reading a sentence. `parts` builds them, because the diagnostics
text names the same gaps and both must read the same way.

The brand marks are the brands' own colored artwork, embedded under
`views/uiassets/marks`, one per manager ID, and `uiassets.ManagerLogo(id)` reads
them by that ID — the interface never names a manager, and one without a file
shows without a mark. A table row shows the mark beside the manager's name
(`parts.ManagerLabel`), smaller than the settings sidebar draws it: a row is
denser than a navigation item, and 14 DIPs keeps the mark beside its name instead
of above it. `marks/LICENSE` records where each file came from and
under what terms; the marks stay the trademarks of their owners and are there to
identify the software.

A mark is decoded once into a `ui.ImageSource` and shown through the category's
`Image` slot, which draws it in its own colors — `Icon` would repaint it in the
theme's text color, which is the one thing colored artwork must not have. The
files are embedded rather than shipped as resources because they are small,
fixed, and drawn before the window opens, which is what `//go:embed` is for; the
marks belong to the views because they are presentation, not backend.

One mark is not a color drawing of its own: pipx publishes a large illustration
that is unreadable at a sidebar row's size, so its mark is the CC0 Simple Icons
glyph filled with the brand's color. The file is drawn as it is on both frames —
the artwork is the brand's, and adapting it per frame is not the views' call.

The path field shows the saved override; the detected path is its muted
placeholder, so an empty field means "detect automatically". Apply stays visible
and disabled until the draft differs, and the field submits on Enter. Rows are
rebuilt only when `Data.ManagersVersion` changes, so an unapplied draft survives
the frames in between.

Writes are background jobs (`UI.saveSettings`): a path change preflights a
subprocess and every write touches the config file. Writes never run two at a
time — the app's settings and the managers' overrides are the same file — but
they queue rather than keep the page from being used: a change made while one
write runs applies when it lands, in the order it was made, and no control is
disabled meanwhile. Disabling the page for the duration of a write is what made
it flash on every change. The control moves first; the write publishes what the
backend reports when it lands, a failed write puts the rows back and shows the
error above the surface, and the error line is the last write's. Turning a manager off or changing
its path asks for a rescan, so its rows leave the lists.

A write is published in the settings window and the lists it changes are then
asked for a frame in the other one: `u.data.SetManagers` moves both, and
`mainWin.Invalidate` is what shows it. A write only starts while the settings
window is open, so the guard refuses one when it is not.

### Tasks Page

The tasks page shows one row per package operation in a `TableVirtualized` with the
same look as the package tables. Clearing the history keeps the queued and running tasks and drops the rest with
their consoles; the clear is queued like any other store write, so it cannot
overtake an insert that would put a row back.

Its columns are operation, package, version,
manager, status and started; an update's version cell puts the old version over
the new one with `→` before it, one per line, so neither is lost to the column's
width the way a single `old → new` line lost its tail, and the started cell shows
the clock today or the date for an older task, with how long the task took under
it and both timestamps in full in a tooltip. A search field matches package,
manager and command, and three multi-selects filter by operation kind, by status
and by package manager; their option counts follow the other filters and the
query. Revealing a task from a notification or a toast clears all of them, so a
task cannot be hidden by its own filters. The install kind uses a download icon.

The console is a `views/dock` along the bottom edge, so the table above it has
the window's whole width: its seven columns did not fit beside a panel, and a
console reads better wide than tall, since terminal output wraps badly. The dock
is a header row that is always there and a body that opens above it: the header
names the chosen task, its status, how long it has run, its message, the cancel
control while it runs and the retry control when it failed or was cancelled, and
a chevron that folds the body away. A double click on the dock's edge and
`Cmd+J` do the same; the title bar carries no toggle, because the control that
folds the log belongs beside it. A folded dock still shows its header, so
folding it loses the log and not the task. The body's height is a drag of the
dock's top edge and a DIP value rather than a share, so the window growing leaves
the dock as the user sized it. Choosing a task opens the body, but leaves a dock
the user folded folded; revealing a task from a notification opens it, since that
press asked for the console by name. Retrying starts a new task and leaves the
old record alone.

The table is keyed by task ID, so a task keeps its row identity as running ones
come and go. Its package cell carries the package name over the command, the
same two-line shape as the package tables, so rows have the same height. A thin
indeterminate bar sits over the table's top while tasks are queued or running or
a stored console is loading, like the refresh bar on the package pages; it is
painted on the table's own box, so it stops where the dock begins. The
console is a `components.List` with `FollowEnd`, which keeps the newest line in
view until the user scrolls up, and starts at the end when a different task is
chosen. The dock's body is one selectable container rather than a selectable
line: MyGo shares a text selection between the paragraphs of a selectable box,
so a drag from the first line to the last copies them together, which a
`Selectable` per line could not do — each line was a selection of its own.
`views/ansi` parses SGR sequences into colored spans, so
bold, standard and 256/true colors look as the tool meant them; stderr is not
tinted by itself. Homebrew, npm and Cargo's action commands ask for color
(`HOMEBREW_COLOR`, `FORCE_COLOR`, `CARGO_TERM_COLOR`) because they print to a
pipe; the other adapters' output stays plain. The command a task ran is not drawn beside the log:
the task's row in the table already carries it, and a line of it above the output
was one more thing to read before the lines that matter. The header's
`SquareTerminal` button copies it, and a copy button floating over the log's top
corner copies the output — every line, with `ansi.Plain` dropping the escape
sequences, since SGR codes pasted into a document are noise. Both confirm with a
toast. The executable path is stored with the task but not shown, since the
command already names it.

Snapshots carry metadata and `OutputSeq`, not the console itself. Choosing a
task asks `App.TaskOutput` off the UI thread; a live task answers from memory and
a stored one from `package_task_output`, and the dock shows a loading state until
the lines arrive. The listener reloads only the selected console, and only when
its sequence changed, so a command printing hundreds of lines cannot copy every
running task's full output on every frame. A refresh keeps the displayed lines
in place; the completion carries a request generation and the sequence it
loaded, so a stale result is dropped and output that arrived mid-fetch triggers
one more load. `tasks.View` holds snapshots and the one loaded console; `UI.Run`
registers the listener once, and each callback posts one `Window.Update`. Opening the page reloads the snapshots, because live updates
may have been skipped while another page was shown.

### Notifications

What is announced is what Settings' Notifications category says: the master
switch first, then one Success and one Failure switch per operation, then the
updates switch. The master switch gates the rest without forgetting their answers
— a category turned off greys its switches out and keeps what they were — and it
gates only system notifications; the window's toasts are not part of it.

On each listener frame, when the app is not quitting, the UI compares the new
task states with the previous ones. A task that moved from queued/running to
succeeded or failed — or that was created and finished between two frames — whose
operation's switch for that outcome is on produces a `mygo.Notification` through
`mygo.NewNotification`, grouped under `unipac.tasks`. Its title is the same
label the toast uses — "Could not update bun", or "Could not update 3 packages"
for a batch — and its body is the package and its manager: the command's output
is the task's console, which a click opens, not something to repeat in a
notification. History loaded at startup is in the previous-state map, so it stays
quiet; cancelled tasks and
quitting are quiet too. `NotificationsSupported` is checked and `Show` called off
the UI thread; on macOS notifications require a packaged app, which `mygo dev`
and `mygo build` produce, not `go run`.

Each notification's ID is `unipac-task-<task id>`. `App.OnNotificationClick`
strips that prefix and calls `UI.openTask`, which clears the filters, selects the
task and loads its console, so a click works while the app is running and after
it has been relaunched.

Turning the master switch on asks the system whether it will let the app show
notifications at all: the app shows one silent probe notification, whose success
is the answer and which is closed at once, and whose `ErrNotificationsDenied`
opens the system's own notifications page — macOS's System Settings pane and
Windows' Settings page, by their deep links. The app's switch stays on either
way: it is the app's choice, and the system's answer reaches it when it changes.
Notifications are not one of permissionflow's permissions, so there is no Check
to ask; the probe is the only question the system answers.

A scan that finds packages with a newer version says so with one notification,
ID `unipac-updates`, under the updates switch and the master switch. It speaks
when the count changes and stays quiet while it does not — a scan that finds the
same number again is not news — and a count back to zero clears the memory, so
the same count later announces again. Its click opens the Outdated page, which is
the list it is about. The count it compares is `UI.outdatedCount`, the same one
the sidebar's badge shows.

A failed action's toast carries that same ID in its `TaskID`, so it offers one
`Show task` button that opens the console instead of repeating the command's
output, which is what the toast said before and why a 25-line npm failure showed
22 warnings and never the error. Toasts are queued on `inventory.Data` and turned
into MyGo toasts while the content builds, since one cannot be added from the job
that produced it; the window places them at the bottom right.

### Title Bar and Count Badges

The title bar's trailing edge holds an icon-only tasks button, built in
`windowTitle` after a `Spacer`, and before it the buttons the page showing
offers: every page view takes a `TitleActions` builder, and `UI.titleActions`
picks the one for the page. `parts.TitleButton` builds them all in the same box,
so the tasks button and a page's own share a height and a centre whatever their
icons are. It navigates to the tasks page and carries the
same running-task count as the sidebar's Tasks item. The sidebar's Outdated and
Tasks entries put that count at the trailing edge, after the label, through
`SidebarItemWithSlots`: `trailingCount` is a small accent pill, capped at "99+",
and draws nothing for zero. The title bar button keeps the count over its icon,
where there is no label to sit beside. Both counts are derived state — outdated
rows from `Data.Rows` (enabled managers only), running tasks from the task
snapshots — so a refresh or a task listener frame updates the badge with the rest
of the shell.

Starting an action also starts a flight: the control that was pressed reports its
window point through `flight.OriginOf`, `UI.runTask` hands it the tasks button's
last rectangle, and `flight.Flight.ToTasks`/`Draw` animate a circular package icon
from the press point to the button. It uses a fixed 300 ms ease-out, not a
spring, and disappears as it arrives, so it is a signal rather than something that sits on the button. `Jump`
places a new flight at its start, so a second action does not begin at the
previous flight's end. The overlay is absolute and lives beside the page in the
content root; it takes no layout room and passes under the transparent part of
the floating header at the very end, where the tasks button covers it.

### Quitting

`UI.Run` registers both `Window.OnClose` and `App.OnBeforeQuit`. Either one asks
`App.UnfinishedTasks`; when queued or running tasks remain, it prevents the close
and opens the window's own quit dialog (`askToQuit` sets `quitOpen` and
`quitPending` and invalidates). The dialog is an Onevra `Dialog` built with the
content, so it follows the theme and can ask for a hold, and it names the number
of unfinished tasks. Keeping running closes it and leaves the tasks alone;
confirming sets an atomic `quitAccepted`, runs `StopTasks`, and then quits:
`StopTasks` marks every unfinished task cancelled and cancels its context, so
`exec.CommandContext` kills the child. A crash or a force-quit skips this, and
the next startup marks the leftover rows cancelled. Cancelled tasks keep their
record, can be retried, and are not announced by a notification.

### Table and Actions

`views/parts` replaces `PackagesDataTable.vue` and `packages-columns.ts`. Use `TableVirtualized` so a few thousand rows scroll smoothly; keep rows a fixed height, which rules out variable-height cells. Keep row identity stable across refreshes so selection and scroll position survive an update.

Every table puts `t.Space(2)` of padding either side of itself, and that is its
only table-level inset: Onevra lays a header cell and a row cell out through one
call with one padding and offers no per-column inset, so the table's own edge is
the only place a first cell's padding reaches the header too. Columns whose cells
are one short element — the manager's mark and name, the status badge, the row
buttons —
centre their headers, and their cells centre with them; a text column keeps its
header and rows on the leading edge. Versions and descriptions carry a tooltip,
because the cells are one line and clip.

`parts.LoadingBar` paints its sweep on the element it is given rather than adding
an absolutely positioned one: `Absolute()` places an element against the window,
not against the box it is built in, so a bar built inside a page ran under a side
panel (the console's dock, now that the panel is gone).

The keyed row list also sets `KeepOffset`: with a `Key` and without it, MyGo
keeps the row at the top of the viewport in place, so sorting a column would
scroll the table to wherever that row moved. Keeping the offset leaves the
viewport where it is while the rows under it change order.

`VersionSelectButton.vue` assumed version lookup exists. Its Go replacement is
built when the row's manager advertises `ListVersions`; every other manager's
row installs the newest version with the one button it had, because there is
nothing to choose and the reason is the manager, not the package.

A row's context menu hangs off the checkbox cell and the package cell — both
built here, both inside the row — so a right click anywhere the pointer reads a
row opens the same items the row's buttons carry, under the same checks: an
update that the button disables is disabled in the menu too. `parts.Cell`
returns its element for this. The menu starts no flight, since a menu has no
press point to fly from, and uninstall opens the same dialog and hold.

Action availability is capability-driven, and the result is never a disappearing button: an unsupported action stays visible and disabled, with a tooltip naming the missing capability. A user must be able to tell "this manager cannot search" from "the app is broken".

Uninstall opens a dialog whose confirm is a `HoldToConfirm` gesture, so removing a
package takes a deliberate press-and-hold after the dialog is open. Batch
uninstall opens one dialog for every target and confirms them the same way. When
the user turns holding off in Settings, both this confirm and the quit dialog's
are plain danger buttons instead, and the list views learn it through their
`HoldsToConfirm` wiring.

### Version Selection

A search result whose manager lists versions can be installed at any of them.
The row's install button opens the search page's own dialog instead of starting
the task: the versions newest first with the newest already chosen, a field
filtering them, and a confirm that installs the choice. Every other manager's
install button starts the task as it always did — the control is absent rather
than disabled, because the reason is the manager.

It is a `Dialog` and not a `components.Select` because a select keeps its open
state inside MyGo, and the page has to know when the dialog opens to start the
fetch and when it closes to leave the choice alone. The dialog also holds what a
select cannot: the loading line, the failure line, and the note that the list
was cut.

The page owns the lookup: `versions` holds one `versionState` per package for the
life of the page, so opening the dialog again shows what already arrived and a
second open costs nothing. The fetch itself is the shell's job, like a search:
`UI.Versions` calls `App.ListPackageVersions` off the UI thread and answers
`search.View.SetVersions` through `Window.Update` with the sequence number the
page registered, which is how an answer from a lookup a newer one replaced is
dropped. The builders only read that state.

Sorting is the page's, not the adapter's: `npm view <name> versions --json`
answers oldest first, and every list is ordered newest first by comparing
version parts as numbers, with a release above its prereleases. The list is
capped at 100 with a line saying so, and the query filters the whole answer
before the cap, so a search reaches a version the cap hid.

Choosing a version installs it through `OnInstallVersion`,
`InstallPackage(pkg, ActionOptions{Version: v})`, so the task records the version
it goes to and the tasks page shows it. The newest is chosen when the list
arrives, because installing latest is what the button did before the dialog
existed: confirming takes one click, and choosing another version takes two. A
lookup that fails says so and offers `Install latest`, which is the same thing.

Only installing chooses a version. An update keeps the newest, because a
downgrade is a different conversation and Homebrew cannot do it at all.

### Localization

Catalogs live in `locales/` as ARB JSON, enabled by `i18n` in `mygo.json`. `mygo dev` and `mygo build` write a typed Go function per message beside the catalogs; commit the generated files so `go build` and `go test` work without the CLI.

- Keys are flat and named by area: `nav_packages`, `packages_empty`, `settings_capabilities`.
- This replaces `frontend/src/i18n/` and vue-i18n. Locale resolution is MyGo's; `go tool mygo dev -lang zh-Hans` tries a language without changing the saved preference.
- The Settings language row writes the chosen tag to `unipac.json` and calls `mygo.App.SetLocale`; startup applies the saved tag before the window opens, and an empty tag follows the system.
- Component-owned strings follow the window language from Onevra's catalog and are overridden with `onevra.<key>` messages.
- Keep keys and stored values independent of translated text.

### Background Work

The cache refresh is the main long operation. In Wails it blocked a startup goroutine; in native UI a blocking builder freezes the window.

Target behavior:

1. `App.startup` initializes the app root, registry, config, logging, and cache.
2. The window opens immediately and renders cached packages.
3. A guarded job refreshes the cache off the UI thread and publishes rows through `Window.Update`.
4. A refresh asked for while one is running sets a pending flag instead of being
   dropped, and the job runs once more when it finishes. Nothing is cancelled:
   a scan holds the cache for the whole run, and an action that lands mid-scan
   triggers that follow-up scan so the rows never describe the pre-action state.

Views may rebuild several times for one event. Trigger side effects through handled actions or explicit guarded jobs, not from rendering code.

## Data Flow

Startup:

1. `mygo.App.Run()` starts the runtime and calls the `WhenReady` callback.
2. `App.Startup` moves the previous version's data directory into the app root,
   creates the root, and points MyGo's `PathUserData` at it.
3. Config is loaded or created.
4. Logging is initialized, and `EnsureToolPath` takes the PATH the user's shell
   has.
5. Cache is initialized.
6. The task store opens, loads its history, and marks leftover unfinished rows
   cancelled.
7. The registry constructs and preflights all adapters.
8. `sidebar.NewShell` opens the main window on the Packages view.
9. Cached packages render immediately; a background job refreshes the cache.

Installed packages UI:

1. View renders rows from retained state loaded out of the cache.
2. Refresh action starts a job that calls `App.UpdateCache()`.
3. The job publishes the new rows through `Window.Update`.
4. The table filters and renders.

Manager UI:

1. `App.ListManagers()` returns adapter metadata from the registry, including
   `Available` and the effective `Enabled`.
2. `App.ManagerOverrides()` returns the saved `manager.Settings`, which is what
   the settings controls show.
3. Changing a switch or a path saves the config and calls `registry.Apply`, so
   the lists, search and actions follow without a restart.

Task UI:

1. A page action calls an `App` action method off the UI thread.
2. `App` begins one queued task per package, waits for an action slot, and starts
   the task.
3. `App` passes `task.Context()` to the registry; as the command prints,
   `util.Run` reports the command and its output lines to the task.
4. The task manager persists the metadata and coalesces changes, then calls the
   listener, which posts `Window.Update` with a fresh snapshot list.
5. `tasks.View` renders the snapshots, the chosen task's console, and a retry for
   a failure. Retrying calls the same `App` method, which creates a new task.

## Packaging

`mygo.json` is the only packaging manifest. The icon is drawn once, in
`assets/icon.png`, and that drawing is what Windows and Linux ship.

macOS takes a different route: `macos.icon` names `assets/Assets.car`, the asset
catalog that `actool` compiles from `assets/AppIcon.icon`, an Icon Composer
document. The document holds the package alone, `Assets/package.png`, on
transparency, and `icon.json` paints the background: cream in the light
appearance, warm near-black in the dark one. So macOS 26's dark and tinted icon
styles get a variant of their own instead of a treated flattened PNG, and the
`AppIcon.icns` beside it in the bundle, which older macOS reads, is MyGo's
rendering of `assets/icon.png` at all eight sizes — a Mac on macOS 12 to 25 sees
the icon it always did.

`scripts/macos-icon.sh` regenerates both artifacts from `assets/icon.png`:
`scripts/icongen/main.go` cuts the artwork out of the flat drawing, which has its
background baked in, and `actool` compiles the document. Run it after redrawing
the icon, and commit the results. The `.car` is committed rather than compiled at
build time so that a build needs no Xcode: `actool` would otherwise compile the
`.icon` only on a Mac with Xcode 26 or later, and `mygo build` elsewhere keeps
the `.icns` of the PNG and ships no dark icon, with a warning nobody reads.

One consequence: `mygo dev` shows the `.icns` of the PNG. The dark variant
appears in a `mygo build` bundle only.

`resources` copies `assets/icon.png` into the bundle as `Contents/Resources/icon.png`
as well. Nothing reads it but the update window, whose icon is a PNG among the
app's resources: the asset catalog the app itself shows is not a file it can
load, and a window with no icon is what a build without this line ships.

### Updates

`mygo.Updater` installs new versions. `mygo build` signs an archive of the app,
a delta from each of the last three published versions, and a manifest per
platform with the Ed25519 key of `go tool mygo keygen`; the app checks the
manifest and every file it names against the public key in `mygo.json` before it
replaces itself. The trust is that key, not Apple: an update needs no
notarization, and the files the app writes carry no quarantine, so the Gatekeeper
question is one a new user answers once, for the disk image. Deltas are why the
download stays small — a Go binary mostly moves code around, and bsdiff
describes that in a fraction of the archive.

`main.go` uses `plugins/updater/native`, the update window in native UI, so the
app still needs no webview. It checks ten seconds after launch, then once a day,
and its "Check for Updates…" item sits after About in a menu bar the app builds
itself: MyGo installs its default menu only when the app sets none, so one item
of the app's own means spelling the rest out. Release notes are the version's
section of `CHANGELOG.md`, which is why a version without one cannot be released.

The update window is still the plugin's, so its texts come from the plugin's
translations rather than `locales/`, and its choices live in `updater.json`
beside `config.json`. What the app owns is in Settings › About: the two
preferences as Onevra switches, and a button that opens that window now. They
read and write `updater.AutomaticChecks`, `AutomaticDownloads` and
`CheckForUpdates` through `App`, so the page keeps no copy of the state, and
`updater.OnChange` tells the page when the window changes one of them: two
surfaces, one source. A build that cannot replace itself shows the button without
the switches, and the window says why when it is pressed.

Two things this path does not share with the rest of the backend. Its proxy is
the system's, not the one in Settings: `util.SetProxy` builds the environment of
each manager's command and nothing else, so an update check goes through
MyGo's proxy resolution — the system's settings, or `HTTPS_PROXY` when the
environment has it. That separation is deliberate. The proxy in Settings exists
because a package manager's tool needs it spelled in its own variable names, and
a user who points Homebrew at a mirror has not thereby chosen where the app's own
release comes from; the app follows the desktop, as a browser does. Do not bridge
the two by setting `HTTPS_PROXY` from the config: it would hand every manager's
child process the app's network choice, and it would make a release check fail
where the desktop is configured correctly and the setting is stale.

And it is the only part of the app that replaces its own bundle, so it runs only
from a writable install: `/Applications` for an administrator, `~/Applications`
otherwise. `Updater.Enabled` is false in a development build, in a copy run from
the disk image, and in a package-manager install.

Without a Developer ID, the friction is the first install rather than the
updates: a copy dragged out of the disk image is quarantined and ad hoc signed,
so Gatekeeper asks once. `mygo build` therefore writes an `install.sh` for macOS,
which `-upload` publishes beside the manifest, and the README leads with it:
`curl` sets no quarantine flag, and the script checks the archive's size and
Ed25519 signature as the app does, then replaces the bundle in `/Applications`.
The disk image stays as the fallback, not the front door.

## Design Rules Going Forward

1. `unipac` is the maintained project. Do not modify the old Tauri project unless the user explicitly asks.
2. The views must not know the concrete package-manager set. No hardcoded manager lists, labels, icons, install commands, or special cases in UI code.
3. The backend registry is the package-manager source of truth.
4. Capabilities should drive UI availability. If a manager cannot search, install, update, uninstall, or list versions, the UI should reflect that generically.
5. Views call `App` methods, never adapters, the registry, or the cache.
6. There is no generated binding layer. `App` methods are called directly and `mygo.json` is the only packaging manifest.
7. Adapters should normalize package data into `manager.Package` before returning it.
8. Registry methods should validate manager existence, enabled state, and capabilities before calling adapter methods.
9. Cache should remain an implementation detail behind backend methods; views should not know the database schema.
10. Prefer small `App` methods that map to user workflows, not leaking adapter internals to the UI.
11. Builders stay pure: no I/O, no blocking, no background work.
12. Elements expire at the end of a build pass; application state is retained and passed by pointer.
13. Prefer Onevra controls. Reach for MyGo's styled widgets only where Onevra has no equivalent.
14. All user-visible text goes through `locales/`; no literals in builders.
15. Keep `CGO_ENABLED=0` builds working on every platform.

## Suggested Near-Term Cleanup

- The update window is MyGo's plugin, so its texts come from the plugin's
  translations rather than `locales/`. Replacing it with Onevra rows over
  `mygo.Updater` — release notes, progress, restart — removes that, and is the
  settled direction; `updater.AvailableVersion` is what such a page reads.
- The console's width lives in the page's memory: it goes back to 380 on the next
  launch, where a setting would keep the size the user gave it.
- `assets/screenshot.png` still shows the old interface.
- Install roots are not shown on a manager's settings category: where each
  manager puts its packages would be one more fact there, but the answers are
  uneven — `brew --prefix`,
  `npm prefix -g` and `uv tool dir` are exact, `pipx` and `cargo` only have a
  default path, `pip` writes into a site-packages directory that depends on the
  interpreter, and `bun pm bin -g` names the bin directory, not the install root.
  It wants an optional adapter method; confirm the shape before building it.

## Resolved

Kept so nobody re-opens them:

- The settings window does not animate a category switch. The element that
  changes identity is Onevra's content column and `SettingsOptions` has no
  transition option for it, so its categories keep snapping rather than rebuild
  the surface or hand-build its navigation to fake the effect; the fix belongs
  upstream.
- `manager.ErrorResult` returns `Success: false`.
- `GetInstalledPackages` pins the loop adapter before appending its collector.
- `logging.Init` creates its log directory and returns the real `OpenFile`
  error instead of calling `Close` on a nil `*os.File`.
- An empty scan keeps the previous cache when every manager failed; the
  registry's `reliable` flag says when that is the case, and a real empty result
  clears the cache.
- `App` methods for search, info, versions and the actions exist and route
  through the registry's capability checks.
- The module path is `github.com/RUBisco0211/unipac` on Go 1.27.3.
- The package tables' first cell and the header above it line up because the
  padding is on the table's own edge, not in the cell: Onevra lays both out
  through one call and has no per-column inset.
- A search is capped at 200 per manager and says when it cut one; Homebrew's
  details come in batches of 100 so a single command never carries thousands of
  names.
- An outdated package the installed list does not have is not added as a row.
- Installing records the version it goes to, and an action's console no longer
  holds the probes an adapter ran to decide what to run.
- On macOS a launch from outside a shell finds the managers: the app takes the
  PATH the login shell has.
- A config file that does not parse is kept as `unipac.json.bad-<time>` instead
  of being replaced without a word.
- Homebrew does not advertise `ListVersions`: `brew info --json=v2` reports one
  stable version and a head, never the versions a formula published before, so a
  picker would offer a choice of one.
- A search result from a manager that lists versions installs the version the
  user chose: the install button opens a dialog listing the versions, newest
  first, which the list filters as the user types. The dialog is the search
  page's, not the shell's: it holds one lookup per package for the life of the
  page, drops an answer a newer lookup superseded, and shows the newest version
  as the fallback when the lookup fails. Versions are sorted here rather than
  trusted from the adapter, and capped at 100 with a line saying so — the
  search above the list still reaches the ones the cap hid.
