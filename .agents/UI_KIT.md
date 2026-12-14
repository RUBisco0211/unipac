# UniPac UI Kit (`source/views/kit`)

`source/views/kit` is UniPac's custom component library built directly on
MyGo 1.0's retained, signal-driven `ui` engine and `style` attributes. It
provides the window shells, sidebars, controls, tables, dialogs, toasts, and
settings surface used across `source/views/`.

Prefer `views/kit` controls over raw MyGo widgets. Reach for MyGo's `ui`
primitives directly for layout (`ui.Box`, `ui.Column`, `ui.Row`, `ui.Spacer`,
`ui.Grid`, `ui.Overlay`), formatted text (`ui.Text`, `ui.Textf`), and anything
`views/kit` does not wrap.

## Theme, Washes, and Backdrop (`theme.go`)

Colors are derived from a **Wash** — one of five paired light/dark gradient
presets (`amber` default, `mist`, `sand`, `slate`, `paper`), each carrying an
OKLCH tone used to generate a consistent `kit.Palette` and matching `ui.Theme`
pair:

- `kit.DefaultWash` (`"amber"`), `kit.Washes()`, `kit.WashIDs()`,
  `kit.WashByID(id)` (unknown IDs fall back to `DefaultWash`).
- `kit.ThemesFor(wash)` / `kit.ThemeFor(wash, dark)` build the light/dark
  `*ui.Theme` values wired into a window so native and custom controls share the
  same accent, selection, and focus colors.
- `kit.Use(wash)` / `kit.PaletteFor(wash)` resolve the reactive `Palette` once
  at the top of a window's view and pass it down to pages and controls.
- `kit.Backdrop(wash)` paints the opaque two-layer wash canvas;
  `kit.TranslucentBackdrop(wash)` lowers the backdrop alpha so window
  `Vibrancy` shows through behind the sidebar.
- `kit.Pill(p)` styles raised ceramic pills (such as selected sidebar rows);
  `kit.Sheen(p, radius)` adds a subtle top-edge highlight on raised surfaces.

## Window Shells & Navigation (`shell.go`)

- `kit.MainWindowOptions` and `kit.NewSidebarShell`: hidden inset title bar with
  window vibrancy, translucent wash backdrop, resizable sidebar (200–320 DIP,
  default 230, double-click handle to reset, `Cmd+B` toggle), floating rounded
  content card (`8 DIP` margin, `44 DIP` draggable header aligned with the
  macOS traffic lights), and a bottom-right `ToastViewport`.
- `kit.SettingsWindowOptions` and `kit.NewWindowShell`: standalone window shell
  with wash backdrop and persisted window geometry (`StateKey`).
- `kit.Sidebar`, `kit.SidebarSection`, and `kit.SidebarItem`: sidebar container,
  section headings with optional trailing actions, and navigation rows with
  optional trailing badges/counts.

## Controls & Icons (`controls.go`, `views/uiassets/icons`)

- **Buttons**: `kit.Button`, `kit.PrimaryButton`, `kit.OutlineButton`,
  `kit.DangerButton`, `kit.GhostButton`, `kit.LinkButton`, `kit.IconButton`
  (plain and compact variants), and `kit.DropdownButton`.
- **Inputs & toggles**: `kit.TextField`, `kit.Select[T]`, `kit.Checkbox`, and
  `kit.Switch`.
- **Feedback & overlays**: `kit.Badge` / `kit.BadgeFunc`, `kit.Skeleton`,
  `kit.Divider`, `kit.Tooltip`, `kit.Popover` / `kit.PopoverHeader` /
  `kit.PopoverCheckRow`, and `kit.Icon`.
- **Destructive confirmations**: use a modal `kit.Dialog` with a standard
  `kit.DangerButton` (there is no press-and-hold confirmation gesture).
- **Icons**: `source/views/uiassets/icons` wraps the Lucide icons UniPac uses
  via `github.com/eduardolat/gomponents-lucide` (tree-shaken by the Go linker),
  pre-parsed at package initialization into cached immutable `*ui.SVG` values.

## Tables & Lists (`table.go`)

- `kit.Table[T, K]` wraps MyGo's virtualized `ui.Table` with reactive zebra
  striping (`p.RowStripe`), optional rounded rows (`Round: true`), hover and
  selection fills (`p.TableSelected`, or `p.TableRaised` for taller raised
  rows). Set `Fixed: true` on columns unless interactive resizing/reordering is
  explicitly bounded, so dragging a column edge cannot push trailing columns
  outside the viewport.
- `kit.List[T, K]` wraps MyGo's virtualized `ui.List` with the kit's hover and
  selection styles.

## Dialogs & Toasts (`dialog.go`)

- `kit.Dialog`, `kit.DialogTitle`, and `kit.DialogActions` wrap
  `ui.DialogBase` with a centered card, fade-and-rise transition, and a
  `blurredScrim` material. MyGo skips an element's `Background` when a
  `Material` is set, so `blurredScrim` paints both `glass.Blur` and the
  translucent `p.Overlay` darkening layer inside one `Material`.
- `kit.ToastViewport` anchors toasts at the bottom-right corner; use
  `kit.ToastInfo`, `kit.ToastSuccess`, and `kit.ToastError` (or `c.AddToast`)
  to show them.

## Settings Surface (`settings.go`)

- `kit.Settings` (`SettingsOptions`, `SettingsSection`, `SettingsCategory`,
  `SettingsGroup`, `SettingsRow`) renders the entire settings window as one
  searchable catalog: a wash-backed category sidebar, a `Cmd+F` search field
  filtering rows across all categories, section-level actions, and grouped rows
  supporting inline or `Stacked` layouts.

## MyGo 1.0 Retained-UI Rules & Caveats

All components in `views/kit` and all views consuming them must follow these
rules:

1. **Views mount once**: never call `sig.Get()` directly in a builder body —
   that creates an untracked read that will not react to later updates. Pass
   signals, memos, or closures to reactive attributes/constructors
   (`ui.Text(sig)`, `ui.Textf`, `s.Dynamic(...)`), wrap conditional/dynamic
   subtrees in `ui.Show`, `ui.For`, `ui.Dynamic`, `ui.DynamicOn`, or
   `ui.Effect`, or use `sig.Peek()` when a one-time read is intentional.
2. **Never build elements in handlers or goroutines**: calling `ui.Box()` etc.
   inside `OnClick` or a background goroutine panics. Mutate signals to drive
   `ui.Show` / `ui.For` / `ui.Dynamic`.
3. **Non-comparable signals**: `ui.NewSignal` requires `comparable`. Use
   `ui.NewSignalFunc(init, equal)` for slices, maps, or structs containing them
   (`nil` equality notifies on every `Set`).
4. **Element-specific methods before `.Style(...)`**: call `.Placeholder(...)`,
   `.OnSubmit(...)`, `.Fit(...)`, etc. before `.Style(...)`, because
   `.Style(...)` returns a plain `ui.Element`.
5. **Owner lifetime across remounts**: input signals and `*ui.Set` selections
   may live on a retained view struct and survive remounts (page switches, wash
   changes), while derived `ui.Memo` and `ui.Watch` computations belong to the
   current mounted owner and must be recreated on each mount.
6. **Custom `Draw` callbacks**: `Draw` does not track signals. Read state with
   `sig.Peek()` and trigger repaints via `el.Repaint()` inside a `ui.Effect`.
   `p.Border(r, c, width, radius)` takes `width` before `radius`; start matrix
   transforms from `ui.Identity`; use `p.RepaintNext()` or `p.RepaintAfter(d)`
   for animations.
7. **Background updates**: marshal UI state changes from goroutines to the UI
   thread with `c.Post(func() { ... })` or `win.Update(...)`. `win.Invalidate()`
   only repaints and does not re-run view builders.
8. **Headless UI tests**: every `ui.NewTester` test should verify reactive
   hygiene (`len(tt.Untracked()) == 0`, `len(tt.StaticEffects()) == 0`,
   `len(tt.OwnedWrites()) == 0`), as enforced by `views/internal/testui`.
