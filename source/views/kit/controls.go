package kit

import (
	"fmt"
	"time"

	"github.com/RUBisco0211/unipac/source/views/uiassets/icons"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// controlMotion eases a control from one face to another as the pointer comes
// and goes: colours and shadow, no layout.
var controlMotion = ui.Animate(&ui.Transition{Colors: true, Shadow: true, Animation: ui.Snappy})

// ButtonVariant is how a button stands out: outlined on the card, filled with
// the accent or the danger colour, plain until hovered, or set like a link.
type ButtonVariant int

const (
	// ButtonOutline is a button's default: a soft face with a hairline edge.
	ButtonOutline ButtonVariant = iota
	// ButtonPrimary is the one action a page or a dialog offers.
	ButtonPrimary
	// ButtonDanger confirms something destructive, in the danger colour.
	ButtonDanger
	// ButtonGhost has no face until the pointer comes.
	ButtonGhost
	// ButtonLink reads as a link, in the accent's colour.
	ButtonLink
)

// ButtonOptions describes a button.
type ButtonOptions struct {
	Palette  Palette
	Key      any
	Label    string
	Variant  ButtonVariant
	Icon     *ui.SVG
	OnClick  func()
	Disabled *ui.Signal[bool]
	Tooltip  string
	Compact  bool
	Grow     bool
}

// Button makes a button, named for assistive technology by its label.
func Button(o ButtonOptions) ui.Element {
	p := o.Palette.resolved()
	el := ui.ButtonBase()
	if o.Key != nil {
		el.Key(o.Key)
	}
	el.Label(o.Label)
	el.Style(
		s.Align(s.Center), s.Justify(s.Center), s.Gap(6),
		s.Cursor(s.CursorDefault), s.NoShrink(true), s.NoWrap(true),
		s.FontSize(13), s.FontWeight(s.Medium),
		controlMotion,
	)
	h, pad, radius := float32(28), float32(12), float32(9)
	if o.Compact {
		h, pad, radius = 24, 9, 8
		el.Style(s.FontSize(12))
	}
	// raised is whether the variant has a face of its own, which the sheen
	// lights from above.
	raised := true
	switch o.Variant {
	case ButtonPrimary:
		el.Style(
			s.Height(h), s.Padding(0, pad), s.Radius(radius),
			s.Background(p.Accent), s.TextColor(p.AccentText),
			s.Shadow(p.RaiseShadow, p.RaiseLift),
			s.Hover(s.Background(p.AccentHover)),
			s.Pressed(s.Background(p.AccentPressed)),
		)
	case ButtonDanger:
		el.Style(
			s.Height(h), s.Padding(0, pad), s.Radius(radius),
			s.Background(p.Danger), s.TextColor(p.AccentText),
			s.Shadow(p.RaiseShadow, p.RaiseLift),
			s.Hover(s.Opacity(0.88)),
			s.Pressed(s.Opacity(0.78)),
		)
	case ButtonGhost:
		raised = false
		el.Style(
			s.Height(h), s.Padding(0, pad), s.Radius(radius),
			s.Background(s.Transparent), s.TextColor(p.Text),
			s.Hover(s.Background(p.RowHover)),
			s.Pressed(s.Opacity(0.7)),
		)
	case ButtonLink:
		raised = false
		el.Style(
			s.Padding(0), s.Radius(0), s.Justify(s.Start),
			s.Shrink(1), s.MinWidth(0),
			s.Background(s.Transparent), s.TextColor(p.Accent),
			s.Hover(s.Underline(true)),
		)
	default:
		el.Style(
			s.Height(h), s.Padding(0, pad), s.Radius(radius),
			s.Background(p.Control), s.TextColor(p.Text),
			s.BorderWidth(1), s.BorderColor(p.CardBorder),
			s.Shadow(p.RaiseShadow, p.RaiseLift),
			s.Hover(s.Background(p.ControlHover)),
			s.Pressed(s.Background(p.Control)),
		)
	}
	if o.Grow {
		el.Style(s.Grow(1))
	}
	if o.Disabled != nil {
		el.Disabled(o.Disabled)
	}
	if o.Tooltip != "" {
		el.Tooltip(o.Tooltip)
	}
	el.Children(func() {
		if raised {
			Sheen(p, radius)
		}
		if o.Icon != nil {
			ui.Icon(o.Icon).Style(s.Size(14), s.Shrink(0))
		}
		text := ui.Text(o.Label).Style(s.SingleLine(true))
		if o.Variant == ButtonLink {
			text.Style(s.Ellipsis("…"), s.MinWidth(0), s.Shrink(1))
		}
	})
	if o.OnClick != nil {
		el.OnClick(o.OnClick)
	}
	return el
}

// OutlineButton makes a button with a soft face, the default a row of actions
// uses.
func OutlineButton(p Palette, label string, onClick func()) ui.Element {
	return Button(ButtonOptions{Palette: p, Label: label, OnClick: onClick})
}

// PrimaryButton makes the button of the one action a page offers.
func PrimaryButton(p Palette, label string, onClick func()) ui.Element {
	return Button(ButtonOptions{Palette: p, Label: label, Variant: ButtonPrimary, OnClick: onClick})
}

// DangerButton makes the button that confirms something destructive.
func DangerButton(p Palette, label string, onClick func()) ui.Element {
	return Button(ButtonOptions{Palette: p, Label: label, Variant: ButtonDanger, OnClick: onClick})
}

// GhostButton makes a button with no face until the pointer comes.
func GhostButton(p Palette, label string, onClick func()) ui.Element {
	return Button(ButtonOptions{Palette: p, Label: label, Variant: ButtonGhost, OnClick: onClick})
}

// LinkButton makes a button that reads as a link.
func LinkButton(p Palette, label string, onClick func()) ui.Element {
	return Button(ButtonOptions{Palette: p, Label: label, Variant: ButtonLink, OnClick: onClick})
}

// IconButtonVariant is how much room an icon-only button takes.
type IconButtonVariant int

const (
	// IconButtonPlain is a control-sized button around its icon.
	IconButtonPlain IconButtonVariant = iota
	// IconButtonCompact is the smaller one a header or a row holds.
	IconButtonCompact
)

// IconButtonOptions describes a button that shows only an icon.
type IconButtonOptions struct {
	Palette  Palette
	Key      any
	Icon     *ui.SVG
	Label    string // what it does, for assistive technology and its tooltip
	Variant  IconButtonVariant
	OnClick  func()
	Disabled *ui.Signal[bool]
	IconSize float32 // 0 is 15 plain, 13 compact
}

// IconButton makes a button that shows only an icon, named by its label.
func IconButton(o IconButtonOptions) ui.Element {
	p := o.Palette.resolved()
	size, radius := float32(26), float32(7)
	iconSize := float32(15)
	if o.Variant == IconButtonCompact {
		size, radius, iconSize = 20, 6, 13
	}
	if o.IconSize > 0 {
		iconSize = o.IconSize
	}
	el := ui.ButtonBase()
	if o.Key != nil {
		el.Key(o.Key)
	}
	el.Label(o.Label)
	if o.Label != "" {
		el.Tooltip(o.Label)
	}
	if o.Disabled != nil {
		el.Disabled(o.Disabled)
	}
	el.Style(
		s.Size(size), s.Radius(radius), s.Shrink(0),
		s.Align(s.Center), s.Justify(s.Center),
		s.Background(s.Transparent), s.TextColor(p.TextMuted),
		s.Cursor(s.CursorDefault),
		controlMotion,
		s.Hover(s.Background(p.RowHover), s.TextColor(p.Text)),
		s.Pressed(s.Background(p.ControlHover)),
	)
	el.Children(func() {
		if o.Icon != nil {
			ui.Icon(o.Icon).Style(s.Size(iconSize), s.Shrink(0))
		}
	})
	if o.OnClick != nil {
		el.OnClick(o.OnClick)
	}
	return el
}

// activeFieldRing is the crisp accent border a field shows while it is active
// or its menu is open. Every field takes it from here, so a text field, a
// select and a dropdown button read as the same control.
func activeFieldRing(p Palette) s.Attr {
	return s.BorderColor(p.Accent)
}

// TextFieldOptions describes a one-line field.
type TextFieldOptions struct {
	Palette     Palette
	Key         any
	Value       *ui.Signal[string]
	Placeholder string
	Label       string // the field's name, for assistive technology
	Icon        *ui.SVG
	OnSubmit    func()
	OnChange    func()
	Disabled    *ui.Signal[bool]
	// Grow fills the room a field's row leaves, for a field beside others.
	Grow  bool
	Width float32
	// Bare leaves out the field's own frame, for a field that sits in one
	// the caller drew, as the settings window's search does.
	Bare bool
}

// TextField makes a one-line field in a rounded frame, whose hairline edge
// takes the accent and a soft ring while it has the focus.
func TextField(o TextFieldOptions) *ui.TextInputElement {
	p := o.Palette.resolved()
	var in *ui.TextInputElement
	frame := ui.Row()
	if o.Key != nil {
		frame.Key(o.Key)
	}
	frame.Style(
		s.Height(28), s.Padding(0, 8), s.Gap(6), s.Radius(9),
		s.Align(s.Center), s.Cursor(s.CursorText),
		s.BorderWidth(1), s.BorderColor(p.CardBorder),
		s.Background(p.Control),
		controlMotion,
		s.Hover(s.Background(p.ControlHover)),
		s.FocusWithin(
			activeFieldRing(p),
			s.Background(p.ControlHover),
		),
	)
	if o.Width > 0 {
		frame.Style(s.Width(o.Width))
	}
	if o.Grow {
		frame.Style(s.Grow(1), s.MinWidth(0))
	}
	frame.Children(func() {
		if o.Icon != nil {
			ui.Icon(o.Icon).Style(s.Size(14), s.Shrink(0), s.TextColor(p.TextFaint))
		}
		in = ui.TextInputBase(o.Value)
		in.Style(
			s.Grow(1), s.MinWidth(0), s.FontSize(13), s.TextColor(p.Text),
			s.PlaceholderColor(p.TextFaint),
		)
		in.Placeholder(o.Placeholder)
		if o.Label != "" {
			in.Label(o.Label)
		}
		if o.Disabled != nil {
			in.ReadOnly(o.Disabled)
			frame.Disabled(o.Disabled)
		}
		if o.OnSubmit != nil {
			in.OnSubmit(o.OnSubmit)
		}
		if o.OnChange != nil {
			in.OnChange(o.OnChange)
		}
	})
	return in
}

// SelectOptions describes a pop-up button choosing one value among a few.
type SelectOptions[T comparable] struct {
	Palette  Palette
	Key      any
	Value    *ui.Signal[T]
	Options  []T
	Label    func(T) string // how an option reads; nil shows it as a string
	Title    string         // the button's name, for assistive technology
	Width    float32
	Disabled *ui.Signal[bool]
	MaxRows  int // how many options show before the list scrolls; 0 is all
}

// Select makes a pop-up button: the choice beside a disc of chevrons, whose
// menu opens over it with the chosen option ticked.
func Select[T comparable](o SelectOptions[T]) ui.Element {
	p := o.Palette.resolved()
	label := o.Label
	if label == nil {
		label = func(v T) string { return fmt.Sprint(any(v)) }
	}
	open := ui.NewSignal(false)
	sel := ui.SelectBaseOpen(o.Value, open)
	trig := sel.Trigger
	if o.Key != nil {
		trig.Key(o.Key)
	}
	if o.Title != "" {
		trig.Label(o.Title)
	}
	if o.Width > 0 {
		trig.Style(s.Width(o.Width), s.Justify(s.SpaceBetween))
	} else {
		trig.Style(s.Justify(s.Center))
	}
	if o.Disabled != nil {
		trig.Disabled(o.Disabled)
	}
	trig.Style(
		s.Height(28), s.Padding(0, 8, 0, 12), s.Gap(6), s.Radius(9),
		s.Align(s.Center), s.Cursor(s.CursorDefault), s.Shrink(0), s.NoWrap(true),
		s.FontSize(13), s.FontWeight(s.Medium),
		s.TextColor(p.Text), s.BorderWidth(1), s.Shadow(p.RowShadow),
		controlMotion,
		s.Dynamic(func() s.Attr {
			if open.Get() {
				return s.Of(s.Background(p.ControlHover), activeFieldRing(p))
			}
			return s.Of(
				s.Background(p.Control), s.BorderColor(p.CardBorder),
				s.Hover(s.Background(p.ControlHover)),
				s.Pressed(s.Background(p.Tint)),
				s.FocusVisible(activeFieldRing(p)),
			)
		}),
	)
	trig.Children(func() {
		ui.Text(func() string { return label(o.Value.Get()) }).Style(
			s.FontSize(13), s.SingleLine(true), s.Ellipsis("…"),
			s.MinWidth(0), s.Shrink(1),
		)
		ui.Icon(icons.ChevronDown()).Style(s.Size(13), s.Shrink(0), s.TextColor(p.TextMuted))
	})
	sel.Popup(func(panel ui.Element) {
		panel.Style(
			s.Padding(5), s.Gap(2), s.Radius(13), s.MinWidth(150),
			s.Background(p.Popover), s.BorderWidth(1), s.BorderColor(p.CardBorder),
			s.Shadow(p.FloatShadow),
		)
		items := ui.Column().Style(s.Gap(2), s.Width(s.Fill))
		if o.MaxRows > 0 {
			items.Style(s.MaxHeight(float32(o.MaxRows)*30+4), s.Overflow(s.Scroll))
		}
		items.Children(func() {
			for _, opt := range o.Options {
				item := sel.Item(opt)
				item.Style(
					s.Width(s.Fill), s.Height(28), s.Padding(0, 10, 0, 8), s.Gap(7), s.Radius(8),
					s.Align(s.Center), s.Cursor(s.CursorDefault),
					s.TextColor(p.Text),
					s.Dynamic(func() s.Attr {
						if o.Value.Get() == opt {
							return s.Of(
								Pill(p),
								s.BorderWidth(1), s.BorderColor(p.RowSelBorder),
								s.Shadow(p.RaiseShadow, p.RaiseLift, p.RaiseInner),
								s.FontWeight(s.Medium),
							)
						}
						return s.Of(s.Background(s.Transparent), s.Hover(s.Background(p.RowHover)))
					}),
				)
				item.Children(func() {
					// The tick keeps its room whether it shows or not, so
					// that every option's label lines up.
					ui.Box().Style(s.Size(13), s.Shrink(0), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
						ui.Show(func() bool { return o.Value.Get() == opt }, func() {
							ui.Icon(icons.Check()).Style(s.Size(13), s.Shrink(0), s.TextColor(p.Accent))
						})
					})
					ui.Text(label(opt)).Style(s.FontSize(13), s.SingleLine(true), s.Ellipsis("…"))
				})
			}
		})
	}, ui.Placement{Side: ui.SideBottom, Align: s.End, Offset: 4, MatchWidth: true})
	return trig
}

// Checkbox makes a check box with a label, in the wash's colours.
func Checkbox(p Palette, on *ui.Signal[bool], label string) ui.Element {
	return ui.Checkbox(on, label).Style(s.FontSize(13), s.TextColor(p.resolved().Text))
}

// Switch makes a switch with a label, in the wash's colours: a track that fills
// with the accent as it turns on, and a knob a little wider than it is tall,
// sliding across it in 140 ms. It draws its own look because the knob is a
// stadium, which MyGo's switch, a circle, does not make.
func Switch(p Palette, on *ui.Signal[bool], label string) ui.Element {
	p = p.resolved()
	el := ui.SwitchBase(on).Label(label).FocusRing(false)
	el.Style(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8),
		s.NoShrink(true), s.Cursor(s.CursorDefault),
		s.FontSize(13), s.TextColor(p.Text),
	)
	if label == "" {
		el.Style(s.Width(switchTrackW), s.Height(switchTrackH))
	}
	el.Children(func() {
		track := ui.Box().Style(s.Width(switchTrackW), s.Height(switchTrackH), s.Shrink(0))
		at := boolToUnit(on.Peek())
		slide := &knobSlide{from: at, to: at, shown: at}
		// ring is whether the keyboard focus shows, read where it is
		// tracked: painting reads nothing.
		ring := false
		track.Draw(func(painter *ui.Painter, r ui.Rect) {
			t := painter.Theme()
			pos := slide.at(painter, 140*time.Millisecond)
			off := t.Resolve(t.Border).Mix(t.Resolve(t.Text), 0.15)
			painter.Fill(r, off.Mix(t.Resolve(t.Accent), pos), r.H/2)
			const inset = 2
			d := r.H - 2*inset
			w := d * knobStretch
			knob := ui.Rect{X: r.X + inset + pos*(r.W-2*inset-w), Y: r.Y + inset, W: w, H: d}
			radii := [4]float32{d / 2, d / 2, d / 2, d / 2}
			painter.ShadowRadii(knob, radii, 0, 1, 3, 0, s.RGBA(0, 0, 0, 0.25))
			painter.FillRadii(knob, radii, s.RGB(255, 255, 255))
			if ring {
				painter.FocusRing(r, r.H/2)
			}
		})
		ui.Effect(func() {
			slide.set(boolToUnit(on.Get()))
			ring = el.FocusVisible()
			track.Repaint()
		})
		if label != "" {
			ui.Text(label).Style(s.SingleLine(true))
		}
	})
	return el
}

// The switch's track, and how much wider than tall its knob is: a stadium, as a
// capsule the finger pushes, rather than a circle.
const (
	switchTrackW = 36
	switchTrackH = 20
	knobStretch  = 1.2
)

// boolToUnit is a switch's state as the knob's place across its track.
func boolToUnit(b bool) float32 {
	if b {
		return 1
	}
	return 0
}

// knobSlide is a knob easing from where it shows to where it goes: a value the
// draw function asks for, which asks for the frames it moves in.
type knobSlide struct {
	from, to, shown float32
	start           time.Time
	turned          bool
}

// set sets where the knob goes, from where it shows; the element painting it
// must repaint.
func (k *knobSlide) set(to float32) {
	if to == k.to {
		return
	}
	k.from, k.to, k.turned = k.shown, to, true
}

// at returns the knob's place in the frame painter paints, over d, asking for
// the next frame while it moves.
func (k *knobSlide) at(painter *ui.Painter, d time.Duration) float32 {
	if k.turned {
		// It starts moving in the first frame painted after it was set.
		k.turned, k.start = false, painter.Now()
	}
	elapsed := painter.Now().Sub(k.start)
	if k.from == k.to || elapsed >= d || painter.ReduceMotion() {
		k.from, k.shown = k.to, k.to
		return k.to
	}
	f := float32(elapsed) / float32(d)
	f = 1 - (1-f)*(1-f)*(1-f)
	painter.AnimationFrame()
	k.shown = k.from + (k.to-k.from)*f
	return k.shown
}

// BadgeKind is what a badge's colour says about it.
type BadgeKind int

const (
	BadgeNeutral BadgeKind = iota
	BadgeSuccess
	BadgeWarning
	BadgeDanger
)

// Badge makes a small pill of text: a count, a state, a manager's name.
func Badge(p Palette, kind BadgeKind, text string) ui.Element {
	return BadgeFunc(p, kind, func() string { return text })
}

// BadgeFunc is Badge for text that changes, as a count does.
func BadgeFunc(p Palette, kind BadgeKind, text func() string) ui.Element {
	p = p.resolved()
	bg, fg := p.Chip, p.TextMuted
	switch kind {
	case BadgeSuccess:
		bg, fg = p.SuccessBg, p.Success
	case BadgeWarning:
		bg, fg = p.WarningBg, p.Warning
	case BadgeDanger:
		bg, fg = p.DangerBg, p.Danger
	}
	// ui.Badge is MyGo's own; the kit's pill is a box so that its fill and
	// text colour come from the wash.
	return ui.Box().Style(
		s.Height(18), s.Padding(0, 7), s.Radius(9), s.Shrink(0),
		s.Align(s.Center), s.Justify(s.Center),
		s.Background(bg), s.TextColor(fg),
		s.FontSize(11), s.FontWeight(s.Semibold),
	).Children(func() {
		ui.Text(text).Style(s.SingleLine(true))
	})
}

// Skeleton is a placeholder bar that breathes while what it stands for
// loads.
func Skeleton(p Palette, w, h float32) ui.Element {
	p = p.resolved()
	breathe := ui.Loop(1400*time.Millisecond, ui.Bounce(ui.EaseInOut))
	return ui.Box().Style(
		s.Width(w), s.Height(h), s.Radius(h/2),
		s.Background(p.Chip),
		s.Opacity(func() float32 { return 0.45 + 0.55*breathe.Get() }),
	)
}

// PopoverOptions describes a popover: the signal that opens it, and where its
// panel goes.
type PopoverOptions struct {
	Palette   Palette
	Open      *ui.Signal[bool]
	Placement ui.Placement
}

// Popover shows a panel beside an element while a signal is true, in the
// wash's floating-panel face.
func Popover(anchor ui.Element, o PopoverOptions, fn func(panel ui.Element)) {
	p := o.Palette.resolved()
	place := o.Placement
	if place.Offset == 0 {
		place.Offset = 4
	}
	ui.Popover(anchor, o.Open, func(panel ui.Element) {
		panel.Style(
			s.Padding(6), s.Radius(13), s.MinWidth(180),
			s.Background(p.Popover), s.BorderWidth(1), s.BorderColor(p.CardBorder),
			s.Shadow(p.FloatShadow),
		)
		fn(panel)
	}, place)
}

// DropdownButtonOptions describes a toolbar dropdown trigger button (such as a
// filter menu trigger).
type DropdownButtonOptions struct {
	Palette Palette
	Label   func() string
	Title   string
	Open    *ui.Signal[bool]
	Width   float32
}

// DropdownButton makes a toolbar trigger button with a trailing chevron and
// open-state highlight, unified across all pages.
func DropdownButton(o DropdownButtonOptions) ui.Element {
	p := o.Palette.resolved()
	el := ui.ButtonBase()
	if o.Label != nil {
		el.Label(o.Label)
	}
	if o.Title != "" {
		el.Tooltip(o.Title)
	}
	el.Style(
		s.Height(28), s.Padding(0, 8, 0, 12), s.Radius(9), s.Gap(6),
		s.Align(s.Center), s.NoShrink(true), s.NoWrap(true),
		s.Cursor(s.CursorDefault), s.FontSize(13), s.FontWeight(s.Medium),
		s.TextColor(p.Text), s.BorderWidth(1), s.Shadow(p.RowShadow),
		controlMotion,
	)
	if o.Width > 0 {
		el.Style(s.Width(o.Width), s.Justify(s.SpaceBetween))
	} else {
		el.Style(s.Justify(s.Center))
	}
	if o.Open != nil {
		el.Style(s.Dynamic(func() s.Attr {
			if o.Open.Get() {
				return s.Of(s.Background(p.ControlHover), activeFieldRing(p))
			}
			return s.Of(
				s.Background(p.Control), s.BorderColor(p.CardBorder),
				s.Hover(s.Background(p.ControlHover)),
				s.Pressed(s.Background(p.Tint)),
				s.FocusVisible(activeFieldRing(p)),
			)
		}))
		el.OnClick(func() { o.Open.Set(!o.Open.Peek()) })
	} else {
		el.Style(
			s.Background(p.Control), s.BorderColor(p.CardBorder),
			s.Hover(s.Background(p.ControlHover)),
			s.Pressed(s.Background(p.Tint)),
		)
	}
	el.Children(func() {
		if o.Label != nil {
			ui.Text(o.Label).Style(s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0), s.Shrink(1))
		}
		ui.Icon(icons.ChevronDown()).Style(s.Size(13), s.Shrink(0), s.TextColor(p.TextMuted))
	})
	return el
}

// PopoverHeader draws a small section heading with a hairline divider inside a
// popover menu.
func PopoverHeader(p Palette, title string) {
	p = p.resolved()
	ui.Text(title).Style(
		s.Padding(4, 8, 6, 8), s.FontSize(11), s.FontWeight(s.Semibold),
		s.TextColor(p.TextMuted), s.LetterSpacing(0.2),
	)
	Divider(p)
	ui.Box().Style(s.Height(4), s.Shrink(0))
}

// PopoverCheckRow wraps a Checkbox in a full-width hoverable menu row inside a
// popover, returning the checkbox element for chaining OnChange.
func PopoverCheckRow(p Palette, on *ui.Signal[bool], label string) ui.Element {
	p = p.resolved()
	var cb ui.Element
	ui.Row().Style(
		s.Width(s.Fill), s.Height(28), s.Padding(0, 8), s.Radius(8),
		s.Align(s.Center), s.Hover(s.Background(p.RowHover)),
	).Children(func() {
		cb = Checkbox(p, on, label)
		cb.Style(s.Grow(1), s.MinWidth(0))
	})
	return cb
}

// Tooltip gives an element a tip that shows as the pointer rests on it.
func Tooltip(anchor ui.Element, text string) ui.Element {
	return anchor.Tooltip(text)
}

// Icon shows an SVG at a size, in the colour of the text around it.
func Icon(svg *ui.SVG, size float32) ui.Element {
	return ui.Icon(svg).Style(s.Size(size), s.Shrink(0))
}

// Divider is the hairline that separates rows of a group.
func Divider(p Palette) ui.Element {
	return ui.Box().Style(s.Height(1), s.Shrink(0), s.Background(p.resolved().Divider))
}
