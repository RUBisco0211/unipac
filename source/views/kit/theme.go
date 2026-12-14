// Package kit is UniPac's own component library: the window shells, sidebars,
// controls, dialogs, tables and settings surface the app draws, in Kero's
// style — a wash of gradients behind a floating card — built directly on MyGo
// 1.0's retained, signal-driven `ui` and its `style` attributes.
//
// A component here is a plain function that makes elements once; state lives
// in signals the caller owns, and everything that changes is a binding the
// element follows. Nothing polls, and nothing reads a signal in a component's
// body: what moves is given to an attribute as a function, a signal or a
// memo, or made inside Show, For, Dynamic or an effect.
//
// The colours come from a Wash: one of five gradient backgrounds, each with a
// tone that an OKLCH-derived Palette and a pair of `ui.Theme`s are built from
// (theme.go). Every window's view gets its palette with Use, once, and passes
// it to the components it makes.
package kit

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// DefaultWash is the wash a window opens with when its settings name none: the
// brand's amber, the one the app is known by.
const DefaultWash = "amber"

// tone is what a wash's palette is derived from: the hue and the chroma of
// its cards, rows and text, the chroma of its accent, and the accent's own
// hue.
type tone struct {
	hue    float32 // the hue the cards, rows and text are tinted with
	tint   float32 // how much chroma they take: a little at most, 0.02 here
	vivid  float32 // the accent's chroma, 0.11 to 0.13
	accent float32 // the accent's hue, which need not match the wash's
}

// Wash is a background preset: the gradient the window is painted with, in
// each appearance, and what its palette is toned from.
type Wash struct {
	ID    string
	Light [3]s.Color // the gradient's stops, top to bottom, in the light appearance
	Dark  [3]s.Color // its stops in the dark one
	tone  tone
}

// washes are the five backgrounds, in the order the settings show them. Each is
// restrained on purpose: a soft gradient, a low tint, and an accent whose chroma
// stays near 0.12, so that neither appearance reads as pastel or neon.
var washes = []Wash{
	{
		ID:    "amber",
		Light: [3]s.Color{s.Oklch(0.980, 0.008, 75), s.Oklch(0.962, 0.022, 55), s.Oklch(0.974, 0.014, 88)},
		Dark:  [3]s.Color{s.Oklch(0.246, 0.012, 70), s.Oklch(0.214, 0.018, 52), s.Oklch(0.232, 0.010, 85)},
		tone:  tone{hue: 62, tint: 0.020, vivid: 0.130, accent: 52},
	},
	{
		ID:    "mist",
		Light: [3]s.Color{s.Oklch(0.975, 0.008, 240), s.Oklch(0.958, 0.012, 252), s.Oklch(0.968, 0.010, 222)},
		Dark:  [3]s.Color{s.Oklch(0.242, 0.012, 240), s.Oklch(0.212, 0.016, 252), s.Oklch(0.228, 0.010, 222)},
		tone:  tone{hue: 244, tint: 0.014, vivid: 0.112, accent: 245},
	},
	{
		ID:    "sand",
		Light: [3]s.Color{s.Oklch(0.976, 0.010, 88), s.Oklch(0.958, 0.020, 72), s.Oklch(0.968, 0.014, 100)},
		Dark:  [3]s.Color{s.Oklch(0.244, 0.010, 88), s.Oklch(0.212, 0.014, 72), s.Oklch(0.228, 0.009, 100)},
		tone:  tone{hue: 82, tint: 0.018, vivid: 0.105, accent: 66},
	},
	{
		ID:    "slate",
		Light: [3]s.Color{s.Oklch(0.974, 0.006, 264), s.Oklch(0.956, 0.010, 276), s.Oklch(0.966, 0.008, 250)},
		Dark:  [3]s.Color{s.Oklch(0.242, 0.008, 264), s.Oklch(0.212, 0.011, 276), s.Oklch(0.228, 0.007, 250)},
		tone:  tone{hue: 264, tint: 0.012, vivid: 0.098, accent: 268},
	},
	{
		ID:    "paper",
		Light: [3]s.Color{s.Oklch(0.992, 0.002, 250), s.Oklch(0.972, 0.003, 250), s.Oklch(0.984, 0.002, 250)},
		Dark:  [3]s.Color{s.Oklch(0.232, 0.002, 250), s.Oklch(0.202, 0.003, 250), s.Oklch(0.220, 0.002, 250)},
		tone:  tone{hue: 250, tint: 0.004, vivid: 0.110, accent: 250},
	},
}

// Washes returns the backgrounds, in the order the settings show them.
func Washes() []Wash {
	out := make([]Wash, len(washes))
	copy(out, washes)
	return out
}

// WashIDs returns the IDs of the backgrounds, for a settings list or a check
// of a saved choice.
func WashIDs() []string {
	out := make([]string, len(washes))
	for i, w := range washes {
		out[i] = w.ID
	}
	return out
}

// WashByID returns the wash with the given ID, and the default for one this
// build does not have, so that a saved choice from another version still
// opens a window in a wash of this one.
func WashByID(id string) Wash {
	for _, w := range washes {
		if w.ID == id {
			return w
		}
	}
	return washes[0]
}

// pair builds one colour that paints in the light appearance and another
// that paints in the dark one, as every token of a palette does. Both take
// the alpha each side needs before they are paired: a colour's Alpha after
// LightDark does nothing, as the pair keeps what it was made with.
func pair(light, dark s.Color) s.Color { return s.LightDark(light, dark) }

// Palette is the set of colours and shadows a window's components are drawn
// with, derived from its wash. Each is a LightDark pair where the two
// appearances differ, so that a style follows the theme with no binding.
//
// The tokens are made for the wash in use: a program tells apart 224 such
// pairs, so build a palette for the washes a window shows, not for all five.
type Palette struct {
	Accent        s.Color // the accent: primary buttons, chosen rows, the focus ring
	AccentHover   s.Color
	AccentPressed s.Color
	AccentText    s.Color // text and icons on the accent
	AccentGlow    s.Color // the accent's soft ring around a focused field

	Card        s.Color // the face of a floating card
	CardBorder  s.Color
	CardShadow  s.BoxShadow // the card's soft shadow
	CardShadow2 s.BoxShadow // and the hairline one that grounds it
	FloatShadow s.BoxShadow // a popover's or a dialog's shadow

	Sidebar       s.Color // a sidebar's fill: none, it is drawn on the wash
	RowHover      s.Color
	RowStripe     s.Color // alternating table row tint (zebra striping)
	RowSelTop     s.Color // a chosen row's raised pill: the gradient's top stop
	RowSelBottom  s.Color // and the one at its foot, which shades it like a bevel
	RowSelBorder  s.Color
	RowShadow     s.BoxShadow // the small shadow under a button or a field
	TableSelected s.Color     // a chosen table/list row's soft accent fill
	TableRaised   s.Color     // a chosen table row's raised face, as a sidebar pill

	Tint         s.Color // a pop-up trigger's soft disc & hover fill
	TintHover    s.Color
	Control      s.Color // a field's or an outline button's face
	ControlHover s.Color
	Divider      s.Color
	Chip         s.Color // the soft panel a settings group sits on
	Text         s.Color
	TextMuted    s.Color
	TextFaint    s.Color
	Success      s.Color
	Warning      s.Color
	Danger       s.Color
	SuccessBg    s.Color // a success badge's translucent fill
	WarningBg    s.Color
	DangerBg     s.Color
	Overlay      s.Color // a dialog's backdrop, under its blur
	Popover      s.Color

	// A raised surface sits on the wash — the pill of a chosen row, a
	// filled button — and takes the light its top edge catches, the shade
	// at its foot, the highlight inside that edge, and the two shadows
	// that lift it. The sheen is translucent, painted over the face, so a
	// hover or a pressed state still changes the colour beneath it.
	SheenTop    s.Color
	SheenBottom s.Color
	RaiseInner  s.BoxShadow // the 1px highlight inside its top edge
	RaiseShadow s.BoxShadow // the shadow that grounds it
	RaiseLift   s.BoxShadow // and the softer one that floats it
}

// PaletteFor derives the palette of a wash.
func PaletteFor(wash string) Palette {
	w := WashByID(wash)
	t := w.tone
	// A pair's sides are made with the alpha they show at: Alpha after
	// LightDark would change nothing.
	mk := func(l, d s.Color, la, da float32) s.Color { return pair(l.Alpha(la), d.Alpha(da)) }
	return Palette{
		Accent:        pair(s.Oklch(0.600, t.vivid, t.accent), s.Oklch(0.720, t.vivid, t.accent)),
		AccentHover:   pair(s.Oklch(0.650, t.vivid, t.accent), s.Oklch(0.760, t.vivid, t.accent)),
		AccentPressed: pair(s.Oklch(0.550, t.vivid, t.accent), s.Oklch(0.670, t.vivid, t.accent)),
		AccentText:    pair(s.Oklch(0.990, 0.010, t.accent), s.Oklch(0.170, 0.020, t.accent)),
		AccentGlow:    mk(s.Oklch(0.600, t.vivid, t.accent), s.Oklch(0.720, t.vivid, t.accent), 0.35, 0.40),

		Card:        mk(s.RGB(255, 255, 255), s.Hex("#232328"), 0.98, 0.95),
		CardBorder:  mk(s.RGB(0, 0, 0), s.RGB(255, 255, 255), 0.06, 0.08),
		CardShadow:  s.BoxShadow{Y: 1, Blur: 4, Color: mk(s.RGB(0, 0, 0), s.RGB(0, 0, 0), 0.03, 0.16)},
		CardShadow2: s.BoxShadow{Y: 0, Blur: 1, Color: mk(s.RGB(0, 0, 0), s.RGB(0, 0, 0), 0.02, 0.08)},
		FloatShadow: s.BoxShadow{Y: 4, Blur: 14, Color: mk(s.RGB(0, 0, 0), s.RGB(0, 0, 0), 0.08, 0.32)},

		Sidebar:   s.Transparent,
		RowHover:  mk(s.RGB(0, 0, 0), s.RGB(255, 255, 255), 0.045, 0.07),
		RowStripe: mk(s.RGB(0, 0, 0), s.RGB(255, 255, 255), 0.024, 0.032),
		// The chosen row is a ceramic pill: a face lit at its top and
		// shaded at its foot, a crisp edge, a highlight inside that edge
		// and two shadows, one grounding it and one lifting it.
		RowSelTop:    mk(s.Oklch(1.000, t.tint*0.20, t.hue), s.Oklch(1.000, 0.000, t.hue), 0.98, 0.14),
		RowSelBottom: mk(s.Oklch(0.966, t.tint*0.30, t.hue), s.Oklch(1.000, 0.000, t.hue), 0.97, 0.08),
		RowSelBorder: mk(s.RGB(0, 0, 0), s.RGB(255, 255, 255), 0.07, 0.12),
		SheenTop:     mk(s.RGB(255, 255, 255), s.RGB(255, 255, 255), 0.40, 0.10),
		SheenBottom:  mk(s.RGB(0, 0, 0), s.RGB(0, 0, 0), 0.05, 0.12),
		RaiseInner: s.BoxShadow{Y: 1, Blur: 0, Inset: true,
			Color: mk(s.RGB(255, 255, 255), s.RGB(255, 255, 255), 0.90, 0.14)},
		RaiseShadow: s.BoxShadow{Y: 1, Blur: 2,
			Color: mk(s.Oklch(0.200, 0.020, t.hue), s.Oklch(0.050, 0.020, t.hue), 0.06, 0.28)},
		RaiseLift: s.BoxShadow{Y: 3, Blur: 8, Spread: -1,
			Color: mk(s.Oklch(0.200, 0.020, t.hue), s.Oklch(0.050, 0.020, t.hue), 0.07, 0.22)},
		RowShadow:     s.BoxShadow{Y: 1, Blur: 2, Color: mk(s.Oklch(0.2, 0.02, t.hue), s.Oklch(0.05, 0.02, t.hue), 0.12, 0.40)},
		TableSelected: mk(s.Oklch(0.600, t.vivid, t.accent), s.Oklch(0.720, t.vivid, t.accent), 0.12, 0.22),
		TableRaised:   mk(s.Oklch(0.958, t.tint*0.50, t.hue), s.Oklch(1.000, 0.000, t.hue), 0.98, 0.12),
		Tint:          mk(s.RGB(0, 0, 0), s.RGB(255, 255, 255), 0.06, 0.09),
		TintHover:     mk(s.RGB(0, 0, 0), s.RGB(255, 255, 255), 0.10, 0.14),
		Control:       mk(s.Oklch(1.000, t.tint*0.20, t.hue), s.Oklch(1.000, 0.000, t.hue), 0.88, 0.07),
		ControlHover:  mk(s.Oklch(1.000, t.tint*0.20, t.hue), s.Oklch(1.000, 0.000, t.hue), 0.98, 0.12),
		Divider:       mk(s.Oklch(0.300, 0.020, t.hue), s.Oklch(1.000, 0.000, t.hue), 0.08, 0.09),
		Chip:          mk(s.Oklch(0.300, 0.020, t.hue), s.Oklch(1.000, 0.000, t.hue), 0.05, 0.06),
		Text:          pair(s.Oklch(0.250, t.tint*0.90, t.hue), s.Oklch(0.950, t.tint*0.40, t.hue)),
		TextMuted:     pair(s.Oklch(0.520, t.tint*0.70, t.hue), s.Oklch(0.700, t.tint*0.50, t.hue)),
		TextFaint:     pair(s.Oklch(0.680, t.tint*0.50, t.hue), s.Oklch(0.530, t.tint*0.40, t.hue)),
		Success:       pair(s.Oklch(0.540, 0.140, 150), s.Oklch(0.740, 0.140, 150)),
		Warning:       pair(s.Oklch(0.620, 0.130, 72), s.Oklch(0.800, 0.130, 78)),
		Danger:        pair(s.Oklch(0.550, 0.180, 25), s.Oklch(0.680, 0.170, 25)),
		SuccessBg:     mk(s.Oklch(0.540, 0.140, 150), s.Oklch(0.740, 0.140, 150), 0.14, 0.18),
		WarningBg:     mk(s.Oklch(0.620, 0.130, 72), s.Oklch(0.800, 0.130, 78), 0.16, 0.18),
		DangerBg:      mk(s.Oklch(0.550, 0.180, 25), s.Oklch(0.680, 0.170, 25), 0.12, 0.20),
		Overlay:       mk(s.Oklch(0.180, 0.010, t.hue), s.Oklch(0.040, 0.010, t.hue), 0.34, 0.56),
		Popover:       mk(s.RGB(255, 255, 255), s.Hex("#26262b"), 0.99, 0.98),
	}
}

// Use applies a wash's themes to the window being built and returns its
// palette: the first thing a window's view does, before it makes any
// component. Both appearances are set, so the window follows the system as
// it changes.
func Use(wash string) Palette {
	p := PaletteFor(wash)
	if c := ui.Current(); c != nil {
		c.SetThemes(themeFrom(p, false), themeFrom(p, true))
	}
	return p
}

// ThemesFor returns the light and dark themes of a wash, both made from one
// palette so that the window uses a wash's pairs once.
func ThemesFor(wash string) (light, dark *ui.Theme) {
	p := PaletteFor(wash)
	return themeFrom(p, false), themeFrom(p, true)
}

// ThemeFor returns the theme of a wash in one appearance, for a window that
// does not follow the system.
func ThemeFor(wash string, dark bool) *ui.Theme {
	return themeFrom(PaletteFor(wash), dark)
}

// themeFrom turns a palette into the theme MyGo's own widgets are drawn
// with, so that a native checkbox or text field sits in the same face as the
// kit's controls.
func themeFrom(p Palette, dark bool) *ui.Theme {
	t := ui.LightTheme()
	if dark {
		t = ui.DarkTheme()
	}
	t.Dark = dark
	t.Background = p.Card
	t.Surface = p.Control
	t.SurfaceHover = p.ControlHover
	t.SurfacePressed = p.ControlHover
	t.Border = p.CardBorder
	t.Text = p.Text
	t.TextMuted = p.TextMuted
	t.Accent = p.Accent
	t.AccentHover = p.AccentHover
	t.AccentPressed = p.AccentPressed
	t.AccentText = p.AccentText
	t.Danger = p.Danger
	t.Warning = p.Warning
	t.Success = p.Success
	t.Selection = p.TableSelected
	t.Focus = p.Accent
	t.Inverse = p.Popover
	t.InverseText = p.Text
	t.Radius = 9
	t.Spacing = 4
	return t
}

// Backdrop paints a wash across the parent being filled, as a shell calls it
// before the window's content: the gradient itself, and a soft glow at the
// top right corner over it.
func Backdrop(wash string) { backdrop(wash, 1, 1) }

// TranslucentBackdrop is Backdrop for a window with Vibrancy, where the
// system's blurred material shows through the wash behind the sidebar while
// the floating card keeps its opaque face.
func TranslucentBackdrop(wash string) { backdrop(wash, 0.62, 0.55) }

// backdrop lays the two gradient layers into the current parent, which must
// stack its children: they fill it, the glow over the wash.
func backdrop(wash string, lightAlpha, darkAlpha float32) {
	w := WashByID(wash)
	t := w.tone
	stops := make([]ui.GradientStop, 0, len(w.Light))
	for i := range w.Light {
		stops = append(stops, ui.GradientStop{
			Color: pair(w.Light[i].Alpha(lightAlpha), w.Dark[i].Alpha(darkAlpha)),
			At:    float32(i) / float32(len(w.Light)-1),
		})
	}
	ui.Box().Key("wash").Style(
		s.Position(s.Absolute), s.Insets(0),
		s.Width(s.Fill), s.Height(s.Fill),
		ui.GradientFill(ui.LinearGradient{Stops: stops, Angle: 160, Oklab: true}),
	)
	// The glow: the top right corner lifted, fading into the wash by the
	// middle of the window. It is a pair of its own, made here as the wash
	// is painted.
	glow := pair(
		s.Oklch(0.999, t.tint*0.30, t.hue).Alpha(0.55*lightAlpha),
		s.Oklch(0.700, t.vivid*0.60, t.accent).Alpha(0.16*darkAlpha),
	)
	ui.Box().Key("glow").Style(
		s.Position(s.Absolute), s.Insets(0),
		s.Width(s.Fill), s.Height(s.Fill),
		ui.GradientFill(ui.LinearGradient{
			Stops: []ui.GradientStop{{Color: glow, At: 0}, {Color: s.Transparent, At: 0.62}},
			Angle: 225,
			Oklab: true,
		}),
	)
}

// Pill is the face of a chosen row: the ceramic pill's own gradient, lit at its
// top edge and shaded toward its foot, rather than one flat colour. It takes the
// place of a background, and the row keeps its radius, edge and shadows.
func Pill(p Palette) s.Attr {
	p = p.resolved()
	return ui.GradientFill(ui.LinearGradient{
		Stops: []ui.GradientStop{
			{Color: p.RowSelTop, At: 0},
			{Color: p.RowSelBottom, At: 1},
		},
		Angle: 180,
		Oklab: true,
	})
}

// Sheen paints the light a raised control's top edge catches, the shade at its
// foot, and the 1px highlight inside that edge, over the face the caller set as
// the element's background. A gradient replaces the background it is given
// rather than lying over it, so this is a child of its own, filling the control
// inside its radius and letting the pointer through to it. A hover or a pressed
// state changes the face beneath, and the sheen stays the same.
func Sheen(p Palette, radius float32) ui.Element {
	p = p.resolved()
	return ui.Box().Style(
		s.Position(s.Absolute), s.Insets(0), s.Radius(radius),
		ui.GradientFill(ui.LinearGradient{
			Stops: []ui.GradientStop{
				{Color: p.SheenTop, At: 0},
				{Color: p.SheenBottom, At: 1},
			},
			Angle: 180,
			Oklab: true,
		}),
		s.Shadow(p.RaiseInner),
	).PassThrough(true)
}

// resolved returns the palette a component draws with: the one given, or the
// default wash's for a zero Palette, as a component made in a test may leave
// it out.
func (p Palette) resolved() Palette {
	if p.Text.IsSet() {
		return p
	}
	return PaletteFor(DefaultWash)
}
