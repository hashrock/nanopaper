package main

import (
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
		}{{"fit", 0.2}, {"40%", 0.4}, {"100%", 1}, {"800%", 8}} {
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
				a.cur.Pts = a.cur.Pts[:l-1] // keep the length steady
				a.cur.live.n = l - 1
				a.move(ui.Point{X: 10 + float32(i%2000)*0.5, Y: 400 + 50*float32(math.Sin(float64(i)/40))}, 0.5)
				pred := a.cur.Pts[len(a.cur.Pts)-3:]
				live := a.cur.withTail(pred)
				a.live.reset()
				a.live.addStroke(live, t)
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

// BenchmarkSave is writing the whole log, as at start when it is
// compacted; BenchmarkLoad reading it back and building the strokes.
func BenchmarkSave(b *testing.B) {
	for _, n := range []int{10000, 50000} {
		d := sketchDoc(n)
		path := b.TempDir() + "/" + logName
		b.Run(fmt.Sprintf("%dk", n/1000), func(b *testing.B) {
			for b.Loop() {
				if err := writeLog(path, d.Strokes, nil, nil); err != nil {
					b.Fatal(err)
				}
			}
			st, _ := os.Stat(path)
			b.ReportMetric(float64(st.Size())/1e6, "MB")
			b.ReportMetric(float64(len(appendStrokeRecord(nil, d.Strokes[0]))), "B/stroke")
		})
	}
}

func BenchmarkLoad(b *testing.B) {
	for _, n := range []int{10000, 50000} {
		d := sketchDoc(n)
		dir := b.TempDir()
		if err := writeLog(dir+"/"+logName, d.Strokes, nil, nil); err != nil {
			b.Fatal(err)
		}
		b.Run(fmt.Sprintf("%dk", n/1000), func(b *testing.B) {
			for b.Loop() {
				load(dir)
			}
		})
	}
}

// BenchmarkTilesRedraw is the CPU side of a zoom frame: every tile of a
// 2400×1600 px view drawn anew (sorting the strokes into tiles, then
// building each tile's instances).
func BenchmarkTilesRedraw(b *testing.B) {
	for _, n := range []int{10000, 50000} {
		d := sketchDoc(n)
		for _, z := range []struct {
			name string
			zoom float32
		}{{"fit", 0.2}, {"40%", 0.4}, {"100%", 1}, {"800%", 8}} {
			b.Run(fmt.Sprintf("%dk/%s", n/1000, z.name), func(b *testing.B) {
				zz := z.zoom * 2
				ox, oy := float32(0), float32(0)
				if z.zoom >= 1 {
					ox, oy = -1000*zz, -1000*zz
				}
				var tiles []*tile
				for j := int32(floor32(-oy / tileSize)); j <= int32(floor32((1600-oy)/tileSize)); j++ {
					for i := int32(floor32(-ox / tileSize)); i <= int32(floor32((2400-ox)/tileSize)); i++ {
						tiles = append(tiles, &tile{i: i, j: j})
					}
				}
				var bt batch
				inst := 0
				for b.Loop() {
					sortIntoTiles(tiles, d.Strokes, zz)
					inst = 0
					for _, tl := range tiles {
						bt.reset()
						t := tl.target(zz)
						for _, s := range tl.strokes {
							bt.addStroke(s, t)
						}
						inst += len(bt.rects)
					}
				}
				b.ReportMetric(float64(inst), "instances")
				b.ReportMetric(float64(len(tiles)), "tiles")
			})
		}
	}
}

// BenchmarkBuild is building every stroke's segments, as the first frame
// that shows a whole drawing just loaded does.
func BenchmarkBuild(b *testing.B) {
	d := sketchDoc(50000)
	for b.Loop() {
		for _, s := range d.Strokes {
			s.segs = nil
			s.build()
		}
	}
}
