package main

import (
	"math/rand"
	"slices"
	"testing"
)

// TestGrow checks that building a stroke as its samples arrive, the last
// one sometimes changing, makes the segments and bounds building it whole
// does; and so does adding predicted samples.
func TestGrow(t *testing.T) {
	rng := rand.New(rand.NewSource(4))
	for _, brush := range []Brush{BrushPencil, BrushInk} {
		live := &Stroke{Brush: brush, Size: 3}
		x, y := float32(0), float32(0)
		for i := 0; i < 300; i++ {
			x += rng.Float32()*8 - 2
			y += rng.Float32()*8 - 4
			p := Point{x, y, rng.Float32()}
			if i > 0 && rng.Intn(4) == 0 {
				live.Pts[len(live.Pts)-1] = p // a sample too close: the last changes
			} else {
				live.Pts = append(live.Pts, p)
			}
			live.grow()
			whole := &Stroke{Brush: brush, Size: 3, Pts: slices.Clone(live.Pts)}
			whole.build()
			if !slices.Equal(live.segs, whole.segs) || live.bounds != whole.bounds {
				t.Fatalf("brush %d, %d samples: grown and whole differ", brush, len(live.Pts))
			}
			pred := []Point{{x + 3, y + 1, 0.5}, {x + 6, y + 2, 0.5}}
			tail := live.withTail(pred)
			wt := &Stroke{Brush: brush, Size: 3, Pts: append(slices.Clone(live.Pts), pred...)}
			wt.build()
			if !slices.Equal(tail.segs, wt.segs) || tail.bounds != wt.bounds {
				t.Fatalf("brush %d, %d samples: with predicted samples, grown and whole differ", brush, len(live.Pts))
			}
		}
	}
}

// TestRoughBounds checks that the bounds of a stroke not built yet hold
// the stroke built, however its samples zigzag.
func TestRoughBounds(t *testing.T) {
	rng := rand.New(rand.NewSource(5))
	for n := 0; n < 2000; n++ {
		s := &Stroke{Brush: Brush(rng.Intn(2)), Size: 0.5 + rng.Float32()*20}
		for i := 0; i < 2+rng.Intn(20); i++ {
			s.Pts = append(s.Pts, Point{rng.Float32() * 200, rng.Float32() * 200, rng.Float32()})
		}
		s.roughBounds()
		rough := s.bounds
		s.build()
		b := s.bounds
		if b.X0 < rough.X0 || b.Y0 < rough.Y0 || b.X1 > rough.X1 || b.Y1 > rough.Y1 {
			t.Fatalf("built %v outside rough %v", b, rough)
		}
	}
}
