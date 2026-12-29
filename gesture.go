package main

import (
	"math"

	"github.com/egoist/mygo/ui"

	"nanopaper/modules/pencil"
)

// Two fingers on iPad move and zoom the view as if they held the paper:
// the point of the drawing that was between them when they went down
// stays between them, and the zoom follows how far apart they are. Each
// step is worked out from where the gesture started, not from the step
// before, so nothing drifts. The fingers come from the pencil module,
// which has where both are; MyGo tells a pinch as steps, with the point
// between the fingers as one of them moved, which drifts.

// twoFingers is a gesture of two fingers under way.
type twoFingers struct {
	on     bool
	ids    [2]int
	mid    Point   // the world point between the fingers as they went down
	dist   float32 // how far apart they were, in DIPs
	zoom0  float32 // the zoom then
	angle0 float32 // the view's angle then
	dir0   float32 // the direction from the first finger to the second
}

// fingers is the fingers on the screen, in the window's DIPs.
func (a *app) fingers(fs []pencil.Finger) {
	if a.fingersDown == 0 && len(fs) > 0 {
		// The view as the first finger lands, which a tap of fingers
		// puts back (fingerTap): taken here, as the system sees every
		// finger, also those that land on the controls.
		v := a.view
		a.touchView, a.touchAngle = &v, a.angle
		a.manyFingers = false
	}
	a.fingersDown = len(fs)
	if len(fs) >= 2 {
		a.manyFingers = true
	}
	if len(fs) >= 2 && a.touchDrawing {
		// A second finger: what the first began drawing goes, for the
		// fingers move the view (or tap to undo). The system tells this
		// before MyGo cancels the first's press.
		a.touchDrawing = false
		a.end(ui.Point{}, true)
	}
	if len(fs) == 0 {
		a.fingerOnCanvas = false
	}
	if len(fs) != 2 {
		if a.two.on {
			// The tiles draw at the zoom the fingers left.
			a.two.on = false
			a.canvas.Repaint()
		}
		return
	}
	if !a.canvas.Valid() {
		return
	}
	b := a.canvas.Bounds()
	p := [2]ui.Point{
		{X: float32(fs[0].X) - b.X, Y: float32(fs[0].Y) - b.Y},
		{X: float32(fs[1].X) - b.X, Y: float32(fs[1].Y) - b.Y},
	}
	a.twoFingers([2]int{fs[0].ID, fs[1].ID}, p)
}

// twoFingers moves the view for two fingers ids at p, in the canvas's
// DIPs.
func (a *app) twoFingers(ids [2]int, p [2]ui.Point) {
	mx, my := (p[0].X+p[1].X)/2, (p[0].Y+p[1].Y)/2
	d := float32(math.Hypot(float64(p[1].X-p[0].X), float64(p[1].Y-p[0].Y)))
	if !a.two.on || a.two.ids != ids {
		// Only fingers that went down on the canvas, not on the controls.
		if !a.fingerOnCanvas || a.cur != nil || a.penHolds() {
			return
		}
		wx, wy := a.toWorld(mx, my)
		a.two = twoFingers{on: true, ids: ids, mid: Point{X: wx, Y: wy}, dist: max(d, 1), zoom0: a.view.Zoom,
			angle0: a.angle, dir0: direction(p)}
		// The fingers pan no more, nor press.
		a.panning = false
		a.hideEraser()
		return
	}
	z := min(max(a.two.zoom0*max(d, 1)/a.two.dist, 0.02), 64)
	// The fingers turn it as much as the line between them turned.
	t := snapTurn(a.two.angle0 + direction(p) - a.two.dir0)
	a.turnTo = t
	a.placeWorld(a.two.mid.X, a.two.mid.Y, mx, my, z, t)
	a.showZoom()
	a.canvas.Repaint()
}

// direction is the angle from the first finger to the second, clockwise
// from the right (y down).
func direction(p [2]ui.Point) float32 {
	return float32(math.Atan2(float64(p[1].Y-p[0].Y), float64(p[1].X-p[0].X)))
}
