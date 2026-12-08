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
