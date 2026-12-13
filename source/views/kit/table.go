package kit

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// TableOptions describes a table inside a card: MyGo's virtualized table,
// with the wash's hover and rounded rows.
type TableOptions[T any, K comparable] struct {
	Palette   Palette
	Columns   []ui.TableColumn
	Cell      func(item T, col int)
	RowHeight float32 // 0 measures each row
	Label     string  // the table's name, for assistive technology
	// Round rounds the chosen and hovered rows' corners, as a table inside
	// a card does. A table that fills a card to its edges leaves them
	// square.
	Round bool
	// Selected is the fill of the chosen row, in place of the wash's soft
	// accent tint: a raised face, as a sidebar's pill, for a table whose
	// rows are tall enough to read as pills.
	Selected s.Color
}

// Table makes a table of items in columns: only the rows in view are made,
// the user resizes and sorts them by their headers, and a chosen row takes
// the wash's face.
func Table[T any, K comparable, V ui.ListValue[T]](items V, key func(T) K, o TableOptions[T, K]) *ui.TableElement[T, K] {
	p := o.Palette.resolved()
	tb := ui.Table(items, key, o.Columns, o.Cell)
	tb.Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0))
	if o.Label != "" {
		tb.Label(o.Label)
	}
	if o.RowHeight > 0 {
		tb.RowHeight(o.RowHeight)
	}
	if o.Round {
		tb.RoundRows()
	}
	chosen := o.Selected
	if !chosen.IsSet() {
		chosen = p.TableSelected
	}
	tb.Rows.SelectionColor(chosen).SelectionTextColor(p.Text).KeepAccent()
	// The radius goes with RoundRows: a rounded row that keeps square corners
	// shows its hover and selection as a rectangle inside the round edges.
	tb.Rows.RowStyle(s.Of(s.Radius(9), s.Hover(s.Background(p.RowHover))))
	return tb
}

// ListOptions describes a vertical list inside a card.
type ListOptions[T any, K comparable] struct {
	Palette   Palette
	RowHeight float32 // 0 measures each row
	Label     string
}

// List makes a vertical list whose rows are made only as they come into
// view, with the wash's hover.
func List[T any, K comparable, V ui.ListValue[T]](items V, key func(T) K, row func(item T, r ui.ListRow), o ListOptions[T, K]) *ui.ListElement[T, K] {
	p := o.Palette.resolved()
	l := ui.List(items, key, row)
	l.Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0))
	if o.Label != "" {
		l.Label(o.Label)
	}
	if o.RowHeight > 0 {
		l.RowHeight(o.RowHeight)
	}
	l.SelectionColor(p.TableSelected).SelectionTextColor(p.Text).KeepAccent()
	l.RowStyle(s.Of(s.Radius(9), s.Hover(s.Background(p.RowHover))))
	return l
}
