package main

import (
	"math"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

const stride = 16

// View maps world coordinates to the canvas element's DIPs:
// screen = world*Zoom + (TX, TY).
type View struct {
	TX, TY, Zoom float32
}

func (v View) ToWorld(x, y float32) (float32, float32) {
	return (x - v.TX) / v.Zoom, (y - v.TY) / v.Zoom
}

// target is where instances are built for: its units (DIPs of the window,
// or pixels of a canvas), the world-to-unit mapping, and the visible area.
type target struct {
	zoom   float32 // units per world unit
	ox, oy float32 // where world (0, 0) is, in units
	unitPx float32 // device pixels per unit
	clip   Rect    // visible area, in units
}

// batch collects instances and draws them in chunks the GPU takes.
type batch struct {
	rects []ui.Rect
	data  []float32
}

func (b *batch) reset() {
	b.rects = b.rects[:0]
	b.data = b.data[:0]
}

func (b *batch) flush(p *ui.Painter, t target) {
	if len(b.rects) == 0 {
		return
	}
	vals := strokeShader.NewValues()
	vals.Float(zoomVar, t.zoom).Float(unitPxVar, t.unitPx)
	for i := 0; i < len(b.rects); i += shader.MaxInstances {
		j := min(i+shader.MaxInstances, len(b.rects))
		strokeShader.DrawInstances(p, shader.Instances{
			Rects:  b.rects[i:j],
			Data:   b.data[i*stride : j*stride],
			Stride: stride,
		}, shader.Options{Values: vals})
	}
	b.reset()
}

var (
	zoomVar   = strokeShader.Uniform("Zoom")
	unitPxVar = strokeShader.Uniform("UnitPx")
)

// addStroke appends the instances of a stroke's visible segments.
func (b *batch) addStroke(s *Stroke, t target) {
	if len(s.segs) == 0 {
		return
	}
	// Cull the whole stroke first.
	wb := s.bounds
	sb := Rect{wb.X0*t.zoom + t.ox, wb.Y0*t.zoom + t.oy, wb.X1*t.zoom + t.ox, wb.Y1*t.zoom + t.oy}
	if !sb.Intersects(t.clip) {
		return
	}
	px := t.zoom * t.unitPx // device pixels per world unit
	minR := 0.7 / px        // thinner than this, a line is widened and lightened
	for i := 0; i+8 <= len(s.segs); i += 8 {
		g := s.segs[i : i+8]
		ax, ay, bx, by := g[0], g[1], g[2], g[3]
		r0, r1 := g[4], g[5]
		flow := s.Flow
		if m := min(r0, r1); m < minR {
			k := minR / max(m, 1e-6)
			r0 *= k
			r1 *= k
			flow /= k
		}
		// The quad: the segment's box grown by its radius, snapped to device
		// pixels so the shader's positions line up with the corner we know.
		x0 := (min(ax-r0, bx-r1))*t.zoom + t.ox
		y0 := (min(ay-r0, by-r1))*t.zoom + t.oy
		x1 := (max(ax+r0, bx+r1))*t.zoom + t.ox
		y1 := (max(ay+r0, by+r1))*t.zoom + t.oy
		if x1 < t.clip.X0 || x0 > t.clip.X1 || y1 < t.clip.Y0 || y0 > t.clip.Y1 {
			continue
		}
		x0 = floorTo(x0, t.unitPx) - 1/t.unitPx
		y0 = floorTo(y0, t.unitPx) - 1/t.unitPx
		x1 = ceilTo(x1, t.unitPx) + 1/t.unitPx
		y1 = ceilTo(y1, t.unitPx) + 1/t.unitPx
		wx, wy := (x0-t.ox)/t.zoom, (y0-t.oy)/t.zoom
		b.rects = append(b.rects, ui.Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0})
		b.data = append(b.data,
			ax-wx, ay-wy, bx-wx, by-wy,
			r0, r1, g[6], g[7],
			wx, wy,
			s.Color[0], s.Color[1], s.Color[2],
			flow, float32(s.Brush), 0,
		)
	}
}

func floorTo(v, scale float32) float32 { return float32(math.Floor(float64(v*scale))) / scale }
func ceilTo(v, scale float32) float32  { return float32(math.Ceil(float64(v*scale))) / scale }

// cache holds the committed strokes drawn for one view, in a canvas of the
// element's pixels: while drawing, only the live stroke is drawn anew each
// frame. Panning and zooming draw the committed strokes again (on the GPU,
// one instanced draw per 65536 segments).
type cache struct {
	canvas  *ui.Canvas
	w, h    int
	view    View
	version int
	valid   bool
	b       batch
}

func (c *cache) draw(p *ui.Painter, r ui.Rect, v View, doc *Document) {
	scale := p.Scale()
	w, h := int(math.Ceil(float64(r.W*scale))), int(math.Ceil(float64(r.H*scale)))
	if w <= 0 || h <= 0 {
		return
	}
	if c.canvas == nil || c.w != w || c.h != h {
		c.canvas = ui.NewCanvas(w, h)
		c.w, c.h = w, h
		c.valid = false
	}
	if !c.valid || c.view != v || c.version != doc.version {
		c.view, c.version, c.valid = v, doc.version, true
		t := target{
			zoom:   v.Zoom * scale,
			ox:     v.TX * scale,
			oy:     v.TY * scale,
			unitPx: 1,
			clip:   Rect{0, 0, float32(w), float32(h)},
		}
		c.canvas.Draw(p, func(cp *ui.Painter) {
			c.b.reset()
			for _, s := range doc.Strokes {
				if !s.deleted {
					c.b.addStroke(s, t)
				}
			}
			c.b.flush(cp, t)
		})
	}
	p.Image(c.canvas.Bitmap(), ui.Rect{X: r.X, Y: r.Y, W: float32(w) / scale, H: float32(h) / scale}, ui.FillBox)
}
