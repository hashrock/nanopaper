package main

import (
	"math"

	"github.com/egoist/mygo/ui"
)

// smoother takes the hand's tremor and the sensor's noise out of a stroke's
// samples: a One Euro filter (Casiez et al., 2012) on the position in DIPs.
// It smooths hard while the pen moves slowly, where jitter shows, and
// hardly at all while it moves fast, where lag would show: its cutoff
// rises with the speed.
type smoother struct {
	x, y   float64 // filtered position
	dx, dy float64 // filtered velocity, DIPs per second
	t      float64 // time of the last sample, in seconds
	ok     bool
}

const (
	smoothMinCutoff = 1.5  // Hz, at rest
	smoothBeta      = 0.06 // Hz more per DIP/s of speed
	smoothDCutoff   = 1.5  // Hz, for the speed itself
	// The shortest time between samples taken into account: input that
	// arrives faster than a 240 Hz pencil (or all at once, as in tests)
	// counts as 240 Hz.
	smoothMinDT = 1.0 / 240
)

func lowpassAlpha(cutoff, dt float64) float64 {
	tau := 1 / (2 * math.Pi * cutoff)
	return 1 / (1 + tau/dt)
}

func (f *smoother) reset(p ui.Point, t float64) {
	*f = smoother{x: float64(p.X), y: float64(p.Y), t: t, ok: true}
}

// next filters the sample p, taken at t seconds.
func (f *smoother) next(p ui.Point, t float64) ui.Point {
	if !f.ok {
		f.reset(p, t)
		return p
	}
	dt := max(t-f.t, smoothMinDT)
	f.t = max(t, f.t)
	px, py := float64(p.X), float64(p.Y)
	ad := lowpassAlpha(smoothDCutoff, dt)
	f.dx += ad * ((px-f.x)/dt - f.dx)
	f.dy += ad * ((py-f.y)/dt - f.dy)
	speed := math.Hypot(f.dx, f.dy)
	a := lowpassAlpha(smoothMinCutoff+smoothBeta*speed, dt)
	f.x += a * (px - f.x)
	f.y += a * (py - f.y)
	return ui.Point{X: float32(f.x), Y: float32(f.y)}
}
