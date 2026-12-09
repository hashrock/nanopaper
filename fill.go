package main

import (
	_ "embed"
	"image"
	"image/color"
	"math"

	"golang.org/x/image/vector"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The lasso fill: the pen draws round a shape, and the shape is filled in
// the color drawn with. The shape is kept as it was drawn, a polygon (a
// Stroke of BrushFill, its samples the corners), so it stays sharp at any
// zoom, and the eraser, the lasso, undo and the log take it as a stroke.

var (
	//go:embed icons/paint-bucket.svg
	fillSVG  []byte
	iconFill = ui.MustParseSVG(fillSVG)
)

// fillBegin starts a shape at pt, in the canvas's DIPs.
func (a *app) fillBegin(pt ui.Point) {
	x, y := a.view.ToWorld(pt.X, pt.Y)
	a.filling = append(a.filling[:0], Point{X: x, Y: y, Pressure: 1})
	a.fillLast = pt
	a.canvas.Repaint()
}

// fillMove takes the shape on to pt: a corner every 2 DIPs.
func (a *app) fillMove(pt ui.Point) {
	if sq(pt.X-a.fillLast.X)+sq(pt.Y-a.fillLast.Y) < 4 {
		return
	}
	x, y := a.view.ToWorld(pt.X, pt.Y)
	a.filling = append(a.filling, Point{X: x, Y: y, Pressure: 1})
	a.fillLast = pt
	a.canvas.Repaint()
}

// fillEnd fills the shape, unless canceled or too small to see.
func (a *app) fillEnd(canceled bool) {
	pts := a.filling
	a.filling = nil
	a.canvas.Repaint()
	if canceled || len(pts) < 3 || abs32(polygonArea(pts))*sq(a.view.Zoom) < 9 {
		return
	}
	st := &Stroke{Brush: BrushFill, Color: colorOf(a.color.Peek(), BrushFill), Flow: 1,
		Pts: append([]Point(nil), pts...), Layer: a.activeLayer()}
	a.doc.Add(st)
	a.afterChange()
}

// polygonArea is the signed area of the polygon pts.
func polygonArea(pts []Point) float32 {
	var s float32
	for i, j := 0, len(pts)-1; i < len(pts); j, i = i, i+1 {
		s += pts[j].X*pts[i].Y - pts[i].X*pts[j].Y
	}
	return s / 2
}

// windingIn reports whether (x, y) is inside the polygon pts by the
// nonzero rule, as the fill draws it.
func windingIn(pts []Point, x, y float32) bool {
	w := 0
	for i, j := 0, len(pts)-1; i < len(pts); j, i = i, i+1 {
		a, b := pts[j], pts[i]
		cross := (b.X-a.X)*(y-a.Y) - (x-a.X)*(b.Y-a.Y)
		if a.Y <= y {
			if b.Y > y && cross > 0 {
				w++
			}
		} else if b.Y <= y && cross < 0 {
			w--
		}
	}
	return w != 0
}

// buildFill sets the bounds of a fill; it has no segments.
func (s *Stroke) buildFill() {
	s.segs, s.lods = nil, [lodLevels][]float32{}
	b := emptyRect()
	for _, p := range s.Pts {
		b.addCircle(p.X, p.Y, 0.5)
	}
	s.bounds = b
}

// hitFill reports whether a circle at (x, y) of radius rad touches the
// fill: inside it, or within rad of its edge.
func (s *Stroke) hitFill(x, y, rad float32) bool {
	if windingIn(s.Pts, x, y) {
		return true
	}
	for i, j := 0, len(s.Pts)-1; i < len(s.Pts); j, i = i, i+1 {
		a, b := s.Pts[j], s.Pts[i]
		if distSeg(x, y, a.X, a.Y, b.X, b.Y) <= rad {
			return true
		}
	}
	return false
}

// fillPath is the outline of the polygon pts, drawn at t.
func fillPath(pts []Point, t target) *ui.Path {
	var p ui.Path
	for i, pt := range pts {
		x, y := pt.X*t.zoom+t.ox, pt.Y*t.zoom+t.oy
		if i == 0 {
			p.MoveTo(x, y)
		} else {
			p.LineTo(x, y)
		}
	}
	p.Close()
	return &p
}

// drawFill draws the fill s at t: the part the clip shows, made on the CPU
// at the target's pixels and drawn as an image. (A path's mask drawn into
// a tile's canvas can miss, the first frame it is made in.)
func drawFill(p *ui.Painter, s *Stroke, t target) {
	if len(s.Pts) < 3 {
		return
	}
	// The part shown, in the target's units, out to whole device pixels.
	b := s.bounds
	px := max(t.unitPx, 1e-3)
	snap := func(v float32, up bool) float32 {
		if up {
			return float32(math.Ceil(float64(v*px))) / px
		}
		return float32(math.Floor(float64(v*px))) / px
	}
	x0 := snap(max(b.X0*t.zoom+t.ox, t.clip.X0), false)
	y0 := snap(max(b.Y0*t.zoom+t.oy, t.clip.Y0), false)
	x1 := snap(min(b.X1*t.zoom+t.ox, t.clip.X1), true)
	y1 := snap(min(b.Y1*t.zoom+t.oy, t.clip.Y1), true)
	if x1 <= x0 || y1 <= y0 {
		return
	}
	// Device pixels, at most fillMax a side: past that, scaled up.
	k := min(px, fillMax/(x1-x0), fillMax/(y1-y0))
	w, h := int(math.Ceil(float64((x1-x0)*k))), int(math.Ceil(float64((y1-y0)*k)))
	if w <= 0 || h <= 0 {
		return
	}
	r := vector.NewRasterizer(w, h)
	for i, pt := range s.Pts {
		x, y := (pt.X*t.zoom+t.ox-x0)*k, (pt.Y*t.zoom+t.oy-y0)*k
		if i == 0 {
			r.MoveTo(x, y)
		} else {
			r.LineTo(x, y)
		}
	}
	r.ClosePath()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	c := rgbOf(s.Color, 1)
	a := min(max(s.Flow, 0), 1)
	r.Draw(img, img.Bounds(), image.NewUniform(color.NRGBA{c.R, c.G, c.B, uint8(a*255 + 0.5)}), image.Point{})
	p.ImageRegion(ui.NewBitmap(img), ui.Rect{W: float32(w), H: float32(h)},
		ui.Rect{X: x0, Y: y0, W: float32(w) / k, H: float32(h) / k})
}

// fillMax is the most pixels a side a fill is made at, at once.
const fillMax = 4096

// add appends the stroke s to draw at t: a fill draws what is batched
// first, then itself, so the order holds.
func (b *batch) add(p *ui.Painter, s *Stroke, t target) {
	if s.Brush == BrushFill {
		b.flush(p, t)
		drawFill(p, s, t)
		return
	}
	b.addStroke(s, t)
}

// paintFilling draws the shape being drawn, at t, lighter than it fills.
func (a *app) paintFilling(p *ui.Painter, t target) {
	if len(a.filling) < 2 {
		return
	}
	// Lighter than it fills, and outlined, dashed on white, so it reads as
	// not done yet over any drawing.
	path := fillPath(a.filling, t)
	p.FillPath(path, rgbOf(colorOf(a.color.Peek(), BrushFill), 0.28))
	p.StrokePath(path, 2, s.RGBA(255, 255, 255, 0.9))
	path.Dash(0, 4, 3)
	p.StrokePath(path, 1, lassoColor)
}
