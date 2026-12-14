package parts

import (
	"github.com/RUBisco0211/unipac/source/backend/core/manager"
	"github.com/RUBisco0211/unipac/source/locales"
	"github.com/RUBisco0211/unipac/source/views/kit"
	"github.com/RUBisco0211/unipac/source/views/uiassets/icons"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// PackagePage is one package's own page, shown in a dialog: the state a page
// keeps, and the builder every page that lists packages calls. The three
// tables — installed, outdated and search — show the same page, so a reader
// who learns it once reads it everywhere.
type PackagePage struct {
	// Open is the dialog's state; the header's close button and Escape clear it.
	Open *ui.Signal[bool]
	// pkg is the package the page is about, and what its own entry answered.
	pkg     manager.Package
	detail  manager.Detail
	loading *ui.Signal[bool]
	// rev changes when what the page says changes, which is what rebuilds it:
	// the dialog's panel is made once, and the page inside follows this.
	rev *ui.Signal[int]
}

// ensure makes the state's signals, which a page built as a literal leaves out.
func (p *PackagePage) ensure() {
	if p.Open == nil {
		p.Open = ui.NewSignal(false)
	}
	if p.loading == nil {
		p.loading = ui.NewSignal(false)
	}
	if p.rev == nil {
		p.rev = ui.NewSignal(0)
	}
}

// bump tells the page that what it says changed.
func (p *PackagePage) bump() {
	p.rev.Update(func(n int) int { return n + 1 })
}

// Show opens the page for pkg, dropping what the previous package answered: a
// page is about one package at a time.
func (p *PackagePage) Show(pkg manager.Package) {
	p.ensure()
	p.pkg = pkg
	p.detail = manager.Detail{}
	p.loading.Set(false)
	p.bump()
	p.Open.Set(true)
}

// Loading says the page's facts are being read, so the dialog says so instead of
// showing empty rows.
func (p *PackagePage) Loading() {
	p.ensure()
	p.loading.Set(true)
	p.bump()
}

// Apply installs what was read about pkg. An answer for another package is
// dropped: the dialog has moved on since. A read that failed is silent here — the
// rows a manager did not answer show their dash, and the shell has logged why —
// because a page that says "not found" under every field reads as an error the
// user must fix.
func (p *PackagePage) Apply(pkg manager.Package, detail manager.Detail, err error) {
	p.ensure()
	if p.pkg.Manager != pkg.Manager || p.pkg.Name != pkg.Name {
		return
	}
	p.loading.Set(false)
	p.detail = detail
	p.bump()
}

// Pkg is the package the page shows, and whether it shows one at all.
func (p *PackagePage) Pkg() (manager.Package, bool) {
	if p.pkg.Name == "" {
		return manager.Package{}, false
	}
	return p.pkg, true
}

// PackagePageOptions is what the page's buttons do and how it is drawn, which
// the page hosting it decides.
type PackagePageOptions struct {
	// Palette is the wash the dialog and its skeleton bars are drawn in.
	Palette kit.Palette
	// OnOpenURL opens a web address, and OnReveal shows a path in the file
	// manager. Either may be nil, which makes the address plain text.
	OnOpenURL func(string)
	OnReveal  func(string)
	// ShowLocation tells whether the page is about a copy on this machine: a
	// search result is not installed here, so it has no location to show.
	ShowLocation bool
}

// Build draws the dialog. Call it once, in the page's view body: what arrives
// later is rebuilt inside the panel.
func (p *PackagePage) Build(o PackagePageOptions) {
	p.ensure()
	if p.pkg.Name == "" {
		return
	}
	Dialog(o.Palette, p.Open, DialogOptions{}, func(panel ui.Element) {
		panel.Label(func() string {
			p.rev.Get()
			return p.pkg.Name
		})
		// Selectable: the page is read to be copied — the summary into a note, a
		// license into a report — and one scope covers every paragraph, so a drag
		// across the summary's lines takes all of them.
		panel.Selectable()
		ui.Dynamic(func() {
			// What the page says changes with each answer.
			p.rev.Get()
			p.content(o)
		})
	})
}

// content is the page's own layout, rebuilt as the facts arrive.
func (p *PackagePage) content(o PackagePageOptions) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
		p.header(o)
		p.summary(o)
		ui.Column().Style(s.Width(s.Fill)).Children(func() {
			p.versionRow(o)
			Divider()
			textRow(o.Palette, locales.DetailPublisher(), p.detail.Publisher, p.loading.Peek(), 100)
			Divider()
			textRow(o.Palette, locales.DetailLicense(), p.detail.License, p.loading.Peek(), 80)
			Divider()
			linkRow(o.Palette, locales.DetailHomepage(), p.detail.Homepage, p.loading.Peek(), 160, o.OnOpenURL)
			if o.ShowLocation {
				Divider()
				linkRow(o.Palette, locales.DetailLocation(), p.detail.Path, p.loading.Peek(), 160, o.OnReveal)
			}
		})
	})
}

// header is the package the page is about, the manager it came from, and the way
// out: a close button at the trailing edge, where a dialog's is.
func (p *PackagePage) header(o PackagePageOptions) {
	ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(10), s.Align(s.Start)).Children(func() {
		if logo := ManagerLogo(p.pkg.Manager); logo != nil {
			ui.Image(func() ui.ImageSource { return logo }).Fit(ui.Contain).Style(
				s.Width(20), s.Height(20), s.Radius(4), s.NoShrink(true),
			)
		}
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1)).Children(func() {
			ui.Text(p.pkg.Name).Style(
				s.FontSize(15), s.FontWeight(s.Semibold), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0),
			).Tooltip(p.pkg.Name)
			// The project's own name, when the registry spells it differently:
			// "Android SDK Platform-Tools" beside the token brew installed.
			if full := p.detail.Name; full != "" && full != p.pkg.Name {
				ui.Text(full).Style(
					s.FontSize(11.5), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.Ellipsis("…"),
				)
			}
		})
		kit.IconButton(kit.IconButtonOptions{
			Palette: o.Palette, Icon: icons.X(), Label: locales.DetailClose(),
			OnClick: func() { p.Open.Set(false) },
		})
	})
}

// summary is the project's own line. While the facts are being read, the block
// pulses in the shape the lines will take, so nothing jumps when they arrive.
func (p *PackagePage) summary(o PackagePageOptions) {
	if p.loading.Peek() && p.detail.Summary == "" && p.pkg.Description == "" {
		ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Label(locales.DetailLoading()).Children(func() {
			kit.Skeleton(o.Palette, 420, 8)
			kit.Skeleton(o.Palette, 300, 8)
		})
		return
	}
	text := p.detail.Summary
	if text == "" {
		text = p.pkg.Description
	}
	if text != "" {
		ui.Text(text).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.Wrap(true))
	}
}

// versionRow is the installed version and, when the manager offers another, the
// one it offers. A search result is not installed here, so it shows the version it
// can be installed at and no installed one.
func (p *PackagePage) versionRow(o PackagePageOptions) {
	installed := p.detail.Version
	if installed == "" {
		installed = p.pkg.Version
	}
	latest := p.detail.Latest
	if latest == "" {
		latest = p.pkg.LatestVersion
	}
	loading := p.loading.Peek()
	if o.ShowLocation {
		textRow(o.Palette, locales.DetailVersion(), installed, loading, 60)
		if latest != "" && latest != installed {
			textRow(o.Palette, locales.DetailLatest(), latest, loading, 60)
		}
		return
	}
	textRow(o.Palette, locales.DetailLatest(), latest, loading, 60)
}

// textRow is one fact: what it is on the leading side, the answer across the rest.
// An empty answer is a dash, so every package shows the same rows; while the facts
// are still being read, the answer's own shape pulses in the space it will fill.
func textRow(p kit.Palette, label, value string, loading bool, placeholderWidth float32) {
	row(label, func() {
		if value != "" {
			ui.Text(value).Style(s.FontSize(12), s.SingleLine(true), s.Ellipsis("…")).Tooltip(value)
			return
		}
		if loading {
			kit.Skeleton(p, placeholderWidth, 10)
			return
		}
		ui.Text("-").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	})
}

// linkRow is a fact that is a place: the address itself is the control, styled as
// a link, with a tooltip carrying the whole of it.
func linkRow(p kit.Palette, label, value string, loading bool, placeholderWidth float32, open func(string)) {
	row(label, func() {
		if value == "" {
			if loading {
				kit.Skeleton(p, placeholderWidth, 10)
				return
			}
			ui.Text("-").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			return
		}
		if open == nil {
			ui.Text(value).Style(s.FontSize(12), s.SingleLine(true)).TruncateStart().Tooltip(value)
			return
		}
		// A link is a text node: its visible words are its address, which is what
		// a reader wants to see and what a screen reader reads. A path longer
		// than the row keeps its end, where the name is.
		link := kit.LinkButton(p, value, func() { open(value) })
		link.Style(s.SingleLine(true)).TruncateStart()
	})
}

// row is one fact's line: its label on the leading side and the answer across the
// rest, so a long path has room.
func row(label string, value func()) {
	ui.Row().Style(
		s.Width(s.Fill), s.MinWidth(0), s.Padding(6, 0), s.Gap(16), s.Align(s.Center),
	).Children(func() {
		ui.Text(label).Style(s.FontSize(11.5), s.TextColor(s.Palette.TextMuted), s.Width(88), s.NoShrink(true))
		ui.Box().Style(s.Grow(1), s.MinWidth(0)).Children(value)
	})
}
