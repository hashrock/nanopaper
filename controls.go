package main

import (
	"slices"

	"github.com/egoist/mygo/ui"
)

// What goes down on the canvas, a finger, the pencil or the mouse, is the
// controls' where they are and the canvas's elsewhere, and canvasTakes alone
// tells which. MyGo sees to it for what it presses, but not between the
// buttons of a panel, nor for the pencil's samples, which come from the whole
// of the window whatever lies there.
//
// So all that shows over the canvas is made here: a panel, a popover, a
// dialog, an alert. Their insides are covered as they are; TestControls opens
// each and presses all there is.

// overlay is what opens over the canvas.
type overlay struct {
	open *ui.Signal[bool]
	// modal: while it is open the canvas takes nothing. Off a popover it
	// does: a press there closes it and draws.
	modal bool
}

// canvasTakes reports whether what goes down at (x, y), in the window's
// DIPs, is the canvas's.
func (a *app) canvasTakes(x, y float32) bool {
	return !slices.ContainsFunc(a.overlays, func(o *overlay) bool { return o.modal && o.open.Peek() }) &&
		!slices.ContainsFunc(a.floats, func(f ui.Element) bool { return f.Bounds().Contains(ui.Point{X: x, Y: y}) })
}

// panel makes el a panel of controls over the canvas.
func (a *app) panel(el ui.Element) ui.Element { return a.float(el).Style(panelLook) }

// popover is a popover of controls from anchor.
func (a *app) popover(anchor ui.Element, open *ui.Signal[bool], fn func(p ui.Element), place ui.Placement) {
	a.overlay(open, false)
	ui.Popover(anchor, open, func(p ui.Element) { fn(a.float(p).Style(popoverLook)) }, place)
}

// dialog is a dialog, over all else.
func (a *app) dialog(open *ui.Signal[bool], fn func(p ui.Element)) {
	a.overlay(open, true)
	ui.Dialog(open, fn)
}

// alert asks what to do, over all else.
func (a *app) alert(open *ui.Signal[bool], title func() string, note string, buttons ...ui.AlertButton) {
	a.overlay(open, true)
	ui.AlertDialog(open, title, note, buttons...)
}

// float has the canvas leave what goes down on el to it, while it lasts.
func (a *app) float(el ui.Element) ui.Element {
	a.floats = append(a.floats, el)
	ui.OnCleanup(func() {
		a.floats = slices.DeleteFunc(a.floats, func(f ui.Element) bool { return f == el })
	})
	return el
}

func (a *app) overlay(open *ui.Signal[bool], modal bool) {
	o := &overlay{open, modal}
	a.overlays = append(a.overlays, o)
	ui.OnCleanup(func() {
		a.overlays = slices.DeleteFunc(a.overlays, func(p *overlay) bool { return p == o })
	})
}
