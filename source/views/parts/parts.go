// Package parts holds the presentational pieces the pages share: package table
// columns and cells, badges, the loading bar, placeholders, row action slots,
// separators and the labels a task's kind or message gets. Nothing here keeps
// state; a part is made once and forgotten, and what moves is read by a
// binding.
package parts

import (
	"math"
	"strings"

	"github.com/RUBisco0211/unipac/source/backend/core/manager"
	"github.com/RUBisco0211/unipac/source/backend/tasks"
	"github.com/RUBisco0211/unipac/source/locales"
	"github.com/RUBisco0211/unipac/source/views/inventory"
	"github.com/RUBisco0211/unipac/source/views/kit"
	"github.com/RUBisco0211/unipac/source/views/uiassets"
	"github.com/RUBisco0211/unipac/source/views/uiassets/icons"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// markNote annotates a package's name with what the page knows about it. A mark
// and a word, not a pill: this says something about the name rather than giving
// the row a label of its own.
func markNote(mark inventory.Mark) {
	var icon *ui.SVG
	var text string
	var color s.Color
	switch mark {
	case inventory.MarkInstalled:
		icon, text, color = icons.Check(), locales.SearchInstalled(), s.Palette.Success
	case inventory.MarkUpdate:
		icon, text, color = icons.CircleArrowUp(), locales.SearchUpdateAvailable(), s.Palette.Accent
	default:
		return
	}
	ui.Row().Style(s.Gap(4), s.Align(s.Center)).Children(func() {
		ui.Icon(icon).Style(s.Size(12), s.NoShrink(true), s.TextColor(color))
		ui.Text(text).Style(s.FontSize(12), s.TextColor(color))
	})
}

// TitleButton builds an icon button in the title bar. Every one of them sits in
// the same box, so the tasks button and a page's own line up: the button is
// square around its glyph, and the box keeps its height off the row's.
func TitleButton(p kit.Palette, icon *ui.SVG, label string) ui.Element {
	var button ui.Element
	ui.Box().Style(s.NoShrink(true), s.Width(32), s.Height(28), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
		button = kit.IconButton(kit.IconButtonOptions{Palette: p, Icon: icon, Label: label})
	})
	return button
}

// ManagerLabel shows a manager as its mark and its name, which is how a table
// row says which manager a package belongs to. The mark is the brand's colored
// artwork at a row's size — smaller than the settings sidebar draws it, because
// a row is denser than a navigation item — and a manager without one shows its
// name alone.
func ManagerLabel(id, label string) {
	logo := uiassets.ManagerLogo(id)
	ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
		if logo != nil {
			ui.Image(func() ui.ImageSource { return logo }).Fit(ui.Contain).Style(
				s.Width(14), s.Height(14), s.Radius(2.8), s.NoShrink(true),
			)
		}
		ui.Text(label).Style(s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0))
	})
}

// LoadingBar draws a thin indeterminate bar along the top edge of e: a
// highlight sweeping across while the table inside it loads or reloads.
//
// It paints on e rather than adding an element, because an absolute one measures
// the window, not the box it is built in: a page with a side panel had the bar
// run under the panel. Painting on the box keeps it within the page's share by
// construction, and it takes no room, as before.
func LoadingBar(e ui.Element) {
	e.Draw(func(p *ui.Painter, r ui.Rect) {
		if r.W <= 0 {
			return
		}
		// Keep the bar moving on its own; nothing else asks for these frames.
		p.RepaintNext()
		const (
			height = 2
			span   = 0.28 // the highlight's share of the width
			period = 1.2  // seconds per sweep
		)
		track := ui.Rect{X: r.X, Y: r.Y, W: r.W, H: height}
		p.Fill(track, s.Palette.Border.Alpha(0.35), 0)
		seconds := float64(p.Now().UnixNano()) / 1e9
		phase := math.Mod(seconds, period) / period
		width := r.W * span
		x := r.X - width + (r.W+width)*float32(phase)
		// The sweep starts and ends beyond the box, as a marquee does, so clamp
		// it here rather than trusting the box to clip its last and first
		// fractions: a bar that paints one pixel past the table is the bug this
		// element was moved onto the box to fix.
		start, end := max(r.X, x), min(r.X+r.W, x+width)
		if end > start {
			p.Fill(ui.Rect{X: start, Y: r.Y, W: end - start, H: height}, s.Palette.Accent, 0)
		}
	})
}

// Placeholder fills a page with a centred icon and a line of text.
func Placeholder(text string) {
	ui.Column().Style(
		s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center),
		s.Gap(12), s.Padding(24),
	).Children(func() {
		ui.Icon(icons.Package()).Style(s.Size(40), s.NoShrink(true), s.TextColor(s.Palette.TextMuted.Alpha(0.5)))
		ui.Text(text).Style(s.TextColor(s.Palette.TextMuted))
	})
}

// Fields are the columns shared by the installed, outdated and search
// tables, in order: package, installed version, latest version, manager.
func Fields() []ui.TableColumn {
	return []ui.TableColumn{
		{Title: locales.TablePackage(), ID: "name", MinWidth: 180, Sortable: true, Fixed: true},
		{Title: locales.TableInstalled(), ID: "version", Width: 100, Sortable: true, Fixed: true},
		{Title: locales.TableLatest(), ID: "latest", Width: 100, Sortable: true, Fixed: true},
		{Title: locales.TableManager(), ID: "manager", Width: 108, Sortable: true, Fixed: true, Align: s.Center},
	}
}

// SearchFields are the columns of a search result. A package found by search is
// not installed, so there is no installed version to show.
func SearchFields() []ui.TableColumn {
	fields := Fields()
	return append(fields[:1], fields[2:]...)
}

// SearchFieldIndex maps a search column back to its Fields index.
var SearchFieldIndex = []int{0, 2, 3}

// Cell renders field, indexing Fields. mark is what the page says about the
// package beside its name, which only a search result has. It returns the
// element, so a page can hang what it alone offers off the same one, such as
// its context menu; an unknown field builds nothing and returns an empty
// element.
func Cell(pkg manager.Package, field int, managerName func(string) string, mark inventory.Mark) ui.Element {
	switch field {
	case 0:
		return ui.Row().Style(s.Gap(8), s.Align(s.Center), s.MinWidth(0)).Children(func() {
			ui.Icon(icons.Package()).Style(s.Size(16), s.NoShrink(true), s.TextColor(s.Palette.TextMuted))
			ui.Column().Style(s.Gap(1), s.MinWidth(0)).Children(func() {
				ui.Row().Style(s.Gap(6), s.Align(s.Center), s.MinWidth(0)).Children(func() {
					ui.Text(pkg.Name).Style(
						s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0),
					).Tooltip(pkg.Name)
					markNote(mark)
				})
				description := pkg.Description
				if description == "" {
					description = locales.TableNoDescription()
				}
				ui.Text(description).Style(
					s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0), s.TextColor(s.Palette.TextMuted),
				).Tooltip(description)
			})
		})
	case 1:
		return VersionMark(pkg.Version)
	case 2:
		latest := pkg.LatestVersion
		if latest == "" {
			latest = pkg.Version
		}
		color := s.Palette.TextMuted
		if pkg.Outdated {
			color = s.Palette.Accent
		}
		return ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
			ui.Icon(icons.GitBranch()).Style(s.Size(14), s.NoShrink(true), s.TextColor(color))
			version := OrDash(latest)
			ui.Text(version).Style(
				s.SingleLine(true), s.Ellipsis("…"), s.TextColor(color),
			).Tooltip(version)
		})
	case 3:
		ManagerLabel(pkg.Manager, managerName(pkg.Manager))
	}
	return ui.Element{}
}

// VersionMark is a version with the tag that says what it is: a package's
// installed version in a row, and a manager's own version on its settings page.
// It keeps the tooltip, because a version is read at a glance and checked only
// when something looks wrong.
func VersionMark(version string) ui.Element {
	return ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
		ui.Icon(icons.Tag()).Style(s.Size(14), s.NoShrink(true), s.TextColor(s.Palette.TextMuted))
		value := OrDash(version)
		ui.Text(value).Style(
			s.SingleLine(true), s.Ellipsis("…"), s.TextColor(s.Palette.TextMuted),
		).Tooltip(value)
	})
}

// OrDash keeps empty cells readable.
func OrDash(value string) string {
	if value == "" {
		return "-"
	}
	return value
}

// ActionSlot wraps a control that may be disabled. MyGo shows no tooltip
// anchored on a disabled element, so the reason hangs on the wrapper instead.
func ActionSlot() ui.Element {
	return ui.Row().Style(s.NoShrink(true), s.Align(s.Center))
}

// ActionTooltip explains a disabled action; an enabled one needs no reason.
func ActionTooltip(slot ui.Element, enabled bool, reason string) {
	if enabled || reason == "" {
		return
	}
	slot.Tooltip(reason)
}

// Divider is a hairline rule between sections.
func Divider() {
	ui.Box().Style(s.Width(s.Fill), s.Height(1), s.NoShrink(true), s.Background(s.Palette.Border.Alpha(0.5)))
}

// TaskMessage shows the one message UniPac writes itself in the window's
// language.
func TaskMessage(task tasks.Snapshot) string {
	switch task.Message {
	case tasks.InterruptedMessage:
		return locales.TasksInterrupted()
	case tasks.CancelledMessage:
		return locales.TasksCancelledByUser()
	default:
		return task.Message
	}
}

// Operation names a task kind in the user's language.
func Operation(kind tasks.Kind) string {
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

// ManagerLogo is a manager's brand mark, when it has one, ready for a slot that
// shows images in their own colors. The marks are assets the interface embeds,
// read by manager ID, so no manager is named here; nil leaves the slot as it
// was, for a manager that ships no artwork.
func ManagerLogo(id string) ui.ImageSource { return uiassets.ManagerLogo(id) }

// Capability is one thing a manager may offer, named the way the pages show it
// and the copied diagnostics spell it.
type Capability struct {
	Name      string
	Supported bool
}

// Capabilities names what a manager advertises, in the order the adapter guide's
// capability matrix lists them.
func Capabilities(caps manager.Capabilities) []Capability {
	return []Capability{
		{locales.CapabilityInstalled(), caps.ListInstalled},
		{locales.CapabilityOutdated(), caps.ListOutdated},
		{locales.CapabilityPackageInfo(), caps.Detail},
		{locales.CapabilitySearch(), caps.Search},
		{locales.CapabilityInstall(), caps.Install},
		{locales.CapabilityUninstall(), caps.Uninstall},
		{locales.CapabilityUpdate(), caps.Update},
		{locales.CapabilityVersions(), caps.ListVersions},
	}
}

// CapabilityBadges shows what a manager offers, one badge per capability: a check
// in green for what it does and a cross in red for what it does not, so a gap is
// visible at a glance instead of read out of a sentence.
func CapabilityBadges(caps manager.Capabilities) {
	ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Wrap(true)).Children(func() {
		for _, item := range Capabilities(caps) {
			capabilityBadge(item.Name, item.Supported)
		}
	})
}

// capabilityBadge is one pill: its mark and its word, in the colour that says
// whether the manager offers it.
func capabilityBadge(name string, supported bool) {
	bg, fg, icon := s.Palette.Success.Alpha(0.14), s.Palette.Success, icons.Check()
	if !supported {
		bg, fg, icon = s.Palette.Danger.Alpha(0.16), s.Palette.Danger, icons.X()
	}
	ui.Box().Style(
		s.Direction(s.Horizontal), s.Height(18), s.Padding(0, 7), s.Radius(9), s.NoShrink(true),
		s.Align(s.Center), s.Justify(s.Center), s.Gap(4),
		s.Background(bg), s.TextColor(fg),
		s.FontSize(11), s.FontWeight(s.Semibold),
	).Children(func() {
		ui.Icon(icon).Style(s.Size(11), s.NoShrink(true))
		ui.Text(name).Style(s.SingleLine(true))
	})
}

// UnsupportedCapabilities names the actions a manager does not advertise, for a
// text that has no room for badges, and is empty when the manager offers every
// one.
func UnsupportedCapabilities(caps manager.Capabilities) string {
	missing := make([]string, 0, 8)
	for _, item := range Capabilities(caps) {
		if !item.Supported {
			missing = append(missing, item.Name)
		}
	}
	if len(missing) == 0 {
		return ""
	}
	return locales.SettingsUnsupported(strings.Join(missing, locales.CommonListSeparator()))
}

// SearchField makes a page's search box select what it already holds when the
// focus arrives, so typing replaces the old query instead of landing in the
// middle of it. value is the query the box is bound to.
func SearchField(box *ui.TextInputElement, value *ui.Signal[string]) *ui.TextInputElement {
	box.OnFocus(func(focused bool) {
		if !focused {
			return
		}
		if n := len([]rune(value.Peek())); n > 0 {
			box.SetTextSelection(0, n)
		}
	})
	return box
}
