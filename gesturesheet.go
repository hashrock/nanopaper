package main

import (
	"math"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

// gestureSheet is the paper and the strokes in one opaque picture, for two
// fingers turning and zooming the view: each frame then draws the picture
// once, turned and scaled, rather than work out the paper's grain and lay
// every tile over the whole screen, which takes an iPad two frames. The
// picture is unturned, at the zoom of the tiles, so it holds their very
// pixels, and reaches as far as turning the view about its middle does.
// Past it, zooming out or moving far, the paper and the tiles show as they
// did without it, only there.
type gestureSheet struct {
	cv    *ui.Canvas
	key   gestureKey
	world Rect    // what it shows, in world units
	zoom  float32 // its pixels per world unit
	draws int     // for tests
	off   bool    // for tests: paint without the picture
}

// gestureKey is what the picture depends on, but for the view.
type gestureKey struct {
	doc         *Document
	version     int
	w, h        int
	scale       float32
	accelerated bool
}

// gestureMax is the most pixels a side of the picture has.
const gestureMax = 4096

// showGesture paints the sheet over r from the picture while two fingers
// move the view, making it as they start, and reports whether it did.
func (a *app) showGesture(p *ui.Painter, r ui.Rect) bool {
	g := &a.cache.gesture
	if !a.two.on || g.off {
		return false
	}
	c := &a.cache
	sc := p.Scale()
	key := gestureKey{
		doc: a.doc, version: a.doc.version, accelerated: p.Accelerated(), scale: sc,
		w: int(math.Round(float64(r.W * sc))), h: int(math.Round(float64(r.H * sc))),
	}
	if key.w <= 0 || key.h <= 0 {
		return false
	}
	if c.zoom == 0 || len(c.tiles) == 0 || c.version != a.doc.version {
		// The drawing changed, as by undoing: the tiles draw anew first,
		// and the picture is made from them in the next frame.
		g.cv = nil
		a.canvas.Repaint()
		return false
	}
	if g.cv == nil || g.key != key || a.gestureFar(r) ||
		g.zoom < 0.7*min(a.view.Zoom*sc, c.zoom) {
		// The first of the gesture, or zoomed so far out that much shows past
		// it, or back in to where the tiles are finer.
		a.makeGesture(p, r, key)
	}
	c.hold = true
	// The tiles draw at the new zoom once it rests, as after a preview.
	if z := a.view.Zoom * sc; z != c.lastZoom {
		c.lastZoom, c.zoomedAt = z, p.Now()
	}
	a.paintTurned(p, r, func(box ui.Rect) { a.paintPast(p, box) })

	s, co := sincos(-a.angle)
	k := g.zoom / a.view.Zoom
	vals := gestureShader.NewValues()
	vals.Vec2(gestureFrom, (-a.view.TX/a.view.Zoom-g.world.X0)*g.zoom, (-a.view.TY/a.view.Zoom-g.world.Y0)*g.zoom).
		Vec2(gestureRight, co*k, s*k).Vec2(gestureDown, -s*k, co*k).Float(gesturePx, k/sc)
	gestureShader.Draw(p, r, shader.Options{Values: vals, Images: [4]*ui.Bitmap{g.cv.Bitmap()}})
	return true
}

// viewBox is the box about the canvas r in the unturned view.
func (a *app) viewBox(r ui.Rect) Rect {
	b := emptyRect()
	for _, c := range [4]ui.Point{{}, {X: r.W}, {Y: r.H}, {X: r.W, Y: r.H}} {
		u := a.unturn(c.X, c.Y)
		b = Rect{min(b.X0, u.X), min(b.Y0, u.Y), max(b.X1, u.X), max(b.Y1, u.Y)}
	}
	return b
}

// gestureFar says the view shows so much past the picture that making it
// again costs less than painting around it in the frames to come.
func (a *app) gestureFar(r ui.Rect) bool {
	const n = 8
	g, out := &a.cache.gesture, 0
	for j := range n {
		for i := range n {
			x, y := a.toWorld(r.W*(float32(i)+0.5)/n, r.H*(float32(j)+0.5)/n)
			if x < g.world.X0 || x > g.world.X1 || y < g.world.Y0 || y > g.world.Y1 {
				out++
			}
		}
	}
	return out > n*n*2/5
}

// makeGesture makes the picture about the view.
func (a *app) makeGesture(p *ui.Painter, r ui.Rect, key gestureKey) {
	c, g := &a.cache, &a.cache.gesture
	z := a.view.Zoom * key.scale
	// Turned about its middle, the canvas stays in a circle as wide as its
	// diagonal; in the picture's pixels, never finer than the tiles'.
	side := float32(math.Ceil(math.Hypot(float64(key.w), float64(key.h)))) + 8
	g.zoom = min(z, c.zoom)
	n := int(min(side, gestureMax))
	if g.zoom*side/z > float32(n) {
		g.zoom = z * float32(n) / side
	}
	wx, wy := a.toWorld(r.W/2, r.H/2)
	// Whole pixels, for the tiles' to be the picture's at the same zoom.
	ox := float32(math.Round(float64(float32(n)/2 - wx*g.zoom)))
	oy := float32(math.Round(float64(float32(n)/2 - wy*g.zoom)))
	g.world = Rect{-ox / g.zoom, -oy / g.zoom, (float32(n) - ox) / g.zoom, (float32(n) - oy) / g.zoom}
	g.key = key
	g.draws++
	if g.cv != nil {
		if w, _ := g.cv.Size(); w != n {
			g.cv = nil
		}
	}
	if g.cv == nil {
		g.cv = ui.NewCanvas(n, n)
	}
	v := View{TX: ox, TY: oy, Zoom: g.zoom}
	g.cv.Draw(p, func(cp *ui.Painter) {
		all := ui.Rect{W: float32(n), H: float32(n)}
		cp.Fill(all, paperColor, 0)
		turned := c.turned
		c.turned = false
		defer func() { c.turned = turned }()
		a.paintPaper(cp, all, v)
		c.preview(cp, all, a.doc, v.Zoom, v.TX, v.TY, 1)
	})
}

// paintPast paints the paper and the tiles over what of box, in the
// unturned view, is past the picture, and a little under its edges.
func (a *app) paintPast(p *ui.Painter, box ui.Rect) {
	c, w, sc := &a.cache, a.cache.gesture.world, p.Scale()
	v := a.view
	c.turned = a.angle != 0
	// The picture in box, on whole pixels inside its edges.
	in := func(x, d float32) float32 {
		return float32(math.Round(float64(x*sc))+float64(d)) / sc
	}
	x0 := min(max(box.X+in(w.X0*v.Zoom+v.TX, 3), box.X), box.X+box.W)
	x1 := max(min(box.X+in(w.X1*v.Zoom+v.TX, -3), box.X+box.W), x0)
	y0 := min(max(box.Y+in(w.Y0*v.Zoom+v.TY, 3), box.Y), box.Y+box.H)
	y1 := max(min(box.Y+in(w.Y1*v.Zoom+v.TY, -3), box.Y+box.H), y0)
	for _, s := range [4]ui.Rect{
		{X: box.X, Y: box.Y, W: box.W, H: y0 - box.Y},
		{X: box.X, Y: y1, W: box.W, H: box.Y + box.H - y1},
		{X: box.X, Y: y0, W: x0 - box.X, H: y1 - y0},
		{X: x1, Y: y0, W: box.X + box.W - x1, H: y1 - y0},
	} {
		if s.W <= 0 || s.H <= 0 {
			continue
		}
		u := v
		u.TX -= s.X - box.X
		u.TY -= s.Y - box.Y
		a.paintPaper(p, s, u)
		c.preview(p, s, a.doc, u.Zoom*sc, float32(math.Round(float64(u.TX*sc))), float32(math.Round(float64(u.TY*sc))), sc)
	}
}

// gestureShader draws the picture turned over the canvas, which is not
// turned itself: MyGo has less to work out for each pixel then.
var (
	gestureShader = shader.MustCompile(gestureSrc)
	gestureFrom   = gestureShader.Uniform("From")
	gestureRight  = gestureShader.Uniform("Right")
	gestureDown   = gestureShader.Uniform("Down")
	gesturePx     = gestureShader.Uniform("Px")
)

const gestureSrc = `package main

// From is the picture's pixel at the canvas's corner, Right and Down its
// pixels a DIP to the right and down, and Px its pixels a device pixel.
var From vec2
var Right vec2
var Down vec2
var Px float

func Fragment(dst vec4, pos vec2) vec4 {
	q := From + Right*pos.x + Down*pos.y
	size := image0Size()
	// How far inside the picture, in device pixels: its edge is soft.
	in := min(min(q.x, size.x-q.x), min(q.y, size.y-q.y)) / Px
	if in <= 0.0 {
		discard()
	}
	return image0Sample(clamp(q, vec2(0.5), size-0.5)) * clamp(in, 0.0, 1.0)
}
`
