package main

import (
	"encoding/json"
	"hash/fnv"
	"math"
	"os"
	"reflect"
	"testing"

	"github.com/egoist/mygo/ui"
)

// routes reads, from the display list of a Tester's last frame, how each
// thing on it is drawn on Metal (specs/render.qnt has why each is slow):
//
//   - general: under a transform, by the whole of MyGo's shader
//     (internal/gpu classOf), which takes a shape several times as long;
//   - mask: a path's coverage, drawn on the CPU, that no frame before had;
//   - bitmap: an image made on the CPU this frame;
//   - layers: a shader of ours (package ui/shader), or an image.
//
// The display list is not MyGo's to tell: it is read by reflection, and a
// field renamed there panics here.
type routes struct {
	scr float64 // the canvas, in pixels
	// Pixels, of what the frame shows.
	general, mask, bitmap, layers float64
}

// routeWatch remembers what the frames before drew, to tell what is new.
type routeWatch struct {
	masks  map[uint64]bool
	images map[uint64]bool
}

func (w *routeWatch) read(tt *ui.Tester) (r routes) {
	if w.masks == nil {
		w.masks, w.images = map[uint64]bool{}, map[uint64]bool{}
	}
	sc := reflect.ValueOf(tt).Elem().FieldByName("h").Elem().FieldByName("last").Elem()
	fw, fh := float64(sc.FieldByName("Width").Int()), float64(sc.FieldByName("Height").Int())
	r.scr = fw * fh
	w.scene(sc, &r, fw, fh)
	return r
}

func (w *routeWatch) scene(sc reflect.Value, r *routes, fw, fh float64) {
	ops, glyphs := sc.FieldByName("Ops"), sc.FieldByName("Glyphs")
	for i := range ops.Len() {
		op := ops.Index(i)
		xf := op.FieldByName("Transform")
		set := xf.FieldByName("Set").Bool()
		shown := func(x, y, w, h float64) float64 { return shownArea(xf, set, x, y, w, h, fw, fh) }
		rc := op.FieldByName("Rect")
		f := func(v reflect.Value, n string) float64 { return v.FieldByName(n).Float() }
		area := shown(f(rc, "X"), f(rc, "Y"), f(rc, "W"), f(rc, "H"))
		switch op.FieldByName("Kind").Uint() {
		case opGlyphs:
			for k := op.FieldByName("Start").Int(); k < op.FieldByName("End").Int(); k++ {
				g := glyphs.Index(int(k))
				area := shown(f(g, "X"), f(g, "Y"), f(g, "W"), f(g, "H"))
				if set {
					r.general += area
				}
				// All of a mask is made, shown or not.
				if a := f(g, "W") * f(g, "H"); g.FieldByName("Shape").Bool() && a > 1e4 {
					if key := maskSum(sc.FieldByName("MaskAtlas").Elem(), g); !w.masks[key] {
						w.masks[key] = true
						r.mask += a
					}
				}
			}
		case opEffect:
			fx := sc.FieldByName("Effects").Index(int(op.FieldByName("Start").Int()))
			for k := range fx.FieldByName("Images").Len() {
				r.bitmap += w.made(fx.FieldByName("Images").Index(k))
			}
			q, n := fx.FieldByName("Instances"), int(fx.FieldByName("InstanceWords").Int())
			if q.Len() == 0 {
				r.layers += area
			}
			for k := 0; k < q.Len(); k += n {
				at := func(i int) float64 { return float64(math.Float32frombits(uint32(q.Index(k + i).Uint()))) }
				r.layers += shown(at(0), at(1), at(2), at(3))
			}
		case opImage:
			if set {
				r.general += area
			}
			r.bitmap += w.made(op.FieldByName("Image"))
			r.layers += area
		case opFill, opShadow:
			if set {
				r.general += area
			}
		}
	}
}

// made is how many pixels the image img has, if made on the CPU (not a
// canvas) and no frame before showed it.
func (w *routeWatch) made(img reflect.Value) float64 {
	if img.IsNil() || !img.Elem().FieldByName("Scene").IsNil() {
		return 0
	}
	id := img.Elem().FieldByName("id").Uint()
	if w.images[id] {
		return 0
	}
	w.images[id] = true
	return float64(img.Elem().FieldByName("W").Int() * img.Elem().FieldByName("H").Int())
}

// maskSum is a hash of the pixels of the glyph g of the atlas.
func maskSum(atlas, g reflect.Value) uint64 {
	n := func(s string) int { return int(g.FieldByName(s).Uint()) }
	pix, stride := atlas.FieldByName("Pix").Bytes(), int(atlas.FieldByName("W").Int())
	h := fnv.New64a()
	for y := n("V"); y < n("V")+n("VH"); y++ {
		h.Write(pix[y*stride+n("U"):][:n("UW")])
	}
	return h.Sum64()
}

const (
	opFill   = 0
	opShadow = 1
	opGlyphs = 2
	opImage  = 3
	opEffect = 6
)

// shownArea is how many pixels of the rectangle, under xf, the frame shows:
// sampled, 64 a side.
func shownArea(xf reflect.Value, set bool, x, y, w, h, fw, fh float64) float64 {
	if w <= 0 || h <= 0 {
		return 0
	}
	if !set {
		return max(min(x+w, fw)-max(x, 0), 0) * max(min(y+h, fh)-max(y, 0), 0)
	}
	v := func(n string) float64 { return xf.FieldByName(n).Float() }
	a, b, c, d, tx, ty := v("A"), v("B"), v("C"), v("D"), v("X"), v("Y")
	in := 0
	const n = 64
	for i := range n {
		for j := range n {
			px, py := x+w*(float64(i)+0.5)/n, y+h*(float64(j)+0.5)/n
			qx, qy := a*px+c*py+tx, b*px+d*py+ty
			if qx >= 0 && qx < fw && qy >= 0 && qy < fh {
				in++
			}
		}
	}
	return w * h * math.Abs(a*d-b*c) * float64(in) / (n * n)
}

// TestRoutes replays traces of specs/routes.qnt on the app: no frame takes
// a slow way over much of the canvas that the model does not say it does.
//
// ROUTES has it replay others: those of a model of the app as it was, on
// the app as it was, for which it also has to find what the model does.
func TestRoutes(t *testing.T) {
	file := os.Getenv("ROUTES")
	if file == "" {
		file = "testdata/routes.json"
	}
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var traces [][]struct {
		Act           string
		General, Made bool
		Layers        int
	}
	if err := json.Unmarshal(data, &traces); err != nil {
		t.Fatal(err)
	}
	const large = 0.05 // of the canvas
	acts := map[string]int{}
	slow := 0
	for n, trace := range traces {
		h := newHand(t)
		var w routeWatch
		w.read(h.tt)
		for i, st := range trace {
			acts[st.Act]++
			h.do(st.Act)
			h.a.canvas.Repaint()
			h.tt.Frame()
			r := w.read(h.tt)
			general, made := r.general/r.scr > large, (r.mask+r.bitmap)/r.scr > large
			switch st.Act {
			case "grab", "grabCorner":
				// A shape moved is made as it is taken, once.
				made = false
			case "move", "turn", "turnZoom", "upright", "uprightZoom", "zoom", "panBy":
			default:
				// The app as it was makes what comes to show, too, once.
				made = made && file == "testdata/routes.json"
			}
			if general && !st.General || made && !st.Made {
				t.Errorf("trace %d, step %d, %s: general %.0f%%, made on the CPU %.0f%% of the canvas",
					n, i, st.Act, 100*r.general/r.scr, 100*(r.mask+r.bitmap)/r.scr)
			}
			if st.General && general || st.Made && made {
				slow++
			}
			if l := r.layers / r.scr; l > float64(st.Layers)+0.2 && !h.a.sel.xf {
				t.Errorf("trace %d, step %d, %s: %.1f layers, the model has %d", n, i, st.Act, l, st.Layers)
			}
			// The model's view moves in each of these, and an outline is as
			// large as what it is about: found here too.
			switch st.Act {
			case "zoom", "turnZoom", "uprightZoom":
				if st.Made && !made {
					t.Errorf("trace %d, step %d, %s: the model makes something large, the app %.0f%%", n, i, st.Act, 100*(r.mask+r.bitmap)/r.scr)
				}
			}
			switch st.Act {
			case "turn", "turnZoom", "zoom", "panBy":
				if st.General && !general {
					t.Errorf("trace %d, step %d, %s: the model draws something large turned, the app %.0f%%", n, i, st.Act, 100*r.general/r.scr)
				}
			}
		}
	}
	for _, act := range []string{"draw", "erase", "fill", "lasso", "grab", "grabCorner", "dragPage", "fingers", "pan", "move",
		"turn", "turnZoom", "upright", "uprightZoom", "zoom", "panBy", "lift", "liftNone", "liftPick",
		"edit", "done", "addPage", "deletePage", "setPreview"} {
		if acts[act] == 0 {
			t.Errorf("no trace has %s", act)
		}
	}
	t.Logf("%d traces; frames taking a slow way: %d", len(traces), slow)
}

// hand does on the app what the model's actions say.
type hand struct {
	t      *testing.T
	a      *app
	tt     *ui.Tester
	n      int // moves of the hand so far
	at     ui.Point
	dir, r float64 // the fingers': from the first to the second, and how far
}

func newHand(t *testing.T) *hand {
	a := newApp()
	tt := ui.NewTester(a.layout, 1366, 1024)
	tt.SetScale(2)
	for i := range 6 {
		st := &Stroke{Brush: BrushInk, Size: 4, Flow: 1}
		for k := range 40 {
			st.Pts = append(st.Pts, Point{X: 250 + float32(k)*22, Y: 200 + float32(i)*110 + float32(k%7)*4, Pressure: 0.7})
		}
		a.doc.Add(st)
	}
	a.canvas.Repaint()
	tt.Frame()
	tt.Frame()
	return &hand{t: t, a: a, tt: tt}
}

// ring is the i-th corner of a shape about most of the canvas.
func (h *hand) ring(i int) ui.Point {
	s, c := math.Sincos(float64(i) * 0.9)
	return h.a.unturn(683+450*float32(c), 512+380*float32(s))
}

// fingers puts two fingers where they turn the view to angle t and zoom it
// by k from as they went down, a little on from where they were.
func (h *hand) fingers(t, k float64) {
	h.n++
	s, c := math.Sincos(h.dir + t)
	x, y := 683+float64(h.n%5)*3, 512+float64(h.n%3)*4
	h.r *= k
	h.a.twoFingers([2]int{1, 2}, [2]ui.Point{
		{X: float32(x - h.r*c), Y: float32(y - h.r*s)}, {X: float32(x + h.r*c), Y: float32(y + h.r*s)},
	})
}

func (h *hand) do(act string) {
	a := h.a
	turned := func() float64 {
		if t := float64(a.angle) + 0.13; t < 1.3 {
			return t
		}
		return 0.2
	}
	zoomed := func() float64 {
		if a.view.Zoom > 1.1 {
			return 0.95
		}
		return 1.05
	}
	switch act {
	case "init":
	case "draw", "erase", "fill", "lasso":
		a.tool.Set(int(map[string]Tool{"draw": ToolPencil, "erase": ToolEraser, "fill": ToolFill, "lasso": ToolSelect}[act]))
		h.n, h.at = 0, h.ring(0)
		if act == "erase" {
			h.at = ui.Point{X: -9000, Y: -9000} // where nothing is
		}
		if act == "lasso" {
			a.clearSelection()
			a.sel.lasso = []ui.Point{h.at} // selBegin, off the pages' tabs
			return
		}
		a.begin(h.at, 0.5)
	case "grab", "grabCorner":
		x0, y0, x1, y1 := a.selBox()
		h.n, h.at = 0, ui.Point{X: x0*0.6 + x1*0.4, Y: y0*0.6 + y1*0.4}
		if act == "grabCorner" {
			h.at = ui.Point{X: x1, Y: y1}
		}
		a.selBegin(h.at)
		if !a.sel.xf || a.sel.scaling != (act == "grabCorner") {
			h.t.Fatal("the selection was not taken")
		}
	case "dragPage":
		x0, y0, x1, y1 := a.boardScreen(a.doc.Boards[len(a.doc.Boards)-1])
		h.n, h.at = 0, ui.Point{X: (2*x0 + x1) / 3, Y: (2*y0 + y1) / 3}
		a.begin(h.at, 0.5)
		if !a.bd.on || a.bd.hit.i < 0 {
			h.t.Fatal("no page was taken")
		}
	case "move":
		h.n++
		switch {
		case a.filling != nil || a.sel.lasso != nil:
			h.at = h.ring(h.n)
		case h.n%2 == 0:
			h.at = ui.Point{X: h.at.X - 7.3, Y: h.at.Y - 5.7}
		default:
			h.at = ui.Point{X: h.at.X + 9.1, Y: h.at.Y + 8.2}
		}
		a.move(h.at, 0.5)
	case "fingers":
		a.fingerOnCanvas = true
		h.dir, h.r = 0.3-float64(a.angle), 200
		h.fingers(float64(a.angle), 1)
		if !a.two.on {
			h.t.Fatal("the fingers do not hold the view")
		}
	case "turn":
		h.fingers(turned(), 1)
	case "turnZoom":
		h.fingers(turned(), zoomed())
	case "upright":
		h.fingers(0, 1)
	case "uprightZoom":
		h.fingers(0, zoomed())
	case "zoom":
		h.fingers(float64(a.angle), zoomed())
	case "pan":
		h.n = 0
	case "panBy":
		h.n++
		a.panBy(5-10*float32(h.n%2), 3-6*float32(h.n%2))
	case "lift", "liftPick", "liftNone":
		switch {
		case a.two.on:
			a.fingers(nil)
		case a.filling != nil:
			for range 7 {
				h.do("move")
			}
			n := len(a.doc.Strokes)
			a.end(h.at, false)
			if len(a.doc.Strokes) == n {
				h.t.Fatal("nothing was filled")
			}
		case act == "liftNone":
			a.end(h.at, true)
		case act == "liftPick":
			a.sel.lasso = nil
			a.selectAll()
		case a.cur != nil || a.erasing != nil || a.sel.xf || a.bd.on:
			a.end(h.at, false)
		}
	case "edit":
		a.startBoards()
	case "done":
		a.stopBoards()
	case "addPage":
		a.addBoard()
	case "deletePage":
		a.deletePage(a.boardSel.Peek())
	case "setPreview":
		a.pagePreview.Set(!a.pagePreview.Peek())
	default:
		h.t.Fatalf("no action %s", act)
	}
	// As the model has it.
	if act == "turn" || act == "turnZoom" {
		if a.angle == 0 {
			h.t.Fatal("not turned")
		}
	} else if act == "upright" || act == "uprightZoom" {
		if a.angle != 0 {
			h.t.Fatal("not upright")
		}
	}
}
