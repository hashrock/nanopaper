package main

import (
	"fmt"
	"math"

	"github.com/egoist/mygo/ui"

	"hashpaper/modules/pencil"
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
	on    bool
	ids   [2]int
	mid   Point   // the world point between the fingers as they went down
	dist  float32 // how far apart they were, in DIPs
	zoom0 float32 // the zoom then
}

// fingers is the fingers on the screen, in the window's DIPs.
func (a *app) fingers(fs []pencil.Finger) {
	a.flog.inputNow()
	if a.fingersDown == 0 && len(fs) > 0 {
		// The view as the first finger lands, which a tap of fingers
		// puts back (fingerTap): taken here, as the system sees every
		// finger, also those that land on the controls.
		v := a.view
		a.touchView = &v
	}
	a.fingersDown = len(fs)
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
		if !a.fingerOnCanvas || a.cur != nil {
			return
		}
		wx, wy := a.view.ToWorld(mx, my)
		a.two = twoFingers{on: true, ids: ids, mid: Point{X: wx, Y: wy}, dist: max(d, 1), zoom0: a.view.Zoom}
		// The fingers pan no more, nor press.
		a.panning = false
		return
	}
	z := min(max(a.two.zoom0*max(d, 1)/a.two.dist, 0.02), 64)
	a.view = View{Zoom: z, TX: mx - a.two.mid.X*z, TY: my - a.two.mid.Y*z}
	a.zoomText.Set(fmt.Sprintf("%.0f%%", z*100))
	a.canvas.Repaint()
}
