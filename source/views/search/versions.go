package search

import (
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

// maxVersions is how many versions the picker lists at once. A registry keeps
// every version it ever published — npm answers thousands — and the oldest ones
// are not what a picker is for; the search above the list still reaches them.
const maxVersions = 100

// versionRows is how many versions the dialog shows without scrolling. The box
// is as tall as the list it holds, up to this many, so a package with three
// versions does not sit in a tall empty box.
const versionRows = 8

// versionRowHeight is the height of one version in the list, in DIPs.
const versionRowHeight = 28

// versionState is one package's version lookup: the answer, what the lookup is
// doing, and the sequence number that drops a stale one.
type versionState struct {
	// versions is the whole answer, newest first, as the backend gave it.
	versions []string
	loading  bool
	err      error
	// seq counts the lookups asked for this package. An answer about an older
	// one is dropped: a second open may have started a newer lookup.
	seq int
}

// picker is the version dialog's state: which row it is open for, what is typed
// in it, and what is chosen in it. Its signals are what the dialog shows, so a
// lookup's answer reaches the list and the confirm without the page being
// rebuilt.
type picker struct {
	open *ui.Signal[bool]
	// rev changes when the lookup's answer does, which is what remakes the list.
	rev    *ui.Signal[int]
	query  *ui.Signal[string]
	chosen *ui.Signal[string]
	pkg    manager.Package
	// key is the package the query and the choice belong to. Opening the picker
	// on another row starts clean instead of carrying the last one's.
	key string
}

// ensure makes the dialog's signals, which a picker built as a zero value
// leaves out.
func (p *picker) ensure() {
	if p.open == nil {
		p.open = ui.NewSignal(false)
	}
	if p.rev == nil {
		p.rev = ui.NewSignal(0)
	}
	if p.query == nil {
		p.query = ui.NewSignal("")
	}
	if p.chosen == nil {
		p.chosen = ui.NewSignal("")
	}
}

// bump tells the dialog that what it says changed.
func (p *picker) bump() {
	p.ensure()
	p.rev.Update(func(n int) int { return n + 1 })
}

// pickable reports whether an install can offer a version at all: the manager
// advertises the lookup, and the shell wired both halves of it. A manager
// without the capability installs the newest version as it always did, with no
// control to choose another.
func (v *View) pickable(caps manager.Capabilities) bool {
	return caps.ListVersions && v.OnVersions != nil && v.OnInstallVersion != nil
}

// openVersions opens the version dialog for a package. The first open fetches
// the list; a later one reuses what arrived, because the answer changes only as
// often as the registry publishes.
func (v *View) openVersions(pkg manager.Package) {
	v.ensure()
	if key := inventory.Key(pkg); v.picker.key != key {
		v.picker.key = key
		v.picker.query.Set("")
		v.picker.chosen.Set("")
		v.picker.bump()
	}
	v.picker.pkg = pkg
	v.fetchVersions(pkg)
	v.chooseNewest()
	v.picker.open.Set(true)
}

// chooseNewest makes the newest version the choice while nothing is chosen, so
// the dialog opens ready to confirm: installing what the registry calls latest
// is the common case, and choosing another version is the exception. A choice
// the user already made is never replaced.
func (v *View) chooseNewest() {
	v.picker.ensure()
	if v.picker.chosen.Peek() != "" {
		return
	}
	state := v.lookup()
	if state == nil || len(state.versions) == 0 {
		return
	}
	v.picker.chosen.Set(state.versions[0])
}

// lookup is the version lookup of the package the dialog is open for, nil
// before it was ever asked for.
func (v *View) lookup() *versionState {
	if v.versions == nil {
		return nil
	}
	return v.versions[v.picker.key]
}

// fetchVersions asks the shell for a package's versions, unless the answer in
// hand is one to keep.
func (v *View) fetchVersions(pkg manager.Package) {
	seq, fetch := v.BeginVersions(pkg)
	if !fetch {
		return
	}
	if v.OnVersions != nil {
		v.OnVersions(pkg, seq)
	}
}

// BeginVersions registers a lookup and reports the sequence number its answer
// must carry, and false when there is nothing to fetch: a list already in hand
// is shown again, and only a failure is retried.
func (v *View) BeginVersions(pkg manager.Package) (int, bool) {
	v.ensure()
	state := v.versionState(pkg)
	if state.loading || (state.err == nil && state.versions != nil) {
		return 0, false
	}
	state.seq++
	state.loading = true
	state.err = nil
	v.picker.bump()
	return state.seq, true
}

// SetVersions installs a lookup's answer, unless a newer lookup for the same
// package started since.
func (v *View) SetVersions(pkg manager.Package, seq int, versions []string, err error) {
	v.ensure()
	state := v.versionState(pkg)
	if state.seq != seq {
		return
	}
	state.loading = false
	if err != nil {
		state.err = err
		state.versions = nil
	} else {
		state.err = nil
		state.versions = newestFirst(versions)
	}
	v.picker.bump()
	if v.picker.open.Peek() && v.picker.key == inventory.Key(pkg) {
		// The dialog was waiting on this answer: it opens on the newest version
		// rather than on nothing to confirm.
		v.chooseNewest()
	}
}

// versionState is a package's lookup, created empty the first time it is asked
// for.
func (v *View) versionState(pkg manager.Package) *versionState {
	if v.versions == nil {
		v.versions = make(map[string]*versionState)
	}
	key := inventory.Key(pkg)
	state, ok := v.versions[key]
	if !ok {
		state = &versionState{}
		v.versions[key] = state
	}
	return state
}

// shownVersions is what the dialog lists: the answer narrowed by the typed
// query, newest first. The whole answer is filtered before it is capped, so a
// search reaches an old version the cap would have hidden, and cut says the
// list was capped.
func (v *View) shownVersions() (shown []string, cut bool) {
	state := v.lookup()
	if state == nil {
		return nil, false
	}
	query := strings.ToLower(strings.TrimSpace(v.picker.query.Peek()))
	matches := make([]string, 0, len(state.versions))
	for _, version := range state.versions {
		if query == "" || strings.Contains(strings.ToLower(version), query) {
			matches = append(matches, version)
		}
	}
	if len(matches) > maxVersions {
		return matches[:maxVersions], true
	}
	return matches, false
}

// versionDialog asks which version to install. It is declared with the page and
// shows while its signal is true: the lookup's answer arrives through
// SetVersions, which remakes what the dialog lists.
func (v *View) versionDialog() {
	pal := v.pal
	v.picker.ensure()
	parts.Dialog(pal, v.picker.open, parts.DialogOptions{Label: locales.VersionsTitle()}, func(panel ui.Element) {
		pkg := v.picker.pkg
		panel.Style(s.Width(420))
		ui.Column().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
			ui.Text(locales.VersionsTitle()).Style(
				s.FontSize(16), s.FontWeight(s.Bold), s.TextColor(pal.Text),
			)
			ui.Text(locales.VersionsFor(pkg.Name, v.Data.Name(pkg.Manager))).Style(
				s.FontSize(12.5), s.TextColor(pal.TextMuted),
			)
			v.versionQuery()
			v.versionList()
			v.versionFooter(pkg)
		})
	})
}

// versionQuery is the field the dialog filters its list with. The keyboard goes
// to it as the dialog opens, without scrolling the dialog to it, and a query
// left from the last open is selected, so typing replaces it.
func (v *View) versionQuery() {
	field := kit.TextField(kit.TextFieldOptions{
		Palette:     v.pal,
		Value:       v.picker.query,
		Icon:        icons.Search(),
		Placeholder: locales.VersionsSearch(),
		Label:       locales.VersionsSearch(),
		Grow:        true,
	})
	field.OnFocus(func(focused bool) {
		if !focused {
			return
		}
		if n := len([]rune(v.picker.query.Peek())); n > 0 {
			field.SetTextSelection(0, n)
		}
	})
	field.Focus(ui.FocusOptions{PreventScroll: true})
}

// versionList is the dialog's body: what the lookup is doing, or the versions it
// answered, newest first. The box is as tall as the list it holds, so the dialog
// is the same size for a hundred versions and for three.
func (v *View) versionList() {
	pal := v.pal
	ui.Dynamic(func() {
		v.picker.rev.Get()
		v.picker.query.Get()
		state := v.lookup()
		loading := state == nil || state.loading
		failed := state != nil && state.err != nil
		shown, cut := v.shownVersions()
		height := float32(versionRowHeight) * float32(min(len(shown), versionRows))
		if cut {
			height += 22
		}
		if loading || failed || len(shown) == 0 {
			// A line in the middle of an area a few rows tall reads as an
			// answer, where one in an empty strip reads as a broken list.
			height = versionRowHeight * 3
		}
		ui.Column().Style(
			s.Width(s.Fill), s.Height(height), s.MinHeight(0), s.NoShrink(true),
		).Children(func() {
			switch {
			case loading:
				versionMessage(locales.VersionsLoading(), pal.TextMuted)
			case failed:
				// The tool's own message is in the log: it is often a page of
				// npm warnings, and the line here is what the user can act on.
				versionMessage(locales.VersionsFailed(), pal.Danger)
			case len(shown) == 0:
				versionMessage(locales.VersionsEmpty(), pal.TextMuted)
			default:
				ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0)).Children(func() {
					if cut {
						// The list is the newest few of a longer answer, so say
						// so rather than looking like all of it.
						ui.Text(locales.VersionsTruncated(strconv.Itoa(maxVersions))).Style(
							s.FontSize(12), s.TextColor(pal.TextMuted), s.NoShrink(true),
							s.Padding(0, 8, 6, 8),
						)
					}
					kit.List(shown, func(version string) string { return version },
						func(version string, _ ui.ListRow) { v.versionRow(version) },
						kit.ListOptions[string, string]{
							Palette:   pal,
							RowHeight: versionRowHeight,
							Label:     locales.VersionsTitle(),
						},
					)
				})
			}
		})
	})
}

// versionMessage is the line the dialog shows in place of a list: what it is
// doing, why it failed, or that nothing matched.
func versionMessage(text string, color s.Color) {
	ui.Column().Style(
		s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center),
	).Children(func() {
		ui.Text(text).Style(s.FontSize(12.5), s.TextColor(color))
	})
}

// versionRow is one version to choose. The chosen one keeps a filled face, so
// the confirm below names an obvious answer.
func (v *View) versionRow(version string) {
	row := ui.ButtonBase()
	row.Key(version)
	row.Label(version)
	row.Style(
		s.Width(s.Fill), s.Height(versionRowHeight), s.Padding(0, 8), s.Gap(8), s.Radius(8),
		s.Align(s.Center), s.Justify(s.Start), s.Cursor(s.CursorDefault), s.NoShrink(true),
		s.FontSize(13),
		s.Hover(s.Background(v.pal.RowHover)),
		s.Pressed(s.Background(v.pal.ControlHover)),
		s.Dynamic(func() s.Attr {
			if v.chosen(version) {
				return s.Of(s.Background(v.pal.AccentGlow), s.TextColor(v.pal.Accent))
			}
			return s.Of(s.Background(s.Transparent), s.TextColor(v.pal.Text))
		}),
	)
	row.Children(func() {
		// The tick keeps its room whether it shows or not, so that every
		// version's words line up.
		ui.Box().Style(s.Width(14), s.NoShrink(true)).Children(func() {
			ui.Show(func() bool { return v.chosen(version) }, func() {
				ui.Icon(icons.Check()).Style(s.Size(13), s.Shrink(0), s.TextColor(v.pal.Accent))
			})
		})
		ui.Text(version).Style(s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0))
	})
	row.OnClick(func() { v.picker.chosen.Set(version) })
}

// chosen reports whether version is the picker's choice. It reads the choice,
// so only a binding calls it.
func (v *View) chosen(version string) bool {
	return v.picker.chosen.Get() == version
}

// versionFooter confirms the choice. A lookup that failed still leaves the
// package installable: the button installs the newest version, which is what
// the row's install did before the picker existed.
func (v *View) versionFooter(pkg manager.Package) {
	pal := v.pal
	ui.Row().Style(
		s.Width(s.Fill), s.Gap(8), s.Justify(s.End), s.NoShrink(true), s.Padding(4, 0, 0, 0),
	).Children(func() {
		kit.OutlineButton(pal, locales.CommonCancel(), func() { v.picker.open.Set(false) })
		ui.Show(v.pickerFailed, func() {
			install := kit.PrimaryButton(pal, locales.VersionsInstallLatest(), nil)
			install.OnClick(func() { v.installVersion(pkg, "", flight.OriginOf(install)) })
		}, func() {
			install := kit.PrimaryButton(pal, locales.VersionsConfirm(), nil)
			install.Disabled(v.pickerBlocked)
			install.OnClick(func() {
				if v.pickerBlocked() {
					return
				}
				v.installVersion(pkg, v.picker.chosen.Peek(), flight.OriginOf(install))
			})
		})
	})
}

// pickerFailed reports whether the lookup failed, which leaves the package
// installable at its newest version. It reads the dialog's state, so only a
// binding calls it.
func (v *View) pickerFailed() bool {
	v.picker.rev.Get()
	state := v.lookup()
	return state != nil && state.err != nil
}

// pickerBlocked reports whether the confirm waits: a lookup is still running, or
// nothing is chosen. It reads the dialog's state, so only a binding calls it.
func (v *View) pickerBlocked() bool {
	v.picker.rev.Get()
	state := v.lookup()
	if state == nil || state.loading {
		return true
	}
	return v.picker.chosen.Get() == ""
}

// installVersion closes the dialog and starts the install. An empty version asks
// for the newest, the way a plain install does.
func (v *View) installVersion(pkg manager.Package, version string, at flight.Origin) {
	v.picker.open.Set(false)
	if v.OnInstallVersion != nil {
		v.OnInstallVersion(pkg, version, at)
	}
}

// newestFirst orders versions the way a picker should show them: newest first,
// and a release above its own prereleases. The adapters answer in whatever order
// their tool prints, so the page does not rely on it.
func newestFirst(versions []string) []string {
	out := slices.Clone(versions)
	slices.SortStableFunc(out, func(a, b string) int {
		return -compareVersions(a, b)
	})
	return out
}

// compareVersions orders two version strings: -1, 0 or 1. Parts compare
// numerically where both are numbers, a number sorts above a word, a version
// with a part the other lacks sorts above it (1.2.1 above 1.2), and a release
// sorts above its prereleases (1.2.0 above 1.2.0-beta.1).
func compareVersions(a, b string) int {
	aParts, aPre := splitVersion(a)
	bParts, bPre := splitVersion(b)
	for i := range min(len(aParts), len(bParts)) {
		if order := comparePart(aParts[i], bParts[i]); order != 0 {
			return order
		}
	}
	if len(aParts) != len(bParts) {
		if len(aParts) > len(bParts) {
			return 1
		}
		return -1
	}
	switch {
	case aPre == "" && bPre == "":
		return 0
	case aPre == "":
		return 1
	case bPre == "":
		return -1
	}
	aPrerelease, bPrerelease := strings.Split(aPre, "."), strings.Split(bPre, ".")
	for i := range min(len(aPrerelease), len(bPrerelease)) {
		if order := comparePart(aPrerelease[i], bPrerelease[i]); order != 0 {
			return order
		}
	}
	switch {
	case len(aPrerelease) == len(bPrerelease):
		return 0
	case len(aPrerelease) > len(bPrerelease):
		return 1
	default:
		return -1
	}
}

// splitVersion cuts a version into its dot-separated parts and its prerelease.
// A leading "v" and the build metadata after "+" carry no order, so both go.
func splitVersion(version string) (parts []string, prerelease string) {
	version = strings.TrimPrefix(strings.TrimSpace(version), "v")
	if i := strings.IndexByte(version, '+'); i >= 0 {
		version = version[:i]
	}
	if i := strings.IndexByte(version, '-'); i >= 0 {
		return strings.Split(version[:i], "."), version[i+1:]
	}
	return strings.Split(version, "."), ""
}

// comparePart orders one dot-separated part of a version.
func comparePart(a, b string) int {
	aNumber, aNumeric := numericPart(a)
	bNumber, bNumeric := numericPart(b)
	switch {
	case aNumeric && bNumeric:
		// Compare the digits rather than converting them, so a part longer than
		// an int still orders by value.
		if len(aNumber) != len(bNumber) {
			if len(aNumber) > len(bNumber) {
				return 1
			}
			return -1
		}
		return strings.Compare(aNumber, bNumber)
	case aNumeric:
		return 1
	case bNumeric:
		return -1
	}
	return strings.Compare(strings.ToLower(a), strings.ToLower(b))
}

// numericPart reports the digits of a part with their leading zeros dropped, so
// two of them compare as numbers.
func numericPart(part string) (string, bool) {
	if part == "" {
		return "", false
	}
	for _, r := range part {
		if r < '0' || r > '9' {
			return "", false
		}
	}
	digits := strings.TrimLeft(part, "0")
	if digits == "" {
		return "0", true
	}
	return digits, true
}
