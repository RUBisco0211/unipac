# UniPac

UniPac is a desktop package manager: one place to inspect and act on packages
installed by Homebrew, Bun, npm, pnpm, pip, pipx, Cargo, Go, Mac App Store and
UV Tool, without learning each manager's command line.

The window is native Go, drawn by [MyGo](https://github.com/egoist/mygo) 1.0
with controls from UniPac's own `source/views/kit` component library. One
binary, no webview, no JavaScript.

Read [.agents/ARCHITECTURE.md](.agents/ARCHITECTURE.md) before changing code.
[.agents/UI_KIT.md](.agents/UI_KIT.md) documents the `source/views/kit`
component library and MyGo 1.0 retained-UI conventions.
[.agents/PACKAGE_MANAGER_ADAPTERS.md](.agents/PACKAGE_MANAGER_ADAPTERS.md) holds
adapter capability boundaries and per-manager CLI details.

The app was rebuilt from Wails + Vue into MyGo native UI; the architecture
document records what that settled. Open questions live in the "Suggested
Near-Term Cleanup" section there.

## Skills

- `.agents/skills/mygo-maintenance/` — MyGo lifetime, identity, threading and
  testing rules.

Load it (along with `.agents/UI_KIT.md`) before writing or reviewing UI code.

## Rules

- The repository root is the Go module root and the directory MyGo works in:
  `go.mod`, `go.sum`, `mygo.json`, `assets/` and `dist/` sit there. The app's Go
  packages are under `source/`. Run every Go and MyGo command from the root.
- Build with `CGO_ENABLED=0`; every platform builds from any machine.
- The macOS icon is generated, never edited in place. `scripts/macos-icon.sh`
  makes `assets/AppIcon.icon/Assets/package.png` from `assets/icon.png` and
  compiles `assets/Assets.car` from the document, and both are committed. Run it
  after changing the drawing or the document, and commit what it writes: the
  build only copies the catalog, so a stale one ships without a word.
- The backend registry is the source of truth for managers. Never hardcode a
  manager list, label, icon or command in the UI.
- Views call `App` methods. Never call adapters, the registry or the cache
  directly.
- View builders (`Build(pal kit.Palette)` or `Build()`) run on the UI thread on
  mount and update mounted elements through signals, memos, and reactive
  bindings: no I/O, no parsing, no blocking, no background work inside them.
  Input signals survive remounts; derived memos and watches must be recreated
  under the current mounted owner.
- `views/` is one package per page (`list`, `search`, `settings`, `tasks`) plus
  the shared packages `kit` (window shells, sidebars, controls, tables, dialogs,
  toasts, settings surface), `inventory` (the `Service` interface and shared
  state), `parts`, `dock` (a console dock along the bottom edge), `ansi` and
  `flight`. Pages never import each other or `views` itself; the shell owns the
  wiring and passes callbacks to a page's exported fields.
- Prefer `views/kit` controls. Use MyGo's `ui` primitives directly for layout
  and where `views/kit` has no equivalent.
- The settings page is one `kit.Settings` surface: categories, search, and
  manager overrides live in one catalog rather than a separate managers page.
- The app updates itself from signed releases. The signing key is made once with
  `go tool mygo keygen` and never regenerated: installed copies accept only
  updates signed with it, so the secret half lives in the repository secret
  `MYGO_UPDATER_PRIVATE_KEY` and nowhere in the tree.
- `CHANGELOG.md` holds one section per released version and nothing else. No
  `Unreleased` section, and no section that describes what a later version ships:
  a version's section is that release's notes, which `mygo build` reads and the
  update window shows. Write it in the change that bumps `version` and tags it, so
  a version without one cannot be built for release.
- `README.md` and `CHANGELOG.md` are read by users: the README by someone
  deciding whether to install, the changelog by an installed copy in the update
  window. Neither says what a user cannot see or act on — no toolkit or
  dependency versions, CI, tests, file and field names, release steps, or how a
  fix was found. A fix is one line saying what now works.
- All user-visible text goes through the catalogs in `locales/`.
- Tests live in the package they test. Use `package foo_test` when the test only
  touches exported API; do not add a cross-package test directory.
- Commit messages describe the actual code changes and behavior fixed or added
  using Conventional Commits (e.g. `fix(mas): reject non-numeric app IDs`),
  never generic meta-descriptions like "address review feedback" or "fix PR
  comments".

## Verification

```sh
gofmt -l .
CGO_ENABLED=0 go test ./...
CGO_ENABLED=1 go test -race ./...
go tool mygo vet .
```

`mygo vet` runs `go vet ./...` and adds the native UI lifetime checks. `gofmt -l .`
must print nothing. The race detector needs cgo, which is why it is the one step
without `CGO_ENABLED=0`; two tests only check what they describe under it.
Layout and platform behavior need review in a desktop session on each claimed
platform; headless tests do not prove native behavior.
