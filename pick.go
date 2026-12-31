package main

import (
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The eyedropper takes the color to draw with from the drawing: that the
// stroke or the shape under it was drawn with, not the pixel's, which the
// paper's grain, the pressure and the opacity lighten. It is for one press,
// with the tool, and what is selected, as they were; let go on nothing, it
// takes nothing.

// picking is the eyedropper pressing the canvas.
type picking struct {
	down bool
	at   ui.Point // in the unturned canvas's DIPs
	st   *Stroke  // what is under it, or nil
}

// pickNear is how far off a stroke the eyedropper still takes it, in DIPs,
// where nothing is right under it.
const pickNear = 10

func (a *app) startPicking() {
	a.sizeOpen.Set(false)
	a.pickOn.Set(true)
}

func (a *app) stopPicking() {
	a.pick = picking{}
	a.pickOn.Set(false)
	a.canvas.Repaint()
}

// pickMove takes the eyedropper to pt.
func (a *app) pickMove(pt ui.Point) {
	a.pick = picking{true, pt, a.strokeAt(pt)}
	a.canvas.Repaint()
}

// pickEnd draws with the color under the eyedropper. Canceled, as by a
// second finger that moves the view, it waits for another press.
func (a *app) pickEnd(canceled bool) {
	st := a.pick.st
	a.pick = picking{}
	a.canvas.Repaint()
	if canceled {
		return
	}
	a.stopPicking()
	if st == nil {
		return
	}
	for i := range palette {
		if st.Color == colorOf(i, st.Brush) {
			a.pickColor(i)
			return
		}
	}
	c := rgbOf(st.Color, 1)
	a.pickOwn([3]uint8{c.R, c.G, c.B})
}

// strokeAt is the topmost stroke shown at pt, of any layer, or else near it.
func (a *app) strokeAt(pt ui.Point) *Stroke {
	x, y := a.view.ToWorld(pt.X, pt.Y)
	for _, near := range []float32{1, pickNear} {
		for _, st := range slices.Backward(a.doc.ordered()) {
			if st.hit(x, y, near/a.view.Zoom) {
				return st
			}
		}
	}
	return nil
}

// paintPick draws the color under the eyedropper as a ring, wide enough to
// show round a finger.
func (a *app) paintPick(p *ui.Painter, r ui.Rect) {
	if !a.pick.down {
		return
	}
	var c ui.Path
	c.Circle(r.X-a.turnOff.X+a.pick.at.X, r.Y-a.turnOff.Y+a.pick.at.Y, 38)
	p.StrokePath(&c, 18, s.RGBA(0, 0, 0, 0.25))
	p.StrokePath(&c, 16, s.RGB(255, 255, 255))
	if st := a.pick.st; st != nil {
		p.StrokePath(&c, 12, rgbOf(st.Color, 1))
	}
}
