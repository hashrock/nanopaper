package main

import (
	"slices"

	"github.com/egoist/mygo/ui"
)

// The controls over the canvas, the panels and their popovers, take what
// goes down on them. MyGo sees to it for what it presses, their buttons,
// but not between those, nor for the pencil's samples, which come from the
// whole of the window whatever lies there.

// float has el, a panel or a popover over the canvas, keep what goes down
// on it from the canvas.
func (a *app) float(el ui.Element) ui.Element {
	a.floats = append(slices.DeleteFunc(a.floats, func(f ui.Element) bool { return !f.Valid() }), el)
	return el
}

// onControls reports whether (x, y), in the window's DIPs, is on the
// controls: anywhere, while a dialog is open. Off a popover, it is not: a
// press there closes it and draws.
func (a *app) onControls(x, y float32) bool {
	if a.settingsOpen.Peek() || a.galleryOpen.Peek() || a.renameOpen.Peek() || a.deleteOpen.Peek() {
		return true
	}
	return slices.ContainsFunc(a.floats, func(f ui.Element) bool {
		return f.Valid() && f.Bounds().Contains(ui.Point{X: x, Y: y})
	})
}
