// Package icons holds the icons UniPac's interface draws, sourced from
// github.com/eduardolat/gomponents-lucide and cached as one *ui.SVG per icon on
// first use.
package icons

import (
	"bytes"
	"sync"

	lucide "github.com/eduardolat/gomponents-lucide"
	"github.com/egoist/mygo/ui"
	"maragu.dev/gomponents"
)

func parse(node gomponents.Node) *ui.SVG {
	var buf bytes.Buffer
	if err := node.Render(&buf); err != nil {
		panic(err)
	}
	return ui.MustParseSVG(buf.Bytes())
}

func cached(fn func(...gomponents.Node) gomponents.Node) func() *ui.SVG {
	return sync.OnceValue(func() *ui.SVG {
		return parse(fn())
	})
}

// Each icon is parsed once, on first use, so that a build that never shows
// one does not pay for it.
var (
	ban                 = cached(lucide.Ban)
	bell                = cached(lucide.Bell)
	check               = cached(lucide.Check)
	chevronDown         = cached(lucide.ChevronDown)
	chevronLeft         = cached(lucide.ChevronLeft)
	chevronRight        = cached(lucide.ChevronRight)
	chevronUp           = cached(lucide.ChevronUp)
	chevronsUpDown      = cached(lucide.ChevronsUpDown)
	circleArrowUp       = cached(lucide.CircleArrowUp)
	circleFadingArrowUp = cached(lucide.CircleFadingArrowUp)
	clock               = cached(lucide.Clock)
	copyIcon            = cached(lucide.Copy)
	download            = cached(lucide.Download)
	gitBranch           = cached(lucide.GitBranch)
	info                = cached(lucide.Info)
	listTodo            = cached(lucide.ListTodo)
	loader              = cached(lucide.Loader)
	packageIcon         = cached(lucide.Package)
	panelLeft           = cached(lucide.PanelLeft)
	refreshCw           = cached(lucide.RefreshCw)
	search              = cached(lucide.Search)
	settings            = cached(lucide.Settings)
	tag                 = cached(lucide.Tag)
	trash               = cached(lucide.Trash)
	x                   = cached(lucide.X)
)

// Ban is the "not available" icon: a circle struck through.
func Ban() *ui.SVG { return ban() }

// Bell is the notifications icon.
func Bell() *ui.SVG { return bell() }

// Check is the chosen-mark icon: a single tick.
func Check() *ui.SVG { return check() }

// ChevronDown points down, as an expanding section's arrow does.
func ChevronDown() *ui.SVG { return chevronDown() }

// ChevronUp points up.
func ChevronUp() *ui.SVG { return chevronUp() }

// ChevronLeft points back, as the window's own back button does.
func ChevronLeft() *ui.SVG { return chevronLeft() }

// ChevronRight points forward, as the window's own forward button does.
func ChevronRight() *ui.SVG { return chevronRight() }

// ChevronsUpDown is the pair of chevrons a pop-up button shows in its disc.
func ChevronsUpDown() *ui.SVG { return chevronsUpDown() }

// CircleArrowUp is an upgrade icon.
func CircleArrowUp() *ui.SVG { return circleArrowUp() }

// CircleFadingArrowUp is an upgrade icon for a package whose newer version
// is still only partly published.
func CircleFadingArrowUp() *ui.SVG { return circleFadingArrowUp() }

// Clock is the time icon.
func Clock() *ui.SVG { return clock() }

// Copy is the copy-to-clipboard icon.
func Copy() *ui.SVG { return copyIcon() }

// Download is the download icon.
func Download() *ui.SVG { return download() }

// GitBranch is the version-control icon.
func GitBranch() *ui.SVG { return gitBranch() }

// Info is the information icon: an "i" in a circle.
func Info() *ui.SVG { return info() }

// ListTodo is the tasks icon: a list with a ticked box.
func ListTodo() *ui.SVG { return listTodo() }

// Loader is the turning-dashes icon that marks work in progress.
func Loader() *ui.SVG { return loader() }

// Package is the boxed-cube icon of the packages page.
func Package() *ui.SVG { return packageIcon() }

// PanelLeft is the sidebar's own icon: a panel with its left column marked,
// which is what the button that shows and hides it shows.
func PanelLeft() *ui.SVG { return panelLeft() }

// RefreshCw is the reload icon: two arrows around a circle.
func RefreshCw() *ui.SVG { return refreshCw() }

// Search is the magnifier icon.
func Search() *ui.SVG { return search() }

// Settings is the gear icon.
func Settings() *ui.SVG { return settings() }

// Tag is the release-tag icon.
func Tag() *ui.SVG { return tag() }

// Trash is the delete icon.
func Trash() *ui.SVG { return trash() }

// X closes, clears or cancels.
func X() *ui.SVG { return x() }
