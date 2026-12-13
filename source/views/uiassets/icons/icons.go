// Package icons holds the icons UniPac's interface draws, as SVGs compiled
// into the binary: one cached *ui.SVG per icon, parsed the first time a view
// asks for it and shared by every element that shows it.
//
// The drawings are Lucide's (https://lucide.dev), kept in their 24×24 grid
// with a 2 DIP stroke that rounds its ends and joins, and drawn in
// currentColor so that an icon takes the color of the text beside it. Lucide
// is released under the ISC License:
//
//	Copyright (c) for portions of Lucide are held by Cole Bemis 2013-2022 as
//	part of Feather (MIT). All other copyright (c) for Lucide are held by
//	Lucide Contributors 2022.
//
//	Permission to use, copy, modify, and/or distribute this software for any
//	purpose with or without fee is hereby granted, provided that the above
//	copyright notice and this permission notice appear in all copies.
//
//	THE SOFTWARE IS PROVIDED "AS IS" AND THE AUTHOR DISCLAIMS ALL WARRANTIES
//	WITH REGARD TO THIS SOFTWARE INCLUDING ALL IMPLIED WARRANTIES OF
//	MERCHANTABILITY AND FITNESS. IN NO EVENT SHALL THE AUTHOR BE LIABLE FOR
//	ANY SPECIAL, DIRECT, INDIRECT, OR CONSEQUENTIAL DAMAGES OR ANY DAMAGES
//	WHATSOEVER RESULTING FROM LOSS OF USE, DATA OR PROFITS, WHETHER IN AN
//	ACTION OF CONTRACT, NEGLIGENCE OR OTHER TORTIOUS ACTION, ARISING OUT OF
//	OR IN CONNECTION WITH THE USE OR PERFORMANCE OF THIS SOFTWARE.
package icons

import (
	"sync"

	"github.com/egoist/mygo/ui"
)

// icon wraps a Lucide drawing in the frame every icon shares: a 24×24 grid,
// no fill, and a 2 DIP stroke in the color of the text.
func icon(body string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">` + body + `</svg>`))
}

// Each icon is parsed once, on first use, so that a build that never shows
// one does not pay for it.
var (
	ban = sync.OnceValue(func() *ui.SVG {
		return icon(`<circle cx="12" cy="12" r="10"/><path d="m4.9 4.9 14.2 14.2"/>`)
	})
	bell = sync.OnceValue(func() *ui.SVG {
		return icon(`<path d="M10.268 21a2 2 0 0 0 3.464 0"/><path d="M3.262 15.326A1 1 0 0 0 4 17h16a1 1 0 0 0 .74-1.673C19.41 13.956 18 12.499 18 8A6 6 0 0 0 6 8c0 4.499-1.411 5.956-2.738 7.326"/>`)
	})
	check = sync.OnceValue(func() *ui.SVG {
		return icon(`<path d="M20 6 9 17l-5-5"/>`)
	})
	chevronDown = sync.OnceValue(func() *ui.SVG {
		return icon(`<path d="m6 9 6 6 6-6"/>`)
	})
	chevronLeft = sync.OnceValue(func() *ui.SVG {
		return icon(`<path d="m15 18-6-6 6-6"/>`)
	})
	chevronRight = sync.OnceValue(func() *ui.SVG {
		return icon(`<path d="m9 18 6-6-6-6"/>`)
	})
	chevronUp = sync.OnceValue(func() *ui.SVG {
		return icon(`<path d="m18 15-6-6-6 6"/>`)
	})
	chevronsUpDown = sync.OnceValue(func() *ui.SVG {
		return icon(`<path d="m7 15 5 5 5-5"/><path d="m7 9 5-5 5 5"/>`)
	})
	circleArrowUp = sync.OnceValue(func() *ui.SVG {
		return icon(`<circle cx="12" cy="12" r="10"/><path d="m16 12-4-4-4 4"/><path d="M12 16V8"/>`)
	})
	circleFadingArrowUp = sync.OnceValue(func() *ui.SVG {
		return icon(`<path d="M12 2a10 10 0 0 1 7.38 16.75"/><path d="m16 12-4-4-4 4"/><path d="M12 16V8"/><path d="M2.5 8.875a10 10 0 0 0-.5 3"/><path d="M2.83 16a10 10 0 0 0 2.43 3.4"/><path d="M4.636 5.235a10 10 0 0 1 .891-.857"/><path d="M8.644 21.42a10 10 0 0 0 7.631-.38"/>`)
	})
	clock = sync.OnceValue(func() *ui.SVG {
		return icon(`<circle cx="12" cy="12" r="10"/><path d="M12 6v6l4 2"/>`)
	})
	copyIcon = sync.OnceValue(func() *ui.SVG {
		return icon(`<rect width="14" height="14" x="8" y="8" rx="2" ry="2"/><path d="M4 16c-1.1 0-2-.9-2-2V4c0-1.1.9-2 2-2h10c1.1 0 2 .9 2 2"/>`)
	})
	download = sync.OnceValue(func() *ui.SVG {
		return icon(`<path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/><polyline points="7 10 12 15 17 10"/><line x1="12" x2="12" y1="15" y2="3"/>`)
	})
	gitBranch = sync.OnceValue(func() *ui.SVG {
		return icon(`<line x1="6" x2="6" y1="3" y2="15"/><circle cx="18" cy="6" r="3"/><circle cx="6" cy="18" r="3"/><path d="M18 9a9 9 0 0 1-9 9"/>`)
	})
	info = sync.OnceValue(func() *ui.SVG {
		return icon(`<circle cx="12" cy="12" r="10"/><path d="M12 16v-4"/><path d="M12 8h.01"/>`)
	})
	listTodo = sync.OnceValue(func() *ui.SVG {
		return icon(`<rect x="3" y="5" width="6" height="6" rx="1"/><path d="m3 17 2 2 4-4"/><path d="M13 6h8"/><path d="M13 12h8"/><path d="M13 18h8"/>`)
	})
	loader = sync.OnceValue(func() *ui.SVG {
		return icon(`<path d="M12 2v4"/><path d="m16.2 7.8 2.9-2.9"/><path d="M18 12h4"/><path d="m16.2 16.2 2.9 2.9"/><path d="M12 18v4"/><path d="m4.9 19.1 2.9-2.9"/><path d="M2 12h4"/><path d="m4.9 4.9 2.9 2.9"/>`)
	})
	packageIcon = sync.OnceValue(func() *ui.SVG {
		return icon(`<path d="M11 21.73a2 2 0 0 0 2 0l7-4A2 2 0 0 0 21 16V8a2 2 0 0 0-1-1.73l-7-4a2 2 0 0 0-2 0l-7 4A2 2 0 0 0 3 8v8a2 2 0 0 0 1 1.73z"/><path d="M12 22V12"/><path d="m3.3 7 7.703 4.734a2 2 0 0 0 1.994 0L20.7 7"/><path d="m7.5 4.27 9 5.15"/>`)
	})
	refreshCw = sync.OnceValue(func() *ui.SVG {
		return icon(`<path d="M3 12a9 9 0 0 1 9-9 9.75 9.75 0 0 1 6.74 2.74L21 8"/><path d="M21 3v5h-5"/><path d="M21 12a9 9 0 0 1-9 9 9.75 9.75 0 0 1-6.74-2.74L3 16"/><path d="M8 16H3v5"/>`)
	})
	panelLeft = sync.OnceValue(func() *ui.SVG {
		return icon(`<rect width="18" height="18" x="3" y="3" rx="2"/><path d="M9 3v18"/>`)
	})
	search = sync.OnceValue(func() *ui.SVG {
		return icon(`<circle cx="11" cy="11" r="8"/><path d="m21 21-4.3-4.3"/>`)
	})
	settings = sync.OnceValue(func() *ui.SVG {
		return icon(`<path d="M12.22 2h-.44a2 2 0 0 0-2 2v.18a2 2 0 0 1-1 1.73l-.43.25a2 2 0 0 1-2 0l-.15-.08a2 2 0 0 0-2.73.73l-.22.38a2 2 0 0 0 .73 2.73l.15.1a2 2 0 0 1 1 1.72v.51a2 2 0 0 1-1 1.74l-.15.09a2 2 0 0 0-.73 2.73l.22.38a2 2 0 0 0 2.73.73l.15-.08a2 2 0 0 1 2 0l.43.25a2 2 0 0 1 1 1.73V20a2 2 0 0 0 2 2h.44a2 2 0 0 0 2-2v-.18a2 2 0 0 1 1-1.73l.43-.25a2 2 0 0 1 2 0l.15.08a2 2 0 0 0 2.73-.73l.22-.39a2 2 0 0 0-.73-2.73l-.15-.08a2 2 0 0 1-1-1.74v-.5a2 2 0 0 1 1-1.74l.15-.09a2 2 0 0 0 .73-2.73l-.22-.38a2 2 0 0 0-2.73-.73l-.15.08a2 2 0 0 1-2 0l-.43-.25a2 2 0 0 1-1-1.73V4a2 2 0 0 0-2-2z"/><circle cx="12" cy="12" r="3"/>`)
	})
	tag = sync.OnceValue(func() *ui.SVG {
		return icon(`<path d="M12.586 2.586A2 2 0 0 0 11.172 2H4a2 2 0 0 0-2 2v7.172a2 2 0 0 0 .586 1.414l8.704 8.704a2.426 2.426 0 0 0 3.42 0l6.58-6.58a2.426 2.426 0 0 0 0-3.42z"/><circle cx="7.5" cy="7.5" r="0.5" fill="currentColor"/>`)
	})
	trash = sync.OnceValue(func() *ui.SVG {
		return icon(`<path d="M3 6h18"/><path d="M19 6v14c0 1-1 2-2 2H7c-1 0-2-1-2-2V6"/><path d="M8 6V4c0-1 1-2 2-2h4c1 0 2 1 2 2v2"/>`)
	})
	x = sync.OnceValue(func() *ui.SVG {
		return icon(`<path d="M18 6 6 18"/><path d="m6 6 12 12"/>`)
	})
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
