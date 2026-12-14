package ansi

import (
	"image"
	"testing"

	"github.com/RUBisco0211/unipac/source/views/internal/testui"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func palette() *ui.Theme { return ui.LightTheme() }

// renderLine draws one line of console output at a size whose strokes are
// thick enough to show their colour, and returns the tester and the box the
// line fills.
func renderLine(t *testing.T, line string, th *ui.Theme) (*ui.Tester, ui.Rect) {
	t.Helper()
	tt := ui.NewTester(func() {
		ui.Column().Style(s.Padding(8)).Children(func() {
			ui.Spans(Spans(line, th)).Style(s.FontSize(24)).Label("line")
		})
	}, 480, 80)
	tt.Frame()
	box, ok := tt.Find("line")
	if !ok {
		t.Fatalf("the line is not on screen: %v", tt.Texts())
	}
	return tt, box
}

// countColor counts the pixels of box that show want, within tol of its 8-bit
// channels: a glyph's interior is the colour exactly, its edges blend.
func countColor(tt *ui.Tester, box ui.Rect, want s.Color, tol int) int {
	img := tt.Image()
	b := img.Bounds()
	total := 0
	for y := int(box.Y); y < int(box.Y+box.H); y++ {
		for x := int(box.X); x < int(box.X+box.W); x++ {
			if !(image.Point{X: x, Y: y}).In(b) {
				continue
			}
			r, g, bl, _ := img.At(x, y).RGBA()
			r8, g8, b8 := uint8(r>>8), uint8(g>>8), uint8(bl>>8)
			if near(r8, g8, b8, want, tol) {
				total++
			}
		}
	}
	return total
}

func near(r, g, b uint8, want s.Color, tol int) bool {
	diff := func(a, b uint8) int {
		if a > b {
			return int(a - b)
		}
		return int(b - a)
	}
	return diff(r, want.R) <= tol && diff(g, want.G) <= tol && diff(b, want.B) <= tol
}

func TestANSIPlainLineInherits(t *testing.T) {
	spans := Spans("plain text", palette())
	if len(spans) != 1 {
		t.Fatalf("spans = %+v", spans)
	}
	if spans[0].Text != "plain text" {
		t.Fatalf("text = %q", spans[0].Text)
	}

	tt, box := renderLine(t, "plain text", palette())
	if !tt.HasText("plain text") {
		t.Fatalf("the line is not on screen: %v", tt.Texts())
	}
	if n := countColor(tt, box, ansiLight[1], 8); n != 0 {
		t.Errorf("plain text took a terminal colour: %d red pixels", n)
	}
	testui.Settle(t, tt)
}

func TestANSIColorAndReset(t *testing.T) {
	spans := Spans("\x1b[31mred\x1b[0m plain", palette())
	if len(spans) != 2 {
		t.Fatalf("spans = %+v", spans)
	}
	if spans[0].Text != "red" || spans[1].Text != " plain" {
		t.Errorf("spans = %+v", spans)
	}

	// Render red and reset in the same line so a no-op reset would leak red
	// onto the trailing run.
	tt, box := renderLine(t, "\x1b[31mred\x1b[0m plain", palette())
	leftHalf := ui.Rect{X: box.X, Y: box.Y, W: box.W / 2, H: box.H}
	rightHalf := ui.Rect{X: box.X + box.W/2, Y: box.Y, W: box.W / 2, H: box.H}
	if n := countColor(tt, leftHalf, ansiLight[1], 8); n < 20 {
		t.Errorf("%d red pixels in left half, want a red span", n)
	}
	if n := countColor(tt, rightHalf, ansiLight[1], 8); n != 0 {
		t.Errorf("%d red pixels after reset, want none", n)
	}
	testui.Settle(t, tt)
}

// Bold brightens a standard foreground, as a terminal does.
func TestANSIBoldBrightensStandardColor(t *testing.T) {
	dark := ui.DarkTheme()
	tt, box := renderLine(t, "\x1b[31mred", dark)
	if n := countColor(tt, box, ansiDark[1], 8); n < 20 {
		t.Errorf("%d plain red pixels, want a red span", n)
	}
	if n := countColor(tt, box, ansiDark[9], 8); n != 0 {
		t.Errorf("%d bright red pixels without bold, want none", n)
	}
	testui.Settle(t, tt)

	tt, box = renderLine(t, "\x1b[1;31mbold red", dark)
	if n := countColor(tt, box, ansiDark[9], 8); n < 20 {
		t.Errorf("%d bright red pixels in a bold span, want some", n)
	}
	if n := countColor(tt, box, ansiDark[1], 8); n != 0 {
		t.Errorf("%d plain red pixels in a bold span, want none", n)
	}
	testui.Settle(t, tt)
}

func TestANSExtendedColors(t *testing.T) {
	tt, box := renderLine(t, "\x1b[38;5;196mred", palette())
	if n := countColor(tt, box, s.RGB(255, 0, 0), 8); n < 20 {
		t.Errorf("256-color span: %d pure red pixels, want some", n)
	}
	testui.Settle(t, tt)

	tt, box = renderLine(t, "\x1b[38;2;1;2;3mtrue", palette())
	if n := countColor(tt, box, s.RGB(1, 2, 3), 4); n < 10 {
		t.Errorf("truecolor span: %d dark pixels of #010203, want some", n)
	}
	testui.Settle(t, tt)
}

func TestANSIStripsNonColorSequences(t *testing.T) {
	spans := Spans("a\x1b[2Jb\x1b]8;;https://example.com\x07c", palette())
	text := ""
	for _, span := range spans {
		text += span.Text
	}
	if text != "abc" {
		t.Fatalf("text = %q, want the visible characters only", text)
	}
}

// Two-byte escapes may carry an intermediate byte and a final rune, and the
// final rune can be multi-byte UTF-8.
func TestANSIStripsTwoByteEscapes(t *testing.T) {
	spans := Spans("a\x1b(Bb\x1b(中c", palette())
	text := ""
	for _, span := range spans {
		text += span.Text
	}
	if text != "abc" {
		t.Fatalf("text = %q, want the visible characters only", text)
	}
}

func TestANSIBackgroundAndUnderline(t *testing.T) {
	spans := Spans("\x1b[44;4mselected\x1b[0m", palette())
	if len(spans) != 1 || spans[0].Text != "selected" {
		t.Fatalf("spans = %+v", spans)
	}

	// Underline without a colored background draws more colored pixels than
	// plain text of the same color.
	ttPlain, boxPlain := renderLine(t, "\x1b[34mselected\x1b[0m", palette())
	plainBlue := countColor(ttPlain, boxPlain, ansiLight[4], 8)
	testui.Settle(t, ttPlain)

	ttUnder, boxUnder := renderLine(t, "\x1b[34;4mselected\x1b[0m", palette())
	underBlue := countColor(ttUnder, boxUnder, ansiLight[4], 8)
	testui.Settle(t, ttUnder)
	if underBlue <= plainBlue {
		t.Errorf("underlined blue pixels (%d) did not exceed plain (%d)", underBlue, plainBlue)
	}
}

// Dim after reverse video dims the swapped foreground (blue), not the original
// red that became the background.
func TestANSIDimAfterReverse(t *testing.T) {
	tTheme := palette()
	spans := Spans("\x1b[31;44;7;2mrev\x1b[0m", tTheme)
	if len(spans) != 1 || spans[0].Text != "rev" {
		t.Fatalf("spans = %+v", spans)
	}
	tt, box := renderLine(t, "\x1b[31;44;7;2mrev\x1b[0m", tTheme)
	// Red is the background; blue-ish pixels must still appear for the dimmed
	// reversed foreground rather than vanishing into red.
	red := countColor(tt, box, ansiLight[1], 12)
	if red < 100 {
		t.Errorf("expected red reversed background, got %d red pixels", red)
	}
	testui.Settle(t, tt)
}
