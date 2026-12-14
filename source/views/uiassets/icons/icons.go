// Package icons holds the icons UniPac's interface draws, sourced from
// github.com/eduardolat/gomponents-lucide and pre-parsed into immutable *ui.SVG
// values before any view mounts.
package icons

import (
	"bytes"

	lucide "github.com/eduardolat/gomponents-lucide"
	"github.com/egoist/mygo/ui"
	"maragu.dev/gomponents"
)

func parse(fn func(...gomponents.Node) gomponents.Node) *ui.SVG {
	var buf bytes.Buffer
	if err := fn().Render(&buf); err != nil {
		panic(err)
	}
	return ui.MustParseSVG(buf.Bytes())
}

// Each icon is parsed once at package initialization so view builders only
// return cached, immutable *ui.SVG values without parsing on mount.
var (
	ban                 = parse(lucide.Ban)
	bell                = parse(lucide.Bell)
	check               = parse(lucide.Check)
	chevronDown         = parse(lucide.ChevronDown)
	chevronLeft         = parse(lucide.ChevronLeft)
	chevronRight        = parse(lucide.ChevronRight)
	chevronUp           = parse(lucide.ChevronUp)
	chevronsUpDown      = parse(lucide.ChevronsUpDown)
	circleArrowUp       = parse(lucide.CircleArrowUp)
	circleFadingArrowUp = parse(lucide.CircleFadingArrowUp)
	clock               = parse(lucide.Clock)
	copyIcon            = parse(lucide.Copy)
	download            = parse(lucide.Download)
	gitBranch           = parse(lucide.GitBranch)
	info                = parse(lucide.Info)
	listTodo            = parse(lucide.ListTodo)
	loader              = parse(lucide.Loader)
	packageIcon         = parse(lucide.Package)
	panelLeft           = parse(lucide.PanelLeft)
	refreshCw           = parse(lucide.RefreshCw)
	search              = parse(lucide.Search)
	settings            = parse(lucide.Settings)
	tag                 = parse(lucide.Tag)
	trash               = parse(lucide.Trash)
	x                   = parse(lucide.X)
)

// Ban is the "not available" icon: a circle struck through.
func Ban() *ui.SVG { return ban }

// Bell is the notifications icon.
func Bell() *ui.SVG { return bell }

// Check is the chosen-mark icon: a single tick.
func Check() *ui.SVG { return check }

// ChevronDown points down, as an expanding section's arrow does.
func ChevronDown() *ui.SVG { return chevronDown }

// ChevronUp points up.
func ChevronUp() *ui.SVG { return chevronUp }

// ChevronLeft points back, as the window's own back button does.
func ChevronLeft() *ui.SVG { return chevronLeft }

// ChevronRight points forward, as the window's own forward button does.
func ChevronRight() *ui.SVG { return chevronRight }

// ChevronsUpDown is the pair of chevrons a pop-up button shows in its disc.
func ChevronsUpDown() *ui.SVG { return chevronsUpDown }

// CircleArrowUp is an upgrade icon.
func CircleArrowUp() *ui.SVG { return circleArrowUp }

// CircleFadingArrowUp is an upgrade icon for a package whose newer version
// is still only partly published.
func CircleFadingArrowUp() *ui.SVG { return circleFadingArrowUp }

// Clock is the time icon.
func Clock() *ui.SVG { return clock }

// Copy is the copy-to-clipboard icon.
func Copy() *ui.SVG { return copyIcon }

// Download is the download icon.
func Download() *ui.SVG { return download }

// GitBranch is the version-control icon.
func GitBranch() *ui.SVG { return gitBranch }

// Info is the information icon: an "i" in a circle.
func Info() *ui.SVG { return info }

// ListTodo is the tasks icon: a list with a ticked box.
func ListTodo() *ui.SVG { return listTodo }

// Loader is the turning-dashes icon that marks work in progress.
func Loader() *ui.SVG { return loader }

// Package is the boxed-cube icon of the packages page.
func Package() *ui.SVG { return packageIcon }

// PanelLeft is the sidebar's own icon: a panel with its left column marked,
// which is what the button that shows and hides it shows.
func PanelLeft() *ui.SVG { return panelLeft }

// RefreshCw is the reload icon: two arrows around a circle.
func RefreshCw() *ui.SVG { return refreshCw }

// Search is the magnifier icon.
func Search() *ui.SVG { return search }

// Settings is the gear icon.
func Settings() *ui.SVG { return settings }

// Tag is the release-tag icon.
func Tag() *ui.SVG { return tag }

// Trash is the delete icon.
func Trash() *ui.SVG { return trash }

// X closes, clears or cancels.
func X() *ui.SVG { return x }
