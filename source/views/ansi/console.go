// Package ansi renders terminal output as styled spans: SGR colors, weights
// and decorations are kept, cursor moves and other escapes are dropped.
package ansi

import (
	"strconv"
	"strings"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The 16 standard terminal colors, as editors such as One Dark and One Light
// draw them. Using a pair of palettes rather than the theme's semantic colors
// keeps what a tool meant (a red error, a green success) distinct from what
// UniPac itself uses those colors for.
var (
	ansiDark = [16]s.Color{
		s.Hex("#5C6370"), s.Hex("#E06C75"), s.Hex("#98C379"), s.Hex("#E5C07B"),
		s.Hex("#61AFEF"), s.Hex("#C678DD"), s.Hex("#56B6C2"), s.Hex("#ABB2BF"),
		s.Hex("#7F848E"), s.Hex("#FF7B86"), s.Hex("#B5E890"), s.Hex("#FFD68A"),
		s.Hex("#7CC4FF"), s.Hex("#E29AF0"), s.Hex("#6FD6E0"), s.Hex("#FFFFFF"),
	}
	ansiLight = [16]s.Color{
		s.Hex("#383A42"), s.Hex("#E45649"), s.Hex("#50A14F"), s.Hex("#C18401"),
		s.Hex("#4078F2"), s.Hex("#A626A4"), s.Hex("#0184BC"), s.Hex("#696C77"),
		s.Hex("#4F525E"), s.Hex("#E45649"), s.Hex("#50A14F"), s.Hex("#C18401"),
		s.Hex("#4078F2"), s.Hex("#A626A4"), s.Hex("#0184BC"), s.Hex("#1F2328"),
	}
)

// ansiStyle is the terminal state one line's SGR sequences have set.
type ansiStyle struct {
	fg    s.Color
	fgSet bool
	// fgIndex is the standard color's index, or -1 for an extended color and
	// for the terminal's default. Bold brightens a standard foreground.
	fgIndex   int
	bg        s.Color
	bgSet     bool
	bold      bool
	dim       bool
	italic    bool
	underline bool
	strike    bool
	reverse   bool
}

// Plain returns one line of terminal output without its escape sequences: what
// copying the console writes, since SGR codes pasted into a document are noise.
func Plain(line string) string {
	if !strings.ContainsRune(line, 0x1b) {
		return line
	}
	var text strings.Builder
	for i := 0; i < len(line); {
		if line[i] != 0x1b {
			text.WriteByte(line[i])
			i++
			continue
		}
		next, _, _ := ansiEscape(line, i)
		i = next
	}
	return text.String()
}

// Spans turns one line of terminal output into styled spans for ui.Spans.
// Escape sequences that only move the cursor or clear the screen are dropped;
// SGR colors, weights and decorations are kept in each run's Style.
func Spans(line string, t *ui.Theme) []ui.Span {
	if !strings.ContainsRune(line, 0x1b) {
		return []ui.Span{{Text: line}}
	}

	style := ansiStyle{fgIndex: -1}
	spans := make([]ui.Span, 0, 2)
	var text strings.Builder
	flush := func() {
		if text.Len() == 0 {
			return
		}
		spans = append(spans, style.span(text.String(), t))
		text.Reset()
	}

	for i := 0; i < len(line); {
		if line[i] != 0x1b {
			text.WriteByte(line[i])
			i++
			continue
		}
		flush()
		next, sgr, ok := ansiEscape(line, i)
		if ok {
			style = applySGR(style, sgr, t)
		}
		i = next
	}
	flush()

	if len(spans) == 0 {
		// A line that held only escapes still occupies a row.
		return []ui.Span{{Text: ""}}
	}
	return spans
}

// ansiEscape reads the escape sequence at i and returns where it ends, plus the
// parameters of an SGR sequence.
func ansiEscape(line string, i int) (next int, sgr string, ok bool) {
	if i+1 >= len(line) {
		return len(line), "", false
	}
	switch line[i+1] {
	case '[':
		j := i + 2
		for j < len(line) && !(line[j] >= 0x40 && line[j] <= 0x7e) {
			j++
		}
		if j >= len(line) {
			return len(line), "", false
		}
		if line[j] == 'm' {
			return j + 1, line[i+2 : j], true
		}
		return j + 1, "", false
	case ']':
		// An operating-system command, such as a hyperlink; ends with BEL or
		// ESC \.
		j := i + 2
		for j < len(line) {
			if line[j] == 0x07 {
				return j + 1, "", false
			}
			if line[j] == 0x1b && j+1 < len(line) && line[j+1] == '\\' {
				return j + 2, "", false
			}
			j++
		}
		return len(line), "", false
	default:
		// A two-byte escape such as ESC ( B skips its intermediate bytes and
		// one final rune; a final UTF-8 rune must be consumed whole.
		j := i + 1
		for j < len(line) && line[j] >= 0x20 && line[j] <= 0x2f {
			j++
		}
		if j < len(line) {
			_, size := utf8.DecodeRuneInString(line[j:])
			j += size
		}
		return j, "", false
	}
}

func applySGR(style ansiStyle, params string, t *ui.Theme) ansiStyle {
	palette := ansiPalette(t)
	fields := strings.Split(params, ";")
	if len(fields) == 1 && fields[0] == "" {
		fields[0] = "0"
	}
	values := make([]int, len(fields))
	for i, field := range fields {
		// Empty parameters mean 0, as a terminal reads them.
		if field == "" {
			values[i] = 0
			continue
		}
		n, err := strconv.Atoi(field)
		if err != nil {
			values[i] = 0
			continue
		}
		values[i] = n
	}

	reset := func() { style = ansiStyle{fgIndex: -1} }

	for i := 0; i < len(values); i++ {
		switch n := values[i]; {
		case n == 0:
			reset()
		case n == 1:
			style.bold = true
		case n == 2:
			style.dim = true
		case n == 3:
			style.italic = true
		case n == 4:
			style.underline = true
		case n == 7:
			style.reverse = true
		case n == 9:
			style.strike = true
		case n == 22:
			style.bold, style.dim = false, false
		case n == 23:
			style.italic = false
		case n == 24:
			style.underline = false
		case n == 27:
			style.reverse = false
		case n == 29:
			style.strike = false
		case n >= 30 && n <= 37:
			style.fg, style.fgSet, style.fgIndex = palette[n-30], true, n-30
		case n == 39:
			style.fgSet, style.fgIndex = false, -1
		case n >= 40 && n <= 47:
			style.bg, style.bgSet = palette[n-40], true
		case n == 49:
			style.bgSet = false
		case n >= 90 && n <= 97:
			style.fg, style.fgSet, style.fgIndex = palette[n-90+8], true, n-90+8
		case n >= 100 && n <= 107:
			style.bg, style.bgSet = palette[n-100+8], true
		case n == 38 || n == 48:
			color, next, ok := extendedColor(values, i, t)
			if !ok {
				continue
			}
			if n == 38 {
				style.fg, style.fgSet, style.fgIndex = color, true, -1
			} else {
				style.bg, style.bgSet = color, true
			}
			i = next
		}
	}
	return style
}

// extendedColor reads the 38/48 form: 5;n for the 256-color palette, or
// 2;r;g;b for direct color. It returns the index of the last parameter it used.
func extendedColor(values []int, at int, t *ui.Theme) (s.Color, int, bool) {
	if at+1 >= len(values) {
		return s.Color{}, at, false
	}
	switch values[at+1] {
	case 5:
		if at+2 >= len(values) {
			return s.Color{}, at, false
		}
		return ansi256(values[at+2], t), at + 2, true
	case 2:
		if at+4 >= len(values) {
			return s.Color{}, at, false
		}
		return s.RGBA(clampByte(values[at+2]), clampByte(values[at+3]), clampByte(values[at+4]), 1), at + 4, true
	default:
		return s.Color{}, at, false
	}
}

func ansiPalette(t *ui.Theme) *[16]s.Color {
	if t.Dark {
		return &ansiDark
	}
	return &ansiLight
}

func ansi256(n int, t *ui.Theme) s.Color {
	if n < 0 {
		n = 0
	}
	if n < 16 {
		return ansiPalette(t)[n]
	}
	if n < 232 {
		n -= 16
		levels := [6]uint8{0, 95, 135, 175, 215, 255}
		return s.RGB(levels[n/36], levels[(n/6)%6], levels[n%6])
	}
	if n > 255 {
		n = 255
	}
	g := uint8(8 + (n-232)*10)
	return s.RGB(g, g, g)
}

func clampByte(v int) uint8 {
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return uint8(v)
}

// span is the run of text in the look the terminal state sets, over the
// console's own text. ui.Spans takes runs of data, so the look is an attribute
// bundle rather than a RichText of elements.
func (st ansiStyle) span(text string, t *ui.Theme) ui.Span {
	return ui.Span{Text: text, Style: st.attr(t)}
}

func (st ansiStyle) attr(t *ui.Theme) s.Attr {
	fg, fgSet := st.fg, st.fgSet
	if st.bold && st.fgIndex >= 0 && st.fgIndex < 8 {
		// Terminals brighten a standard color when it is bold.
		fg, fgSet = ansiPalette(t)[st.fgIndex+8], true
	}
	var attrs []s.Attr
	var textColor s.Color
	var textColorSet bool
	if st.reverse {
		// Swap what a terminal would draw: the text color becomes the
		// background and the console's background becomes the text.
		foreground := t.Text
		if fgSet {
			foreground = fg
		}
		background := t.Background
		if st.bgSet {
			background = st.bg
		}
		textColor, textColorSet = background, true
		attrs = append(attrs, s.Background(foreground))
	} else {
		if fgSet {
			textColor, textColorSet = fg, true
		}
		if st.bgSet {
			attrs = append(attrs, s.Background(st.bg))
		}
	}
	if st.dim {
		color := t.TextMuted
		if textColorSet {
			color = textColor
		}
		textColor, textColorSet = color.Alpha(0.7), true
	}
	if textColorSet {
		attrs = append(attrs, s.TextColor(textColor))
	}
	if st.bold {
		attrs = append(attrs, s.FontWeight(s.Semibold))
	}
	if st.italic {
		attrs = append(attrs, s.Italic(true))
	}
	if st.underline {
		attrs = append(attrs, s.Underline(true))
	}
	if st.strike {
		attrs = append(attrs, s.Strikethrough(true))
	}
	return s.Of(attrs...)
}
