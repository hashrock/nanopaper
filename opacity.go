package main

import (
	"math"
	"nanopaper/locales"
	"runtime"
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

// Opacity: a stroke has one, the color's it was drawn with, and a layer has
// one. Both are kept as what they take away (Fade, 0 for none), so a stroke
// or a layer made without is opaque.
//
// A stroke is even all along, however it crosses itself. Its segments each
// blend over those before, so it cannot be drawn faded where it goes: it is
// drawn whole, beside others, in a picture (an atlas), then shown from there,
// faded. A layer is drawn whole into a picture too, then shown faded. Where
// nothing is faded, all is drawn as it was without.
//
// Each picture holds one thing for as long as what shows it is kept: MyGo
// draws a canvas again from what it was told whenever its texture is gone,
// with the canvases it shows as they are then.

// opacityStep is what opacities are kept in: hundredths.
const opacityStep = 100

// fadeOf is the fade of an opacity of percent.
func fadeOf(percent float64) float32 {
	return float32(100-math.Round(min(max(percent, 0), 100))) / opacityStep
}

// percentOf is the opacity, of 100, of a fade.
func percentOf(fade float32) float64 {
	return math.Round(float64(1-fade) * opacityStep)
}

// layerFade is the fade of the layer id of ls; a layer since taken away is
// the first.
func layerFade(ls []Layer, id int) float32 {
	for _, l := range ls {
		if l.ID == id {
			return l.Fade
		}
	}
	if len(ls) > 0 {
		return ls[0].Fade
	}
	return 0
}

// faded reports whether any of strokes, on the layers ls, is not opaque.
func faded(strokes []*Stroke, ls []Layer) bool {
	for _, l := range ls {
		if l.Fade != 0 {
			return true
		}
	}
	for _, s := range strokes {
		if s.Fade != 0 {
			return true
		}
	}
	return false
}

// easel holds the canvases a plan draws in, to use again for the next one.
type easel struct {
	cvs []*ui.Canvas
	n   int
	px  int // pixels of the canvases in use
}

// take returns a canvas of at least w by h pixels.
func (e *easel) take(w, h int) *ui.Canvas {
	if e.n == len(e.cvs) {
		e.cvs = append(e.cvs, nil)
	}
	cv := e.cvs[e.n]
	if cv != nil {
		// Not one far larger, which would cost as much to clear.
		if cw, ch := cv.Size(); cw < w || ch < h || cw*ch > 4*w*h+1<<16 {
			cv = nil
		}
	}
	if cv == nil {
		up := func(v int) int { return (v + 127) &^ 127 }
		cv = ui.NewCanvas(up(w), up(h))
		e.cvs[e.n] = cv
	}
	e.n++
	cw, ch := cv.Size()
	e.px += cw * ch
	return cv
}

// begin starts a plan, and end lets go of what it did not take.
func (e *easel) begin() { e.n, e.px = 0, 0 }

func (e *easel) end() {
	clear(e.cvs[e.n:])
	e.cvs = e.cvs[:e.n]
}

// drop lets go of the canvases. MyGo frees their textures only once Go
// collects them, so many are collected at once.
func (e *easel) drop() {
	big := e.px > 1<<22
	*e = easel{}
	if big {
		go runtime.GC()
	}
}

// plan is how strokes draw at a target: steps in order, the pictures they
// show drawn already.
type plan struct {
	t     target
	steps []step
	// fill draws a filled shape, other than drawFill does.
	fill func(p *ui.Painter, s *Stroke, t target)
}

// step draws strokes as they are, or shows parts of the picture cv, scale
// of its pixels for each unit of the target.
type step struct {
	strokes []*Stroke
	cv      *ui.Canvas
	parts   []part
	scale   float32
}

// part is where part of a picture shows, at which of its pixels it is, and
// how much of it is left.
type part struct {
	dst   ui.Rect
	x, y  float32
	alpha float32
}

// planLimit is the most pixels the strokes faded take in a plan's atlases,
// unless it is told less: past it they are drawn smaller, and show scaled.
const planLimit = 48 << 20

// plan draws the pictures needed to draw strokes, on the layers ls, at t,
// and returns how to draw them: the same strokes in the same order. It is
// called out of any canvas's Draw. strokes is kept.
func (e *easel) plan(p *ui.Painter, strokes []*Stroke, ls []Layer, t target, limit int, fill func(*ui.Painter, *Stroke, target)) *plan {
	pl := &plan{t: t, fill: fill}
	for i := 0; i < len(strokes); {
		j := i + 1
		for j < len(strokes) && strokes[j].Layer == strokes[i].Layer {
			j++
		}
		run := strokes[i:j]
		i = j
		f := layerFade(ls, run[0].Layer)
		if f <= 0 {
			e.addStrokes(p, pl, run, limit)
			continue
		}
		if f >= 1 {
			continue
		}
		// The layer, drawn in a picture of what shows of it.
		b := emptyRect()
		for _, s := range run {
			b = Rect{min(b.X0, s.bounds.X0), min(b.Y0, s.bounds.Y0), max(b.X1, s.bounds.X1), max(b.Y1, s.bounds.Y1)}
		}
		px, ok := pixelBox(b, t)
		if !ok {
			continue
		}
		w, h := px.X1-px.X0, px.Y1-px.Y0
		in := &plan{t: insideOf(t, px, 1, 0, 0), fill: fill}
		e.addStrokes(p, in, run, limit)
		cv := e.take(int(w), int(h))
		cv.Draw(p, func(cp *ui.Painter) { in.show(cp) })
		pl.steps = append(pl.steps, step{cv: cv, scale: t.unitPx, parts: []part{{dst: unitsOf(px, t), alpha: 1 - f}}})
	}
	return pl
}

// pixelBox is the world box b at t in whole device pixels, with room for
// thin lines widened, inside the clip; false if none of it shows.
func pixelBox(b Rect, t target) (Rect, bool) {
	const pad = 3
	k := t.unitPx
	r := Rect{
		max(floor32((b.X0*t.zoom+t.ox)*k)-pad, floor32(t.clip.X0*k)),
		max(floor32((b.Y0*t.zoom+t.oy)*k)-pad, floor32(t.clip.Y0*k)),
		min(-floor32(-(b.X1*t.zoom+t.ox)*k)+pad, -floor32(-t.clip.X1*k)),
		min(-floor32(-(b.Y1*t.zoom+t.oy)*k)+pad, -floor32(-t.clip.Y1*k)),
	}
	return r, r.X1 > r.X0 && r.Y1 > r.Y0
}

// unitsOf is the box px of device pixels in t's units.
func unitsOf(px Rect, t target) ui.Rect {
	k := 1 / t.unitPx
	return ui.Rect{X: px.X0 * k, Y: px.Y0 * k, W: (px.X1 - px.X0) * k, H: (px.Y1 - px.Y0) * k}
}

// insideOf is t for a picture where its device pixels px, scaled by q, are
// at (x, y), and nothing draws around them.
func insideOf(t target, px Rect, q, x, y float32) target {
	k := t.unitPx
	return target{
		zoom: t.zoom * k * q, ox: (t.ox*k-px.X0)*q + x, oy: (t.oy*k-px.Y0)*q + y, unitPx: 1,
		clip:  Rect{x, y, x + ceil32((px.X1-px.X0)*q), y + ceil32((px.Y1-px.Y0)*q)},
		paper: t.paper, trim: true,
	}
}

func ceil32(v float32) float32 { return -floor32(-v) }

// atlasSide is the pixels a side an atlas has, but for a stroke larger.
const atlasSide = 2048

// atlas is a picture of strokes side by side.
type atlas struct {
	w, h    int
	x, y, r int // where the next goes, and how high its row is
	items   []atlasItem
	steps   []int // the steps that show it
}

type atlasItem struct {
	s *Stroke
	t target
}

// place finds room for w by h pixels, and a clear one about them.
func (at *atlas) place(w, h, side int) (x, y int, ok bool) {
	if at.x > 0 && at.x+w > max(side, at.w) {
		at.x, at.y, at.r = 0, at.y+at.r, 0
	}
	if len(at.items) > 0 && at.y+h > side {
		return 0, 0, false
	}
	x, y = at.x, at.y
	at.x += w + 1
	at.r = max(at.r, h+1)
	at.w, at.h = max(at.w, x+w), max(at.h, y+h)
	return x, y, true
}

// addStrokes adds the steps drawing strokes, all of one layer, to pl.
func (e *easel) addStrokes(p *ui.Painter, pl *plan, strokes []*Stroke, limit int) {
	t := pl.t
	// How large the strokes faded are, together.
	total, any := 0, false
	for _, s := range strokes {
		if s.Fade > 0 && s.Brush != BrushFill {
			s.ensure()
			if px, ok := pixelBox(s.bounds, t); ok {
				any = true
				total += int(px.X1-px.X0) * int(px.Y1-px.Y0)
			}
		}
	}
	if !any {
		pl.steps = append(pl.steps, step{strokes: strokes})
		return
	}
	if limit <= 0 {
		limit = planLimit
	}
	q := float32(1)
	for total > limit && q > 1.0/8 {
		q, total = q/2, total/4
	}
	side := min(atlasSide, max(256, int(1.2*math.Sqrt(float64(total)))))
	var atlases []*atlas
	from := 0
	for i, s := range strokes {
		if s.Fade <= 0 || s.Brush == BrushFill {
			continue
		}
		if i > from {
			pl.steps = append(pl.steps, step{strokes: strokes[from:i]})
		}
		from = i + 1
		px, ok := pixelBox(s.bounds, t)
		if !ok || s.Fade >= 1 {
			continue
		}
		w, h := int(ceil32((px.X1-px.X0)*q)), int(ceil32((px.Y1-px.Y0)*q))
		var at *atlas
		if len(atlases) > 0 {
			at = atlases[len(atlases)-1]
		}
		x, y, ok := 0, 0, false
		if at != nil {
			x, y, ok = at.place(w, h, side)
		}
		if !ok {
			at = &atlas{}
			atlases = append(atlases, at)
			x, y, _ = at.place(w, h, side)
		}
		at.items = append(at.items, atlasItem{s, insideOf(t, px, q, float32(x), float32(y))})
		pt := part{dst: unitsOf(px, t), x: float32(x), y: float32(y), alpha: 1 - s.Fade}
		if n := len(pl.steps); n > 0 && len(at.steps) > 0 && at.steps[len(at.steps)-1] == n-1 {
			pl.steps[n-1].parts = append(pl.steps[n-1].parts, pt)
			continue
		}
		at.steps = append(at.steps, len(pl.steps))
		pl.steps = append(pl.steps, step{parts: []part{pt}, scale: t.unitPx * q})
	}
	if from < len(strokes) {
		pl.steps = append(pl.steps, step{strokes: strokes[from:]})
	}
	for _, at := range atlases {
		cv := e.take(at.w, at.h)
		cv.Draw(p, func(cp *ui.Painter) {
			var b batch
			for _, it := range at.items {
				b.addStroke(it.s, it.t)
			}
			// All are at one zoom.
			b.flush(cp, at.items[0].t)
		})
		for _, i := range at.steps {
			pl.steps[i].cv = cv
		}
	}
}

// show draws the plan.
func (pl *plan) show(p *ui.Painter) {
	var b batch
	for _, st := range pl.steps {
		if st.cv != nil {
			b.flush(p, pl.t)
			drawParts(p, st.cv.Bitmap(), st.parts, st.scale)
			continue
		}
		for _, s := range st.strokes {
			if s.Brush == BrushFill && pl.fill != nil {
				b.flush(p, pl.t)
				pl.fill(p, s, pl.t)
				continue
			}
			b.add(p, s, pl.t)
		}
	}
	b.flush(p, pl.t)
}

// drawParts shows parts of bm, scale of its pixels a unit, in order.
func drawParts(p *ui.Painter, bm *ui.Bitmap, parts []part, scale float32) {
	vals := partShader.NewValues()
	vals.Float(partScale, scale)
	for len(parts) > 0 {
		n := min(len(parts), shader.MaxInstances)
		rects, data := make([]ui.Rect, n), make([]float32, 0, 5*n)
		for i, pt := range parts[:n] {
			rects[i] = pt.dst
			data = append(data, pt.x, pt.y, pt.dst.W*scale, pt.dst.H*scale, pt.alpha)
		}
		parts = parts[n:]
		partShader.DrawInstances(p, shader.Instances{Rects: rects, Data: data, Stride: 5},
			shader.Options{Values: vals, Images: [4]*ui.Bitmap{bm}})
	}
}

// partShader shows parts of a picture faded, one an instance. Data: the
// part's corner in the picture's pixels, its size in them, and its alpha.
var (
	partShader = shader.MustCompile(partSrc)
	partScale  = partShader.Uniform("Scale")
)

const partSrc = `package main

// Scale is the picture's pixels a DIP.
var Scale float

func Fragment(dst vec4, pos vec2) vec4 {
	at := vec2(instanceData(0), instanceData(1))
	size := vec2(instanceData(2), instanceData(3))
	return image0Sample(at+clamp(pos*Scale, vec2(0.5), max(size-0.5, vec2(0.5)))) * instanceData(4)
}
`

// liveSheet is the picture the stroke being drawn is drawn in when it is
// faded: drawn whole each frame, as it is without.
type liveSheet struct {
	cv *ui.Canvas
	s  *Stroke
	t  target // of the canvas's owner
	px Rect   // the device pixels it holds
}

// drawFaded draws the stroke being drawn, as draw does, alpha of it.
func (l *liveDraw) drawFaded(p *ui.Painter, s *Stroke, predicted []Point, t target, alpha float32) {
	if alpha <= 0 {
		return
	}
	b := s.bounds
	for _, q := range predicted {
		b.addCircle(q.X, q.Y, 2*s.Size)
	}
	need, ok := pixelBox(b, t)
	if !ok {
		return
	}
	sh := &l.sheet
	if sh.cv == nil || sh.s != s || sh.t != t || need.X0 < sh.px.X0 || need.Y0 < sh.px.Y0 || need.X1 > sh.px.X1 || need.Y1 > sh.px.Y1 {
		// Room for it to go on, for the picture not to be placed anew, and
		// its instances made anew, often.
		const room = 256
		all := Rect{floor32(t.clip.X0 * t.unitPx), floor32(t.clip.Y0 * t.unitPx), ceil32(t.clip.X1 * t.unitPx), ceil32(t.clip.Y1 * t.unitPx)}
		px := Rect{max(need.X0-room, all.X0), max(need.Y0-room, all.Y0), min(need.X1+room, all.X1), min(need.Y1+room, all.Y1)}
		w, h := int(px.X1-px.X0), int(px.Y1-px.Y0)
		cw, ch := 0, 0
		if sh.cv != nil {
			cw, ch = sh.cv.Size()
		}
		if cw < w || ch < h {
			// In large steps: one let go stays until Go collects it.
			up := func(v int) int { return (v + 1023) &^ 1023 }
			sh.cv = ui.NewCanvas(max(up(w), cw), max(up(h), ch))
		}
		sh.s, sh.t, sh.px = s, t, px
	}
	in := insideOf(t, sh.px, 1, 0, 0)
	sh.cv.Draw(p, func(cp *ui.Painter) { l.draw(cp, s, predicted, in) })
	drawParts(p, sh.cv.Bitmap(), []part{{dst: unitsOf(need, t), x: need.X0 - sh.px.X0, y: need.Y0 - sh.px.Y0, alpha: alpha}}, t.unitPx)
}

// --- Setting the opacities ---------------------------------------------------

// pickOpacity sets the opacity drawn with, saves it, and gives it to the
// strokes selected, undoably.
func (a *app) pickOpacity() {
	if a.dataDir != "" {
		saveSettings(a.dataDir, a.settingsNow())
	}
	f := fadeOf(a.opacity.Peek())
	a.restyleSelection(func(st *Stroke) bool {
		if st.Fade == f {
			return false
		}
		st.Fade = f
		return true
	})
}

// restyleSelection changes copies of the strokes selected by change, which
// reports whether it did, and puts them in their place, undoably.
func (a *app) restyleSelection(change func(*Stroke) bool) {
	if !a.sel.any() || a.sel.xf {
		return
	}
	changed := false
	out := make([]*Stroke, len(a.sel.idx))
	for n, j := range a.sel.idx {
		out[n] = a.doc.Strokes[j].transformed(1, 0, 0)
		if change(out[n]) {
			changed = true
		}
	}
	if !changed {
		return
	}
	a.setSelection(a.doc.Replace(a.sel.idx, out))
	a.afterChange()
}

// fadeLayer shows the layer drawn on at an opacity of percent, while its
// slider is dragged: it is one change once settleFade makes it.
func (a *app) fadeLayer(percent float64) {
	id, f := a.activeLayer(), fadeOf(percent)
	ls := append([]Layer(nil), a.doc.layerList()...)
	i := a.doc.layerAt(id)
	if ls[i].Fade == f {
		return
	}
	if a.fadeFrom == nil {
		a.fadeFrom = append([]Layer{}, ls...)
	}
	ls[i].Fade = f
	a.doc.showLayers(ls)
	a.canvas.Repaint()
}

// settleFade makes what fadeLayer showed a change, if it did.
func (a *app) settleFade() {
	from := a.fadeFrom
	if from == nil {
		return
	}
	a.fadeFrom = nil
	to := a.doc.Layers
	a.doc.showLayers(from)
	for i := range from {
		if from[i] != to[i] {
			a.changeLayers(to, nil)
			return
		}
	}
}

// liveFade is the fade f of what is being drawn, with its layer's.
func (a *app) liveFade(f float32) float32 {
	return 1 - (1-f)*(1-layerFade(a.doc.Layers, a.activeLayer()))
}

// opacityLeast is the least opacity to draw with, of 100.
const opacityLeast = 5

// opacitySlider is a row setting value, an opacity of 100 at least least,
// its slider named name: moving runs as it changes, unless nil, and done
// once it is let go, or changed by a key.
func (a *app) opacitySlider(value *ui.Signal[float64], name string, least float64, moving, done func()) ui.Element {
	return a.percentSlider(value, locales.Opacity(), name, 0, least, 100, moving, done)
}

// percentSlider is a row setting value, in percent from least to most, its
// slider named name and label, at least labelW wide, beside it: moving and done as opacitySlider's.
func (a *app) percentSlider(value *ui.Signal[float64], label, name string, labelW, least, most float64, moving, done func()) ui.Element {
	return ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
		ui.Text(label).Style(s.TextColor(inkSoft), s.FontSize(13), s.MinWidth(labelW))
		held := false
		ui.StepSlider(value, least, most, 1).Label(name).Style(s.Grow(1)).
			OnPress(func(down bool) {
				held = down
				if !down {
					done()
				}
			}).
			OnChange(func() {
				if moving != nil {
					moving()
				}
				if !held {
					done()
				}
			})
		ui.Text(func() string { return strconv.Itoa(int(math.Round(value.Get()))) + "%" }).
			Style(s.TextColor(ink), s.FontSize(13), tnum, s.Width(38), s.TextAlign(s.End))
	})
}
