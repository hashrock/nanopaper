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
	lx, ly float64 // the last sample
	dx, dy float64 // filtered velocity, DIPs per second
	t      float64 // time of the last sample, in seconds
	ok     bool
	// steady is how much it smooths: 1 the standard, as 0 is, up to 2; and
	// raw that it does not.
	steady float64
	raw    bool
}

// smoothRange is how many times less the cutoff rises with the speed at
// steady 2 than at 1, and more towards 0. What it takes of a hand's shake it
// trails behind by: some 3 DIPs at 1.
const smoothRange = 8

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
	*f = smoother{x: float64(p.X), y: float64(p.Y), lx: float64(p.X), ly: float64(p.Y), t: t, ok: true, steady: f.steady, raw: f.raw}
}

// next filters the sample p, taken at t seconds.
func (f *smoother) next(p ui.Point, t float64) ui.Point {
	if !f.ok {
		f.reset(p, t)
		return p
	}
	if f.raw {
		return p
	}
	dt := max(t-f.t, smoothMinDT)
	f.t = max(t, f.t)
	px, py := float64(p.X), float64(p.Y)
	// The speed is told from where the filter is, which one trailing far
	// behind takes for haste, and catches up: past 1, from the sample before.
	w := min(max(f.steady-1, 0), 1)
	fx, fy := f.x+(f.lx-f.x)*w, f.y+(f.ly-f.y)*w
	f.lx, f.ly = px, py
	ad := lowpassAlpha(smoothDCutoff, dt)
	f.dx += ad * ((px-fx)/dt - f.dx)
	f.dy += ad * ((py-fy)/dt - f.dy)
	speed := math.Hypot(f.dx, f.dy)
	beta := smoothBeta
	if f.steady > 0 {
		beta *= math.Pow(smoothRange, 1-f.steady)
	}
	a := lowpassAlpha(smoothMinCutoff+beta*speed, dt)
	f.x += a * (px - f.x)
	f.y += a * (py - f.y)
	return ui.Point{X: float32(f.x), Y: float32(f.y)}
}
