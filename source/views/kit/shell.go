package kit

import (
	"time"

	"github.com/RUBisco0211/unipac/source/views/uiassets/icons"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var sidebarMotion = ui.Animation{Duration: 220 * time.Millisecond, Ease: ui.CubicBezier(0.25, 1, 0.5, 1)}

const (
	// BarMid is the line the title bar's contents centre on: the traffic
	// lights on macOS, the sidebar's and the card header's own rows.
	BarMid = 30
	// TopBar is the room a sidebar keeps above its first row, clear of the
	// traffic lights and holding the window's drag area.
	TopBar = 2 * BarMid
	// CardGap is the room around the floating card.
	CardGap = 8
	// HeaderH is the height of the card's own title bar, whose middle is
	// BarMid: the card starts CardGap down, so the header is as high as
	// what it leaves above the middle, twice.
	HeaderH = 2 * (BarMid - CardGap)
	// RowH is the height of a sidebar row.
	RowH = 34
	// SidebarMin, SidebarMax and SidebarDefault bound the sidebar's width,
	// which the user drags and a double click puts back.
	SidebarMin     = 200
	SidebarMax     = 320
	SidebarDefault = 230
	// SettingsSideW is the width of the settings window's own column.
	SettingsSideW = 212
)

// clamp constrains v to [lo, hi].
func clamp(v, lo, hi float32) float32 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// SidebarShellOptions describes the app's main window: navigation on the
// wash at the left, the page in a floating card at the right.
type SidebarShellOptions struct {
	// Wash is the background preset's ID; "" is DefaultWash.
	Wash string
	// Vibrancy tells that the window shows the system's material behind
	// the wash, whose gradient is then slightly translucent.
	Vibrancy bool
	// StateKey is the key MainWindowOptions gives the window, so that it
	// keeps its place and size between launches.
	StateKey string
	// Width, when set, is the sidebar's width: the caller keeps it, so that
	// it can save what the user dragged. Left nil, the shell makes its own
	// starting at SidebarDefault.
	Width *ui.Signal[float32]
	// SidebarHidden hides the sidebar and gives the page the whole window,
	// which is what the toggle button and Cmd+B switch. The caller keeps it
	// so that it survives the shell being remade; left nil, the sidebar
	// shows and the shell keeps a signal of its own.
	SidebarHidden *ui.Signal[bool]
	// ToggleLabel names the button that shows and hides the sidebar, for
	// assistive technology and its tip.
	ToggleLabel string
	// Sidebar makes the navigation rows under the title bar's clearance.
	Sidebar func()
	// Footer makes what sits at the bottom of the sidebar, as the Settings
	// entry does.
	Footer func()
	// Leading adds to the card's header, before the title: the history
	// arrows, an icon.
	Leading func(header ui.Element)
	// Title is the page's title, in the card's header: a function where the
	// page changes it, nil for none.
	Title func() string
	// Header adds to the card's header, after the title: a refresh button,
	// a task counter.
	Header func(header ui.Element)
	// Content makes the page, in the card under its header.
	Content func()
	// NoToasts leaves out the toast viewport, for a window whose toasts
	// show elsewhere.
	NoToasts bool
}

// MainWindowOptions returns the options the app's main window opens with: no
// title bar band, the window controls inset over the wash, the system's
// material behind it when the shell asks for vibrancy, and a view made by
// NewSidebarShell.
func MainWindowOptions(title string, width, height int, o SidebarShellOptions) mygo.WindowOptions {
	vibrancy := mygo.VibrancyNone
	if o.Vibrancy {
		vibrancy = mygo.VibrancySidebar
	}
	return mygo.WindowOptions{
		Title:                title,
		Width:                width,
		Height:               height,
		MinWidth:             720,
		MinHeight:            480,
		TitleBarStyle:        mygo.TitleBarHiddenInset,
		TrafficLightPosition: &mygo.Point{X: 18, Y: 24},
		TitleBarHeight:       TopBar,
		Vibrancy:             vibrancy,
		StateKey:             o.StateKey,
		Content:              ui.View(func() { NewSidebarShell(o) }),
	}
}

// NewSidebarShell makes the app's main window: the wash across the whole
// window, the sidebar drawn on it with a draggable edge, and the page in a
// floating card whose header drags the window.
//
// It runs once, when the window opens, and sets the window's themes on the
// way, so that MyGo's own widgets are drawn in the wash's colours too.
func NewSidebarShell(o SidebarShellOptions) {
	if o.Wash == "" {
		o.Wash = DefaultWash
	}
	if o.Width == nil {
		o.Width = ui.NewSignal[float32](SidebarDefault)
	}
	if o.SidebarHidden == nil {
		o.SidebarHidden = ui.NewSignal(false)
	}
	toggle := func() { o.SidebarHidden.Set(!o.SidebarHidden.Peek()) }
	ui.Shortcut(ui.Cmd, ui.KeyB, toggle)
	p := Use(o.Wash)

	shown := ui.AnimateTo(func() float32 {
		if o.SidebarHidden.Get() {
			return 0
		}
		return 1
	}, sidebarMotion)

	// When the window carries system Vibrancy, let the root stay clear so the
	// blurred desktop material shows through the translucent wash behind the
	// sidebar; fall back to the opaque wash otherwise.
	vibrant := bindVibrancyRoot(o.Vibrancy)
	root := ui.ZStack().Style(
		s.Width(s.Fill), s.Height(s.Fill), s.Overflow(s.Clip),
		s.Dynamic(func() s.Attr {
			if vibrant() {
				return s.Background(s.Transparent)
			}
			return s.Background(p.Card)
		}),
	)
	root.Children(func() {
		ui.Show(vibrant, func() {
			TranslucentBackdrop(o.Wash)
		}, func() {
			Backdrop(o.Wash)
		})
		ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Stretch)).Children(func() {
			ui.Show(func() bool { return shown.Get() > 0.005 }, func() {
				ui.Box().Key("sidebar-clip").Style(
					s.Width(func() s.Length { return s.Px(o.Width.Get() * shown.Get()) }),
					s.Shrink(0), s.MinHeight(0), s.Overflow(s.Clip),
					s.Opacity(func() float32 { return 0.35 + 0.65*shown.Get() }),
				).Children(func() {
					sidebar(p, o, toggle)
				})
			})
			mainCard(p, o, shown, toggle)
		})
		resizeHandle(p, o)
		if !o.NoToasts {
			ToastViewport(p)
		}
	})
}

// sidebar makes the window's left column: the room the traffic lights need
// with the toggle that hides it at the far end, the navigation, and what sits
// at its bottom.
func sidebar(p Palette, o SidebarShellOptions, toggle func()) {
	ui.Column().Key("sidebar").Style(
		s.Width(o.Width), s.Shrink(0), s.MinHeight(0),
		s.Padding(0, 0, 12, 0), s.Background(p.Sidebar),
	).Children(func() {
		// The traffic lights keep the leading side; the toggle sits at the
		// trailing one, out of their way. The row still drags the window
		// from anywhere the button does not take the press.
		ui.Row().Key("traffic").Style(
			s.Height(TopBar), s.Shrink(0), s.Padding(0, 10, 0, 8),
			s.Align(s.Center), s.Justify(s.End),
		).DragWindow().Children(func() {
			kitToggle(p, o.ToggleLabel, toggle)
		})
		if o.Sidebar != nil {
			ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
				o.Sidebar()
			})
		} else {
			ui.Spacer()
		}
		if o.Footer != nil {
			o.Footer()
		}
	})
}

// kitToggle makes the icon button both places that show and hide the sidebar
// draw, so that the two read as one control.
func kitToggle(p Palette, label string, onClick func()) {
	IconButton(IconButtonOptions{
		Palette: p,
		Icon:    icons.PanelLeft(),
		Label:   label,
		Variant: IconButtonPlain,
		OnClick: onClick,
	})
}

// mainCard makes the page's floating card: a draggable header on the line of
// the window controls, and the page under it. With the sidebar hidden the card
// takes its gap on the left too, and the header carries the button that brings
// the sidebar back.
func mainCard(p Palette, o SidebarShellOptions, shown *ui.Animated, toggle func()) {
	ui.Column().Key("main").Style(
		s.Grow(1), s.MinWidth(0), s.MinHeight(0),
		s.PaddingTop(CardGap), s.PaddingRight(CardGap), s.PaddingBottom(CardGap),
		s.PaddingLeft(func() float32 {
			return CardGap * (1 - shown.Get())
		}),
	).Children(func() {
		card := ui.Column().Key("card").Style(
			s.Grow(1), s.MinWidth(0), s.MinHeight(0),
			s.Radius(14), s.Overflow(s.Clip),
			s.Background(p.Card), s.BorderWidth(1), s.BorderColor(p.CardBorder),
			s.Shadow(p.CardShadow, p.CardShadow2),
		)
		card.Children(func() {
			tb := ui.Current().TitleBar()
			header := ui.Row().Key("header").Style(
				s.Height(HeaderH), s.Shrink(0), s.Align(s.Center), s.Gap(8),
				s.PaddingTop(0), s.PaddingRight(16), s.PaddingBottom(0),
				s.PaddingLeft(func() float32 {
					hidden := 1 - shown.Get()
					if hidden > 0.005 {
						if left := tb.Get().Left; left > 0 {
							if target := left + 10 - CardGap; target > 16 {
								return 16 + (target-16)*hidden
							}
						}
					}
					return 16
				}),
			).DragWindow()
			header.Children(func() {
				// The card's leading edge is the window's when the sidebar is
				// hidden, so the way back sits there, before the page's own
				// leading controls.
				ui.Show(func() bool { return o.SidebarHidden.Get() }, func() { kitToggle(p, o.ToggleLabel, toggle) })
				if o.Leading != nil {
					o.Leading(header)
				}
				if o.Title != nil {
					ui.Text(o.Title).Style(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(p.Text), s.SingleLine(true))
				}
				ui.Spacer()
				if o.Header != nil {
					o.Header(header)
				}
			})
			Divider(p)
			ui.Box().Key("page").Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0)).Children(func() {
				if o.Content != nil {
					o.Content()
				}
			})
		})
	})
}

// resizeHandle is the hairline at the sidebar's right edge that the user
// drags to widen or narrow it, and double clicks to put back. It is four DIPs
// wide, centred on the seam, and goes with the sidebar it resizes.
func resizeHandle(p Palette, o SidebarShellOptions) {
	ui.Show(func() bool { return !o.SidebarHidden.Get() }, func() {
		// Keep the drag state inside the mounted handle so hiding the sidebar
		// mid-drag discards any in-flight origin.
		var dragging bool
		var startX, startW float32
		handle := ui.Box().Key("sidebar-resize").Style(
			s.Position(s.Absolute), s.Width(4), s.Shrink(0),
			s.Top(TopBar), s.Bottom(CardGap),
			s.Left(func() s.Length { return s.Px(o.Width.Get() - 2) }),
			s.Cursor(s.CursorResizeColumn),
		)
		handle.OnPointer(func(ev ui.PointerEvent) {
			switch ev.Kind {
			case ui.PointerPress:
				if ev.Button != 0 {
					return
				}
				if ev.Clicks >= 2 {
					dragging = false
					o.Width.Set(SidebarDefault)
					return
				}
				dragging = true
				startX = ev.Window.X
				startW = o.Width.Peek()
			case ui.PointerMove:
				if dragging {
					o.Width.Set(clamp(startW+ev.Window.X-startX, SidebarMin, SidebarMax))
				}
			case ui.PointerRelease, ui.PointerCancel:
				dragging = false
			}
		})
	})
}

// bindVibrancyRoot clears the MyGo root element's default background while the
// window is actually showing system vibrancy, and returns a reactive reader
// reporting whether vibrancy is active.
func bindVibrancyRoot(enabled bool) func() bool {
	if !enabled {
		return func() bool { return false }
	}
	c := ui.Current()
	if c == nil {
		return func() bool { return false }
	}
	v := c.Vibrancy()
	c.Root().Style(s.Dynamic(func() s.Attr {
		if v.Get() {
			return s.Background(s.Transparent)
		}
		return s.Attr{}
	}))
	return v.Get
}

// WindowShellOptions describes a window with no sidebar, as the settings
// window is: its own header, and the view under it, both on the wash.
type WindowShellOptions struct {
	// Wash is the background preset's ID; "" is DefaultWash.
	Wash string
	// Vibrancy tells that the window shows the system's material behind
	// the wash.
	Vibrancy bool
	// StateKey is the key mygo.WindowOptions.StateKey is given, so that the
	// window keeps its place and size between launches.
	StateKey string
	// Leading adds to the left of the header, before the title: a back
	// button, a category's icon.
	Leading func(header ui.Element)
	// Title is the window's title, in its header: a function where it
	// changes, nil for none.
	Title func() string
	// Header adds to the header, at its trailing edge.
	Header func(header ui.Element)
	// Content makes the window's view, under the header.
	Content func()
	// AtTop draws the view from the window's top edge, with no header band
	// of the shell's own: the view keeps the room the window controls need
	// and drags the window itself, as the settings surface does.
	AtTop bool
	// NoToasts leaves out the toast viewport.
	NoToasts bool
}

// SettingsWindowOptions returns the options the settings window opens with:
// the shell of a standalone window, opened beside the main one at 760×600 and
// no smaller than 560×440, with its place kept under the shell's StateKey.
func SettingsWindowOptions(title string, o WindowShellOptions) mygo.WindowOptions {
	vibrancy := mygo.VibrancyNone
	if o.Vibrancy {
		vibrancy = mygo.VibrancySidebar
	}
	return mygo.WindowOptions{
		Title:                title,
		Width:                760,
		Height:               600,
		MinWidth:             560,
		MinHeight:            440,
		TitleBarStyle:        mygo.TitleBarHiddenInset,
		TrafficLightPosition: &mygo.Point{X: 18, Y: 24},
		TitleBarHeight:       TopBar,
		Vibrancy:             vibrancy,
		StateKey:             o.StateKey,
		Content:              ui.View(func() { NewWindowShell(o) }),
	}
}

// NewWindowShell makes a standalone window: the wash across it, a draggable
// header on the line of the window controls, and the view under it. It sets
// the window's themes as NewSidebarShell does.
func NewWindowShell(o WindowShellOptions) {
	if o.Wash == "" {
		o.Wash = DefaultWash
	}
	p := Use(o.Wash)
	vibrant := bindVibrancyRoot(o.Vibrancy)
	ui.ZStack().Style(
		s.Width(s.Fill), s.Height(s.Fill), s.Overflow(s.Clip),
		s.Dynamic(func() s.Attr {
			if vibrant() {
				return s.Background(s.Transparent)
			}
			return s.Background(p.Card)
		}),
	).Children(func() {
		ui.Show(vibrant, func() {
			TranslucentBackdrop(o.Wash)
		}, func() {
			Backdrop(o.Wash)
		})
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			content := func() {
				if o.Content != nil {
					o.Content()
				}
			}
			if o.AtTop {
				ui.Box().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0)).Children(content)
				return
			}
			header := ui.Row().Style(
				s.Height(HeaderH+CardGap), s.Shrink(0), s.Align(s.Center),
				s.Padding(0, 16), s.Gap(10),
			).DragWindow()
			header.Children(func() {
				if o.Leading != nil {
					o.Leading(header)
				}
				if o.Title != nil {
					ui.Text(o.Title).Style(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(p.Text), s.SingleLine(true))
				}
				ui.Spacer()
				if o.Header != nil {
					o.Header(header)
				}
			})
			ui.Box().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0)).Children(content)
		})
		if !o.NoToasts {
			ToastViewport(p)
		}
	})
}

// Sidebar lays out navigation rows: the room they keep from the window's
// edges, and the gap between them.
func Sidebar(fn func()) ui.Element {
	return ui.Column().Style(s.Width(s.Fill), s.Padding(0, 10, 8, 10), s.Gap(2)).Children(fn)
}

// SidebarSectionOptions describes a titled group of navigation rows, with an
// optional control at its trailing edge as the group of managers has to
// detect them again.
type SidebarSectionOptions struct {
	Palette  Palette
	Title    string
	Action   func() // makes the header's trailing control; nil for none
	Contents func()
}

// SidebarSection makes a group of navigation rows under a small title.
func SidebarSection(o SidebarSectionOptions) {
	p := o.Palette.resolved()
	ui.Column().Style(s.Gap(2), s.Padding(0, 0, 4, 0)).Children(func() {
		if o.Title != "" || o.Action != nil {
			h := ui.Row().Style(s.Height(24), s.Shrink(0), s.Align(s.Center), s.Padding(0, 8), s.Gap(6))
			h.Children(func() {
				if o.Title != "" {
					ui.Text(o.Title).Style(
						s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(p.TextFaint),
						s.LetterSpacing(0.3), s.SingleLine(true), s.Shrink(1),
					)
				}
				ui.Spacer()
				if o.Action != nil {
					o.Action()
				}
			})
		}
		if o.Contents != nil {
			o.Contents()
		}
	})
}

// SidebarItemOptions describes one navigation row.
type SidebarItemOptions struct {
	Palette Palette
	Key     any
	Icon    *ui.SVG
	// Image is artwork in its own colors, shown in place of the icon for a
	// row that is a brand's, as the package managers' rows are.
	Image ui.ImageSource
	Label string
	// Active tells whether this row is the one shown, which draws it as a
	// raised pill. Nil draws it as never chosen.
	Active func() bool
	// Badge makes what trails the label, after the room left between them:
	// a count, a dot.
	Badge   func()
	OnClick func()
}

// SidebarItem makes one navigation row, as a pill that lifts when chosen.
func SidebarItem(o SidebarItemOptions) ui.Element {
	p := o.Palette.resolved()
	var row ui.Element
	if o.OnClick != nil {
		row = ui.ButtonBase().Label(o.Label).OnClick(o.OnClick)
	} else {
		row = ui.Row()
	}
	row.Style(
		s.Height(RowH), s.Padding(0, 8), s.Gap(8), s.Radius(8), s.Shrink(0),
		s.Align(s.Center), s.Justify(s.Start), s.Cursor(s.CursorDefault),
		ui.Animate(&ui.Transition{Colors: true, Shadow: true, Animation: ui.Snappy}),
	)
	if o.Key != nil {
		row.Key(o.Key)
	}
	if o.Active != nil {
		// Chosen or not, the row's face, edge and the colour of its text
		// follow the page's, and a row not chosen takes the hover's tint
		// in place of its own face.
		row.Style(s.Dynamic(func() s.Attr {
			if o.Active() {
				return s.Of(
					Pill(p),
					s.BorderWidth(1), s.BorderColor(p.RowSelBorder),
					s.Shadow(p.RaiseShadow, p.RaiseLift, p.RaiseInner),
					s.TextColor(p.Text),
				)
			}
			return s.Of(
				s.Background(s.Transparent),
				s.BorderWidth(1), s.BorderColor(s.Transparent),
				s.Hover(s.Background(p.RowHover)),
				s.TextColor(p.TextMuted),
			)
		}))
	} else {
		row.Style(s.TextColor(p.TextMuted), s.Hover(s.Background(p.RowHover)))
	}
	row.Children(func() {
		if o.Image != nil {
			logo := o.Image
			ui.Image(func() ui.ImageSource { return logo }).Fit(ui.Contain).Style(
				s.Size(16), s.Radius(3), s.Shrink(0),
			)
		}
		if o.Icon != nil {
			ic := ui.Icon(o.Icon).Style(s.Size(15), s.Shrink(0))
			if o.Active != nil {
				// The chosen page's icon takes the accent, as macOS's
				// sidebars tint theirs.
				ic.Style(s.TextColor(func() s.Color {
					if o.Active() {
						return p.Accent
					}
					return p.TextMuted
				}))
			}
		}
		ui.Text(o.Label).Style(s.FontSize(13), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0), s.Shrink(1))
		if o.Badge != nil {
			ui.Spacer()
			o.Badge()
		}
	})
	return row
}
