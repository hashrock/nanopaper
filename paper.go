package main

import (
	_ "embed"
	"nanopaper/locales"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

// Paper is what a drawing is drawn on. Each drawing keeps its own, in its
// meta.json.
type Paper int

const (
	// PaperSketch is drawing paper, with a tooth the pencil catches on.
	PaperSketch Paper = 0
	// PaperFlyer is the back of a flyer: slick, the print on its other side
	// showing through.
	PaperFlyer Paper = 1

	paperCount = 2
)

// valid is k, or drawing paper for one a later version made.
func (k Paper) valid() Paper {
	if k < 0 || k >= paperCount {
		return PaperSketch
	}
	return k
}

func (k Paper) color() s.Color {
	if k == PaperFlyer {
		return s.RGB(249, 249, 247)
	}
	return paperColor
}

// tooth is how much of the grain the pencil catches on, of 1.
func (k Paper) tooth() float32 {
	if k == PaperFlyer {
		return 0.3
	}
	return 1
}

func paperNames() []string { return []string{locales.PaperSketch(), locales.PaperFlyer()} }

// The print on a flyer's other side, as seen through it: mirrored, and
// blurred by the paper. papers/flyer.html is what it is made from.
var (
	//go:embed papers/flyer.png
	flyerPNG    []byte
	flyerBitmap = mustBitmap(flyerPNG)
)

func mustBitmap(data []byte) *ui.Bitmap {
	bm, err := ui.DecodeBitmap(data)
	if err != nil {
		panic(err)
	}
	return bm
}

// flyerWidth is how wide a flyer is, in world units: they lie side by side
// over all of the canvas.
const flyerWidth = 900

var (
	flyerShader = shader.MustCompile(flyerSrc)
	flyerZoom   = flyerShader.Uniform("Zoom")
	flyerUnitPx = flyerShader.Uniform("UnitPx")
	flyerOffset = flyerShader.Uniform("Offset")
	flyerPaper  = flyerShader.Uniform("Paper")
	flyerWide   = flyerShader.Uniform("Width")
)

const flyerSrc = `package main

var Zoom float
var UnitPx float
// Offset is where world (0, 0) is, in target units from the rectangle's
// corner.
var Offset vec2
var Paper vec3
// Width is a flyer's, in world units.
var Width float

func Fragment(dst vec4, pos vec2) vec4 {
	size := image0Size()
	k := size.x / Width // the print's pixels a world unit
	ink := image0Sample(mod((pos-Offset)/Zoom*k, size)).rgb
	// Far out its pixels are finer than the display's: its mean, then,
	// rather than a shimmer.
	ink = mix(vec3(0.85, 0.72, 0.72), ink, smoothstep(0.15, 0.6, Zoom*UnitPx/k))
	// Little of its color: bright, it draws the eye from the drawing.
	ink = mix(vec3(dot(ink, vec3(0.3, 0.59, 0.11))), ink, 0.25)
	return vec4(Paper*mix(vec3(1), ink, 0.055), 1)
}
`

// draw paints the paper over r, where a GPU does, with world (0, 0) at
// (ox, oy) from its corner, at zoom units of p a world unit.
func (k Paper) draw(p *ui.Painter, r ui.Rect, ox, oy, zoom float32) {
	if p.Accelerated() {
		k.fill(p, r, ox, oy, zoom)
	}
}

func (k Paper) fill(p *ui.Painter, r ui.Rect, ox, oy, zoom float32) {
	if k == PaperFlyer {
		vals := flyerShader.NewValues()
		vals.Float(flyerZoom, zoom).Float(flyerUnitPx, p.Scale()).Float(flyerWide, flyerWidth).
			Vec2(flyerOffset, ox, oy).Color(flyerPaper, k.color())
		flyerShader.Draw(p, r, shader.Options{Values: vals, Images: [4]*ui.Bitmap{flyerBitmap}})
		return
	}
	vals := paperShader.NewValues()
	vals.Float(paperZoom, zoom).Float(paperUnitPx, p.Scale()).
		Vec2(paperOffset, ox, oy).Color(paperPaper, k.color())
	paperShader.Draw(p, r, shader.Options{Values: vals})
}

// setPaper puts the drawing shown on the paper k, and keeps that.
func (a *app) setPaper(k Paper) {
	if k = k.valid(); k == a.doc.Paper {
		return
	}
	a.doc.setPaper(k)
	a.canvas.Repaint()
	if a.current != "" {
		m := a.lib.meta(a.current)
		m.Paper = k
		a.lib.writeMeta(a.current, m)
		a.syncSoon()
	}
}

// setPaper changes the paper, on which the pencil's strokes all look
// otherwise.
func (d *Document) setPaper(k Paper) {
	d.Paper = k
	d.version++
	d.dirty, d.dirtyAll = nil, true
}
