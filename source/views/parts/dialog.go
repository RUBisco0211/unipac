package parts

import (
	"github.com/RUBisco0211/unipac/source/views/kit"
	"github.com/egoist/mygo/ui"
)

// DialogOptions describes a dialog: the name assistive technology reads it by.
type DialogOptions struct {
	Label string
}

// Dialog shows a panel over the window while open is true: the kit's dialog,
// whose backdrop dims the page behind it and blurs it. Every dialog in the app
// goes through it, so they look alike.
func Dialog(p kit.Palette, open *ui.Signal[bool], options DialogOptions, build func(panel ui.Element)) {
	kit.Dialog(p, open, func(panel ui.Element) {
		if options.Label != "" {
			panel.Label(options.Label)
		}
		if build != nil {
			build(panel)
		}
	})
}
