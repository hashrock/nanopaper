package main

import (
	"fmt"
	"math"
	"math/rand"
	"os"
	"slices"
	"strconv"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// sketchDoc makes n strokes like a sketch's: 40–300 world units long,
// sampled every ~2 units as a pencil at 240 Hz would be, over a sheet
// about 4000 units wide.
func sketchDoc(n int) *Document {
	d := &Document{}
	rng := rand.New(rand.NewSource(1))
	for i := 0; i < n; i++ {
		st := &Stroke{Size: 1 + rng.Float32()*5, Color: [3]float32{0.13, 0.13, 0.15}, Flow: 1.1}
		x, y := rng.Float32()*4000, rng.Float32()*4000
		ang := rng.Float64() * 2 * math.Pi
		turn := (rng.Float64() - 0.5) * 0.08
		npts := 20 + rng.Intn(130)
		for j := 0; j < npts; j++ {
			ang += turn + (rng.Float64()-0.5)*0.05
			x += float32(math.Cos(ang)) * 2
			y += float32(math.Sin(ang)) * 2
			p := float32(math.Sin(float64(j) / float64(npts) * math.Pi))
			st.Pts = append(st.Pts, Point{x, y, 0.2 + 0.7*p})
		}
		st.build()
		d.Strokes = append(d.Strokes, st)
	}
	return d
}

// perfRun measures frames in the running app: with HASHPAPER_PERF=n it
// draws n generated strokes (not the user's drawing, which it neither
// loads nor saves), runs a script of pans, zooms and drawing, prints the
// time between frames for each part, and quits.
type perfRun struct {
	phase  int
	frame  int
	last   time.Time
	dts    []time.Duration
	stroke int
}

const perfFrames = 120

type perfPhase struct {
	name  string
	setup func(a *app)
	step  func(a *app, f int)
}

var perfPhases = []perfPhase{
	{"idle (cached)", func(a *app) { a.view = View{Zoom: 1} }, func(a *app, f int) {}},
	{"pan 100%", func(a *app) { a.view = View{Zoom: 1, TX: -1000, TY: -1000} },
		func(a *app, f int) { a.view.TX -= 3; a.view.TY -= 2 }},
	{"pan whole sheet", func(a *app) { a.view = View{Zoom: 0.2, TX: 100} },
		func(a *app, f int) { a.view.TX += 1 }},
	{"pan 800%", func(a *app) { a.view = View{Zoom: 8, TX: -8000, TY: -8000} },
		func(a *app, f int) { a.view.TX -= 6; a.view.TY -= 4 }},
	{"zoom 20%→400%", func(a *app) { a.view = View{Zoom: 0.2} },
		func(a *app, f int) { a.zoomAt(600, 400, float32(math.Pow(20, 1.0/perfFrames))) }},
	{"draw at 100%", func(a *app) { a.view = View{Zoom: 1, TX: -1000, TY: -1000} },
		func(a *app, f int) {
			// Four 240 Hz samples a frame, a stroke every 60 frames (each
			// ending commits it, which redraws the cache).
			for k := 0; k < 4; k++ {
				i := (f%60)*4 + k
				pt := ui.Point{X: 200 + float32(i)*3, Y: 300 + 80*float32(math.Sin(float64(i)/20)) + float32(f/60)*40}
				switch {
				case i == 0:
					a.begin(pt, 0.5)
				case i == 239:
					a.end(pt, false)
				default:
					a.move(pt, 0.3+0.5*float32(i)/240)
				}
			}
		}},
}

func perfCount() int {
	n, _ := strconv.Atoi(os.Getenv("HASHPAPER_PERF"))
	return n
}

// perfPaper is the paper to measure on: HASHPAPER_PAPER, 1 for a flyer.
func perfPaper() Paper {
	k, _ := strconv.Atoi(os.Getenv("HASHPAPER_PAPER"))
	return Paper(k).valid()
}

// perfOpacity gives d the opacities to measure with, of 100: that of the
// strokes, HASHPAPER_OPACITY, and of their layer, HASHPAPER_LAYER_OPACITY.
func perfOpacity(a *app, d *Document) {
	if v, err := strconv.ParseFloat(os.Getenv("HASHPAPER_OPACITY"), 64); err == nil {
		a.opacity.Set(v)
		for _, s := range d.Strokes {
			s.Fade = fadeOf(v)
		}
	}
	if v, err := strconv.ParseFloat(os.Getenv("HASHPAPER_LAYER_OPACITY"), 64); err == nil {
		d.Layers = []Layer{{ID: 0, Fade: fadeOf(v)}}
	}
}

// tick runs after each painted frame.
func (pr *perfRun) tick(a *app, p *ui.Painter) {
	now := time.Now()
	if pr.frame == 0 {
		perfPhases[pr.phase].setup(a)
	} else if pr.frame > 10 { // skip the first frames of a part
		pr.dts = append(pr.dts, now.Sub(pr.last))
	}
	pr.last = now
	pr.frame++
	if pr.frame > perfFrames {
		pr.report(perfPhases[pr.phase].name)
		pr.phase, pr.frame, pr.dts = pr.phase+1, 0, pr.dts[:0]
		if pr.phase == len(perfPhases) {
			mygo.App.Exit(0)
			return
		}
	} else {
		perfPhases[pr.phase].step(a, pr.frame)
	}
	p.AnimationFrame()
}

func (pr *perfRun) report(name string) {
	d := slices.Clone(pr.dts)
	slices.Sort(d)
	var sum time.Duration
	for _, x := range d {
		sum += x
	}
	ms := func(x time.Duration) float64 { return float64(x.Microseconds()) / 1000 }
	avg := sum / time.Duration(len(d))
	fmt.Fprintf(os.Stderr, "PERF %-18s avg %6.2fms (%5.1f fps)  p50 %6.2f  p95 %6.2f  max %6.2f\n",
		name, ms(avg), 1000/ms(avg), ms(d[len(d)/2]), ms(d[len(d)*95/100]), ms(d[len(d)-1]))
}
