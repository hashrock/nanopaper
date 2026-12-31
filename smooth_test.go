package main

import (
	"math"
	"math/rand"
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestSmoother checks the filter's two promises: slow, shaky input comes
// out much steadier, and fast input does not trail far behind the pen.
func TestSmoother(t *testing.T) {
	const hz = 240.0
	rng := rand.New(rand.NewSource(1))

	// Slow (100 DIP/s) along y = 0 with ±0.3 DIP of noise.
	var f smoother
	var raw, out float64
	n := 0
	for i := 0; i < 1000; i++ {
		y := (rng.Float64() - 0.5) * 0.6
		p := f.next(ui.Point{X: float32(float64(i) * 100 / hz), Y: float32(y)}, float64(i)/hz)
		if i > 50 {
			raw += y * y
			out += float64(p.Y) * float64(p.Y)
			n++
		}
	}
	rawRMS, outRMS := math.Sqrt(raw/float64(n)), math.Sqrt(out/float64(n))
	t.Logf("slow: jitter %.3f → %.3f DIP RMS (%.0f%% left)", rawRMS, outRMS, 100*outRMS/rawRMS)
	if outRMS > rawRMS*0.5 {
		t.Errorf("slow jitter: %.3f of %.3f left", outRMS, rawRMS)
	}

	// Fast (1500 DIP/s) on a straight line: how far behind it trails.
	for _, speed := range []float64{300, 1500} {
		f = smoother{}
		var lag float64
		for i := 0; i < 240; i++ {
			x := float64(i) * speed / hz
			p := f.next(ui.Point{X: float32(x)}, float64(i)/hz)
			lag = x - float64(p.X)
		}
		t.Logf("%.0f DIP/s: trails by %.2f DIP", speed, lag)
		if lag > 2.5 {
			t.Errorf("at %.0f DIP/s it trails by %.2f DIP", speed, lag)
		}
	}
}

// TestSmootherSteady: at most, it trails further behind, but not without
// end; raw, not at all; and at 1 it is as it is unset.
func TestSmootherSteady(t *testing.T) {
	lag := func(f smoother, speed float64) float64 {
		f.reset(ui.Point{}, 0)
		var l float64
		for i := 1; i < 120; i++ {
			x := float64(i) * speed / 120
			l = x - float64(f.next(ui.Point{X: float32(x)}, float64(i)/120).X)
		}
		return l
	}
	for _, v := range []float64{150, 600, 1500} {
		raw, one, most := lag(smoother{raw: true}, v), lag(smoother{steady: 1}, v), lag(smoother{steady: steadyMost / 100.0}, v)
		t.Logf("%.0f DIP/s: trails by %.1f, %.1f, %.1f DIP", v, raw, one, most)
		if raw > 0.01 || one != lag(smoother{}, v) || most < one || most > 30 {
			t.Errorf("%.0f DIP/s: trails by %.1f, %.1f, %.1f DIP", v, raw, one, most)
		}
	}
}
