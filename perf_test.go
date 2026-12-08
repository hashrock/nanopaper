package main

import (
	"bytes"
	"encoding/gob"
	"fmt"
	"math"
	"math/rand"
	"os"
	"testing"

	"github.com/egoist/mygo/ui"
)

func segCount(d *Document) int {
	n := 0
	for _, s := range d.Strokes {
		n += len(s.segs) / 8
	}
	return n
}

// BenchmarkCacheRebuild is the CPU side of a pan or zoom frame: building
// every visible segment's instance, at a 2400×1600 px window.
func BenchmarkCacheRebuild(b *testing.B) {
	for _, n := range []int{1000, 10000, 50000} {
		d := sketchDoc(n)
		for _, z := range []struct {
			name string
			zoom float32
		}{{"fit", 0.4}, {"100%", 1}, {"800%", 8}} {
			b.Run(fmt.Sprintf("%dk/%s", n/1000, z.name), func(b *testing.B) {
				t := target{zoom: z.zoom * 2, ox: -1000 * z.zoom * 2, oy: -1000 * z.zoom * 2, unitPx: 1, clip: Rect{0, 0, 2400, 1600}}
				if z.zoom < 1 {
					t.ox, t.oy = 0, 0
				}
				var bt batch
				b.ReportMetric(float64(segCount(d)), "segs")
				for b.Loop() {
					bt.reset()
					for _, s := range d.Strokes {
						bt.addStroke(s, t)
					}
				}
				b.ReportMetric(float64(len(bt.rects)), "instances")
			})
		}
	}
}

// BenchmarkLiveSample is what one pencil sample costs while drawing a
// stroke already l samples long: move (which rebuilds the stroke) and the
// frame's instances, with 3 predicted points.
func BenchmarkLiveSample(b *testing.B) {
	for _, l := range []int{100, 1000, 5000} {
		b.Run(fmt.Sprint(l), func(b *testing.B) {
			a := newApp()
			tt := ui.NewTester(a.layout, 1200, 800)
			_ = tt
			a.begin(ui.Point{X: 10, Y: 400}, 0.5)
			for i := 1; i < l; i++ {
				a.move(ui.Point{X: 10 + float32(i)*0.5, Y: 400 + 50*float32(math.Sin(float64(i)/40))}, 0.5)
			}
			t := target{zoom: 1, unitPx: 2, clip: Rect{0, 0, 1200, 800}}
			i := l
			for b.Loop() {
				i++
				a.move(ui.Point{X: 10 + float32(i%2000)*0.5, Y: 400 + 50*float32(math.Sin(float64(i)/40))}, 0.5)
				a.cur.Pts = a.cur.Pts[:l] // keep the length steady
				a.predicted = append(a.predicted[:0], a.cur.Pts[l-3:]...)
				live := *a.cur
				live.Pts = append(append([]Point(nil), a.cur.Pts...), a.predicted...)
				live.segs = nil
				live.build()
				a.live.reset()
				a.live.addStroke(&live, t)
			}
		})
	}
}

// BenchmarkEraseStep is one eraser position tested against every stroke.
func BenchmarkEraseStep(b *testing.B) {
	for _, n := range []int{10000, 50000} {
		d := sketchDoc(n)
		b.Run(fmt.Sprintf("%dk", n/1000), func(b *testing.B) {
			rng := rand.New(rand.NewSource(2))
			for b.Loop() {
				x, y := rng.Float32()*4000, rng.Float32()*4000
				for _, s := range d.Strokes {
					s.hit(x, y, 10)
				}
			}
		})
	}
}

// BenchmarkSave and BenchmarkLoad are the autosave's encoding and the
// start's decoding and rebuilding.
func BenchmarkSave(b *testing.B) {
	for _, n := range []int{10000, 50000} {
		d := sketchDoc(n)
		b.Run(fmt.Sprintf("%dk", n/1000), func(b *testing.B) {
			var size int
			for b.Loop() {
				var buf bytes.Buffer
				gob.NewEncoder(&buf).Encode(d.Snapshot([3]float32{0, 0, 1}))
				size = buf.Len()
			}
			b.ReportMetric(float64(size)/1e6, "MB")
		})
	}
}

func BenchmarkLoad(b *testing.B) {
	for _, n := range []int{10000, 50000} {
		d := sketchDoc(n)
		var buf bytes.Buffer
		gob.NewEncoder(&buf).Encode(d.Snapshot([3]float32{0, 0, 1}))
		path := b.TempDir() + "/d.gob"
		if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
			b.Fatal(err)
		}
		b.Run(fmt.Sprintf("%dk", n/1000), func(b *testing.B) {
			for b.Loop() {
				load(path)
			}
		})
	}
}
