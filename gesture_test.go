package main

import (
	"math"
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestTwoFingers moves two fingers apart, around and together, in many
// small steps, one finger at a time as touches arrive: the world point
// that was between them stays between them, and the zoom follows their
// spread.
func TestTwoFingers(t *testing.T) {
	a := newApp()
	tt := ui.NewTester(a.layout, 800, 600)
	a.view = View{Zoom: 1.3, TX: -40, TY: 25}
	tt.Frame()
	a.fingerOnCanvas = true
	ids := [2]int{1, 2}
	p := [2]ui.Point{{X: 300, Y: 300}, {X: 420, Y: 260}}
	a.twoFingers(ids, p)
	wx, wy := a.view.ToWorld(360, 280)
	for i := range 400 {
		f := float64(i) / 400
		// Apart and around, then together, the center wandering.
		cx := 360 + 150*float32(math.Sin(f*5))
		cy := 280 + 90*float32(math.Cos(f*3))
		r := 63 * (1 + 1.5*float32(math.Sin(f*math.Pi)))
		th := float64(-0.32 + f*2)
		k := i % 2 // one finger moves at a time
		q := ui.Point{X: cx + r*float32(math.Cos(th+math.Pi*float64(k))), Y: cy + r*float32(math.Sin(th+math.Pi*float64(k)))}
		p[k] = q
		a.twoFingers(ids, p)
	}
	mx, my := (p[0].X+p[1].X)/2, (p[0].Y+p[1].Y)/2
	gx, gy := a.view.ToWorld(mx, my)
	if math.Hypot(float64(gx-wx), float64(gy-wy)) > 1e-3 {
		t.Errorf("between the fingers is (%v, %v), was (%v, %v)", gx, gy, wx, wy)
	}
	d := math.Hypot(float64(p[1].X-p[0].X), float64(p[1].Y-p[0].Y))
	d0 := math.Hypot(120, 40)
	if want := 1.3 * d / d0; math.Abs(float64(a.view.Zoom)-want) > 1e-3 {
		t.Errorf("zoom %v, want %v", a.view.Zoom, want)
	}

	// Fingers that went down on the controls move nothing.
	a.fingers(nil)
	v := a.view
	a.twoFingers([2]int{3, 4}, [2]ui.Point{{X: 10, Y: 10}, {X: 50, Y: 10}})
	a.twoFingers([2]int{3, 4}, [2]ui.Point{{X: 10, Y: 10}, {X: 150, Y: 60}})
	if a.view != v {
		t.Error("fingers off the canvas moved the view")
	}
}
