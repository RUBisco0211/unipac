package kit

import (
	"strings"

	"github.com/RUBisco0211/unipac/source/views/uiassets/icons"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// SettingsRow is one line of a settings group: what it sets, what that means,
// and the control that sets it.
type SettingsRow struct {
	Label       string
	Description string
	// Keywords are the words the search finds this row by besides its
	// label and description.
	Keywords []string
	// Control makes the row's control, at its trailing edge. With Stacked,
	// it goes under the label instead, across the row.
	Control func()
	// Stacked puts the control under the label, for one that needs the
	// whole width: a list, a code field, a preview.
	Stacked bool
	// MinHeight is the least height of the row, which 0 leaves to its
	// content.
	MinHeight float32
}

// SettingsGroup is a titled panel of rows.
type SettingsGroup struct {
	Title string
	// Footer is a note under the panel, smaller than a row.
	Footer string
	Rows   []SettingsRow
}

// SettingsCategory is one page of the settings window: its name in the
// sidebar, and the groups of rows it shows.
type SettingsCategory struct {
	ID    string
	Label string
	Icon  *ui.SVG
	// Image is artwork in its own colors, shown in place of the icon: a
	// package manager's brand mark, which is a picture rather than a glyph
	// the wash tints.
	Image ui.ImageSource
	// Badge, when set, renders a compact trailing indicator in the sidebar row.
	Badge func()
	// Hero, when set, renders an optional centered banner (such as a large
	// brand or app icon) above the category's groups when not filtering by search.
	Hero     func()
	Keywords []string
	Groups   []SettingsGroup
}

// SettingsSection is a titled group of categories in the sidebar, with an
// optional trailing control — as the group of package managers has, to detect
// them again.
type SettingsSection struct {
	Title      string
	Action     func()
	Categories []SettingsCategory
}

// SettingsOptions describes a settings surface.
type SettingsOptions struct {
	Palette  Palette
	Key      any
	Sections []SettingsSection
	// Active names the category shown. Give it its starting value: the
	// first category's ID when it is nil.
	Active *ui.Signal[string]
	// Query, when set, holds the search text so it survives a rebuild of
	// the surface (e.g. when switching background wash or reloading managers).
	Query *ui.Signal[string]
	// SearchPlaceholder and SearchLabel are the search field's placeholder
	// and its name for assistive technology.
	SearchPlaceholder string
	SearchLabel       string
	// EmptyText says that nothing matched the search; nothing shows when it
	// is empty.
	EmptyText string
	// Header adds to the card's header, at its trailing edge: the active
	// category's own actions.
	Header func(header ui.Element)
	// Footer makes what sits at the bottom of the sidebar.
	Footer func()
	// Top is the room above the search, clear of the traffic lights; 0 is
	// TopBar.
	Top float32
}

// Settings makes the settings surface: a transparent column on the wash with
// a search field and the categories, and the chosen category's groups in a
// floating card. Cmd+F focuses the search, which filters both the categories
// and the rows shown.
func Settings(o SettingsOptions) {
	p := o.Palette.resolved()
	if o.Top == 0 {
		o.Top = TopBar
	}
	query := o.Query
	if query == nil {
		query = ui.NewSignal("")
	}
	active := o.Active
	if active == nil {
		active = ui.NewSignal(firstCategoryID(o.Sections))
	}
	nav := ui.NewMemoFunc(func() []navEntry { return navEntries(o.Sections, query.Get()) }, nil)
	shown := ui.NewMemoFunc(func() []shownCat { return shownCategories(o.Sections, active.Get(), query.Get()) }, nil)

	root := ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Stretch))
	if o.Key != nil {
		root.Key(o.Key)
	}
	root.Children(func() {
		sidebar := ui.Column().Style(
			s.Width(SettingsSideW), s.Shrink(0), s.MinHeight(0),
			s.Padding(o.Top, 0, 12, 0), s.Gap(10),
		).DragWindow()
		sidebar.Children(func() {
			var in *ui.TextInputElement
			ui.Box().Style(s.Shrink(0), s.Padding(0, 10)).Children(func() {
				in = TextField(TextFieldOptions{
					Palette:     p,
					Key:         "settings-search",
					Value:       query,
					Placeholder: o.SearchPlaceholder,
					Label:       o.SearchLabel,
					Icon:        icons.Search(),
				})
				// Escape clears what was typed, keeping the pointer where it
				// was typing.
				in.OnKey(func(ev ui.KeyEvent) bool {
					if ev.Key == ui.KeyEscape && ev.Mods == 0 && query.Peek() != "" {
						query.Set("")
						return true
					}
					return false
				})
			})
			ui.Shortcut(ui.Cmd, ui.KeyF, func() { in.Focus() })
			ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(2), s.Padding(0, 10, 8, 10)).Children(func() {
					ui.For(nav, func(e navEntry) string { return e.Key }, func(e navEntry) {
						if e.Cat == nil {
							settingsSectionHeader(p, e.Title, e.Action, e.First)
							return
						}
						cat := e.Cat
						SidebarItem(SidebarItemOptions{
							Palette: p,
							Key:     cat.ID,
							Icon:    cat.Icon,
							Image:   cat.Image,
							Label:   cat.Label,
							Badge:   cat.Badge,
							Active: func() bool {
								cats := shown.Get()
								return len(cats) > 0 && cats[0].Cat.ID == cat.ID
							},
							OnClick: func() { active.Set(cat.ID) },
						})
					})
					ui.Show(func() bool { return len(nav.Get()) == 0 }, func() {
						if o.EmptyText != "" {
							ui.Text(o.EmptyText).Style(
								s.FontSize(12), s.TextColor(p.TextFaint), s.Padding(6, 8),
							)
						}
					})
				})
			})
			if o.Footer != nil {
				ui.Box().Style(s.Shrink(0), s.Padding(0, 10)).Children(o.Footer)
			}
		})

		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Padding(CardGap, CardGap, CardGap, 0)).Children(func() {
			card := ui.Column().Style(
				s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Overflow(s.Clip),
				s.Radius(14), s.Background(p.Card),
				s.BorderWidth(1), s.BorderColor(p.CardBorder),
				s.Shadow(p.CardShadow, p.CardShadow2),
			)
			card.Children(func() {
				header := ui.Row().Style(
					s.Height(HeaderH), s.Shrink(0), s.Align(s.Center),
					s.Padding(0, 20), s.Gap(8),
				).DragWindow()
				header.Children(func() {
					ui.Text(ui.NewMemo(func() string {
						if cats := shown.Get(); len(cats) > 0 {
							return cats[0].Cat.Label
						}
						return ""
					})).Style(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(p.Text), s.SingleLine(true))
					ui.Spacer()
					if o.Header != nil {
						o.Header(header)
					}
				})
				Divider(p)
				ui.ScrollView().Style(s.Grow(1), s.MinHeight(0)).Children(func() {
					ui.Column().Style(s.Width(s.Fill), s.Gap(18), s.Padding(16, 20, 28, 20)).Children(func() {
						ui.For(shown, func(c shownCat) string { return c.Key }, func(c shownCat) {
							if c.Cat.Hero != nil {
								c.Cat.Hero()
							}
							for _, g := range c.Cat.Groups {
								settingsGroup(p, g)
							}
						})
					})
				})
			})
		})
	})
}

// navEntry is one line of the settings sidebar: a section's title, or a
// category.
type navEntry struct {
	Key    string
	Title  string
	Action func()
	Cat    *SettingsCategory
	First  bool
}

// shownCat is the category the card shows, keyed so that the card is
// made anew when the search changes which of its rows show.
type shownCat struct {
	Key string
	Cat SettingsCategory
}

// navEntries lists the sidebar's lines: the sections and categories the
// search leaves.
func navEntries(sections []SettingsSection, query string) []navEntry {
	q := strings.ToLower(strings.TrimSpace(query))
	var out []navEntry
	for _, sec := range sections {
		var cats []*SettingsCategory
		for i := range sec.Categories {
			cat := &sec.Categories[i]
			if q == "" || categoryMatches(*cat, q) {
				cats = append(cats, cat)
			}
		}
		if len(cats) == 0 {
			continue
		}
		if sec.Title != "" {
			out = append(out, navEntry{Key: "section:" + sec.Title, Title: sec.Title, Action: sec.Action, First: len(out) == 0})
		}
		for _, cat := range cats {
			out = append(out, navEntry{Key: "category:" + cat.ID, Cat: cat})
		}
	}
	return out
}

// shownCategory picks the category the card shows: the chosen one while the
// search leaves it, else the first the search leaves, with its rows filtered.
func shownCategories(sections []SettingsSection, active, query string) []shownCat {
	q := strings.ToLower(strings.TrimSpace(query))
	var first *SettingsCategory
	for _, sec := range sections {
		for i := range sec.Categories {
			cat := sec.Categories[i]
			if q != "" && !categoryMatches(cat, q) {
				continue
			}
			filtered := filterCategory(cat, q)
			if q != "" {
				filtered.Hero = nil
			}
			if first == nil {
				first = &filtered
			}
			if cat.ID == active {
				return []shownCat{{Key: cat.ID + "\x00" + q, Cat: filtered}}
			}
		}
	}
	if first == nil {
		return nil
	}
	return []shownCat{{Key: first.ID + "\x00" + q, Cat: *first}}
}

// firstCategoryID is the ID of the first category, which a settings surface
// shows until the user chooses another.
func firstCategoryID(sections []SettingsSection) string {
	for _, sec := range sections {
		for _, cat := range sec.Categories {
			return cat.ID
		}
	}
	return ""
}

// categoryMatches tells whether the search finds anything in a category.
func categoryMatches(cat SettingsCategory, q string) bool {
	if containsWord(cat.Label, q) || containsAny(cat.Keywords, q) {
		return true
	}
	for _, g := range cat.Groups {
		if containsWord(g.Title, q) {
			return true
		}
		for _, r := range g.Rows {
			if rowMatches(r, q) {
				return true
			}
		}
	}
	return false
}

// filterCategory returns the category with only the groups and rows the
// search finds; with no search it is the category itself.
func filterCategory(cat SettingsCategory, q string) SettingsCategory {
	if q == "" || containsWord(cat.Label, q) || containsAny(cat.Keywords, q) {
		return cat
	}
	out := cat
	out.Groups = nil
	for _, g := range cat.Groups {
		var rows []SettingsRow
		titleMatches := containsWord(g.Title, q)
		for _, r := range g.Rows {
			if titleMatches || rowMatches(r, q) {
				rows = append(rows, r)
			}
		}
		if len(rows) == 0 && !titleMatches {
			continue
		}
		out.Groups = append(out.Groups, SettingsGroup{Title: g.Title, Footer: g.Footer, Rows: rows})
	}
	return out
}

// rowMatches tells whether the search finds a row by its label, description or
// keywords.
func rowMatches(r SettingsRow, q string) bool {
	return containsWord(r.Label, q) || containsWord(r.Description, q) || containsAny(r.Keywords, q)
}

// containsWord reports whether s holds q, case folded.
func containsWord(s, q string) bool {
	return q == "" || strings.Contains(strings.ToLower(s), q)
}

// containsAny reports whether any of the words holds q.
func containsAny(words []string, q string) bool {
	for _, w := range words {
		if containsWord(w, q) {
			return true
		}
	}
	return false
}

// settingsSectionHeader is a group's title in the sidebar, with the control
// that acts on the group at its trailing edge.
func settingsSectionHeader(p Palette, title string, action func(), first bool) {
	top := float32(12)
	if first {
		top = 2
	}
	h := ui.Row().Style(s.Shrink(0), s.Align(s.Center), s.Padding(top, 8, 4, 8), s.Gap(6))
	h.Children(func() {
		ui.Text(title).Style(
			s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(p.TextFaint),
			s.LetterSpacing(0.3), s.SingleLine(true), s.Shrink(1), s.Ellipsis("…"),
		)
		ui.Spacer()
		if action != nil {
			action()
		}
	})
}

// settingsGroup is a titled panel of rows, as a group of the shown category.
func settingsGroup(p Palette, g SettingsGroup) {
	ui.Column().Style(s.Gap(8), s.Shrink(0)).Children(func() {
		if g.Title != "" {
			ui.Text(g.Title).Style(
				s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(p.TextMuted), s.Padding(0, 4),
			)
		}
		if len(g.Rows) > 0 {
			panel := ui.Column().Style(s.Radius(14), s.Background(p.Chip), s.Padding(4, 16), s.Shrink(0))
			panel.Children(func() {
				for i, r := range g.Rows {
					if i > 0 {
						Divider(p)
					}
					settingsRow(p, r)
				}
			})
		}
		if g.Footer != "" {
			ui.Text(g.Footer).Style(
				s.FontSize(12), s.TextColor(p.TextFaint), s.Padding(0, 4), s.LineHeight(1.4),
			)
		}
	})
}

// settingsRow is a group's row: its label and what it means at the start, and
// its control at the end, or under them when stacked.
func settingsRow(p Palette, r SettingsRow) {
	// label makes the row's text; it runs while the element that holds it
	// is the one being filled, as elements go into the parent being made.
	label := func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
			ui.Text(r.Label).Style(s.FontSize(13), s.TextColor(p.Text), s.SingleLine(true), s.Ellipsis("…"))
			if r.Description != "" {
				ui.Text(r.Description).Style(s.FontSize(12), s.TextColor(p.TextMuted), s.LineHeight(1.35))
			}
		})
	}
	if r.Stacked {
		col := ui.Column().Style(s.Padding(11, 0), s.Gap(10), s.Shrink(0))
		if r.MinHeight > 0 {
			col.Style(s.MinHeight(r.MinHeight))
		}
		col.Children(func() {
			ui.Row().Style(s.Align(s.Center)).Children(label)
			if r.Control != nil {
				ui.Row().Style(s.Align(s.Center)).Children(r.Control)
			}
		})
		return
	}
	row := ui.Row().Style(s.Padding(11, 0), s.Gap(16), s.Align(s.Center), s.Shrink(0))
	if r.MinHeight > 0 {
		row.Style(s.MinHeight(r.MinHeight))
	}
	row.Children(func() {
		ui.Row().Style(s.Grow(1), s.MinWidth(0)).Children(label)
		if r.Control != nil {
			ui.Row().Style(s.Shrink(1), s.MinWidth(0), s.Gap(8), s.Align(s.Center)).Children(r.Control)
		}
	})
}
