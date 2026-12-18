package kit

import (
	"time"

	"github.com/RUBisco0211/unipac/source/views/uiassets/icons"
	"github.com/egoist/mygo/plugins/glass"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var dialogMotion = ui.Animation{Duration: 180 * time.Millisecond, Ease: ui.EaseOut}

// blurredScrim paints a backdrop blur and then a translucent darkening scrim
// over it. MyGo skips an element's Background when a Material is set, so both
// layers live in one Material.
type blurredScrim struct {
	blur  glass.Blur
	color s.Color
}

func (m blurredScrim) PaintMaterial(p *ui.Painter, box ui.Rect, radii [4]float32) {
	m.blur.PaintMaterial(p, box, radii)
	p.Fill(box, m.color, radii[0])
}

// Dialog shows a panel over the window while open is true, centred on a
// backdrop of the wash's overlay with what is behind it blurred: a card that
// fades and lifts in, and goes the same way. What fn makes goes into the
// panel.
//
// A press on the backdrop or Escape sets open to false; the caller may set it
// back to keep the dialog open, as for MyGo's own Dialog.
func Dialog(p Palette, open *ui.Signal[bool], fn func(panel ui.Element)) {
	p = p.resolved()
	ui.DialogBase(open, func(backdrop, panel ui.Element) {
		backdrop.Material(blurredScrim{blur: glass.Blur{Radius: 8}, color: p.Overlay})
		panel.Style(
			s.MinWidth(320), s.MaxWidth(560), s.Padding(20), s.Gap(14),
			s.Background(p.Card), s.BorderWidth(1), s.BorderColor(p.CardBorder),
			s.Radius(16), s.Shadow(p.FloatShadow),
			ui.Animate(&ui.Transition{Opacity: true, Pose: true, Animation: dialogMotion}),
			s.Enter(s.Opacity(0), s.Y(8)),
			s.Exit(s.Opacity(0), s.Y(8)),
		)
		fn(panel)
	})
}

// DialogTitle is the heading of a dialog's panel.
func DialogTitle(p Palette, text string) ui.Element {
	return ui.Text(text).Style(s.FontSize(15), s.FontWeight(s.Semibold), s.TextColor(p.resolved().Text))
}

// DialogActions is the row a dialog's buttons sit in, at the panel's trailing
// edge.
func DialogActions(fn func()) ui.Element {
	return ui.Row().Style(s.Gap(8), s.Justify(s.End), s.Padding(4, 0, 0, 0)).Children(fn)
}

// ToastViewport shows the window's toasts at the bottom right corner, as
// cards of the wash.
func ToastViewport(p Palette) {
	p = p.resolved()
	ui.ToastViewportBase(func(v ui.Element) {
		v.Style(
			s.Position(s.Absolute), s.Right(16), s.Bottom(16), s.Gap(8),
			s.Align(s.End), s.MaxWidth(380),
		)
	}, func(t ui.ToastParts) {
		t.Root.Style(
			s.MinWidth(220), s.MaxWidth(360), s.Padding(10, 12), s.Gap(6),
			s.Radius(12), s.Shrink(0),
			s.Background(p.Card), s.BorderWidth(1), s.BorderColor(p.CardBorder),
			s.Shadow(p.CardShadow, p.CardShadow2),
		)
		actionButton := func() {
			b := t.ActionButton()
			b.Style(
				s.Height(24), s.Padding(0, 10), s.Radius(6), s.Shrink(0),
				s.Align(s.Center), s.Justify(s.Center),
				s.Background(p.Control), s.BorderWidth(1), s.BorderColor(p.CardBorder),
				s.TextColor(p.Text), s.FontSize(12), s.FontWeight(s.Medium),
				s.Hover(s.Background(p.ControlHover)),
			)
			b.Children(func() { ui.Text(t.Action).Style(s.SingleLine(true)) })
		}
		ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Center), s.Shrink(0)).Children(func() {
			ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.Icon(toastIcon(t.Type)).Style(s.Size(15), s.Shrink(0), s.TextColor(toastTint(p, t.Type)))
				ui.Text(t.Title).Style(
					s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(p.Text),
					s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0), s.Shrink(1),
				)
			})
			if t.Action != "" && t.Description == "" {
				actionButton()
			}
		})
		if t.Description != "" {
			ui.Text(t.Description).Style(
				s.FontSize(12), s.TextColor(p.TextMuted), s.MaxLines(3),
				s.Padding(0, 0, 0, 23),
			)
			if t.Action != "" {
				ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Padding(2, 0, 0, 0)).Children(actionButton)
			}
		}
	})
}

// toastIcon is the icon a toast of a kind shows.
func toastIcon(kind string) *ui.SVG {
	switch kind {
	case "success":
		return icons.Check()
	case "error":
		return icons.Ban()
	case "warning":
		return icons.Info()
	default:
		return icons.Info()
	}
}

// toastTint is the icon's colour for a toast of a kind.
func toastTint(p Palette, kind string) s.Color {
	switch kind {
	case "success":
		return p.Success
	case "error":
		return p.Danger
	case "warning":
		return p.Warning
	default:
		return p.TextMuted
	}
}

// ToastInfo says that something happened, in a toast at the window's corner.
func ToastInfo(c *ui.Context, message string) {
	toast(c, message, "info")
}

// ToastSuccess says that what the user asked for is done.
func ToastSuccess(c *ui.Context, message string) {
	toast(c, message, "success")
}

// ToastError says that something failed, in the danger colour.
func ToastError(c *ui.Context, message string) {
	toast(c, message, "error")
}

// toast adds a toast of a kind, doing nothing without a window's context.
func toast(c *ui.Context, message, kind string) {
	if c == nil {
		return
	}
	c.AddToast(ui.Toast{Title: message, Type: kind})
}
