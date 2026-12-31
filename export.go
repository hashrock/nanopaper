package main

import (
	"archive/zip"
	"errors"
	"image"
	"image/draw"
	"image/png"
	"io"
	"math"
	"nanopaper/locales"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/render"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Exporting draws a rectangle of the drawing on the paper into a PNG,
// offscreen (on the GPU where the render plugin has one, the CPU else):
// what the canvas shows, the strokes selected or all of them, a page or
// the framing guide. One picture goes to the system's save dialog (the
// Files picker on iPadOS); the pages, numbered, into a folder chosen on
// desktops and to the share sheet on iPadOS, or as one zip of the same
// files, to the save dialog and the share sheet.

const (
	exportScale  = 2    // pixels per world unit for the strokes: as at 100% on Retina
	exportMax    = 8192 // the longest side, in pixels; larger exports scale down
	exportMargin = 16   // world units about the strokes
)

// exportSizes are the longest sides of pages, in pixels, Settings offers.
var exportSizes = []int{1024, 2048, 4096}

// Backdrop is what an export has behind the strokes.
type Backdrop int

const (
	// BackPaper is the paper as the canvas shows it.
	BackPaper Backdrop = 0
	// BackPlain is the paper's color alone.
	BackPlain Backdrop = 1
	// BackClear is nothing: a transparent PNG.
	BackClear Backdrop = 2

	backdropCount = 3
)

func backdropNames() []string {
	return []string{locales.BackPaper(), locales.BackPlain(), locales.BackClear()}
}

// exportJob is a picture to export: area of the world at ppw pixels a
// unit, with the strokes it shows, copied to draw away from the drawing.
type exportJob struct {
	area    Rect
	ppw     float32
	strokes []*Stroke
	paper   Paper
	back    Backdrop
	layers  []Layer // those the strokes are on
	name    string  // the file's name, without .png
}

// jobFor is the export of area at ppw.
func (a *app) jobFor(area Rect, ppw float32, name string) exportJob {
	if long := max(area.X1-area.X0, area.Y1-area.Y0) * ppw; long > exportMax {
		ppw *= exportMax / long
	}
	j := exportJob{area: area, ppw: ppw, paper: a.doc.Paper, layers: slices.Clone(a.doc.Layers), back: Backdrop(a.exportBack.Peek()), name: name}
	for _, st := range a.doc.ordered() {
		if len(st.Pts) == 0 || !st.bounds.Intersects(area) {
			continue
		}
		j.strokes = append(j.strokes, copyStroke(st))
	}
	return j
}

// copyStroke is a stroke as st, built, to draw while st changes.
func copyStroke(st *Stroke) *Stroke {
	c := &Stroke{Brush: st.Brush, Size: st.Size, Color: st.Color, Flow: st.Flow, Fade: st.Fade, Layer: st.Layer, Cut: st.Cut, Pts: st.Pts}
	c.build()
	return c
}

// export exports the strokes selected, or else all of them.
func (a *app) export() {
	if a.exporting.Peek() != "" || a.sel.xf {
		return
	}
	var src []*Stroke
	// In the order they draw: the selection's, as they are on its layer.
	in := map[*Stroke]bool{}
	for _, i := range a.sel.idx {
		in[a.doc.Strokes[i]] = true
	}
	for _, st := range a.doc.ordered() {
		if len(st.Pts) > 0 && (!a.sel.any() || in[st]) {
			src = append(src, st)
		}
	}
	if len(src) == 0 {
		return
	}
	strokes := make([]*Stroke, len(src))
	for i, st := range src {
		strokes[i] = copyStroke(st)
	}
	area, ppw := exportArea(strokes)
	a.runExport([]exportJob{{area: area, ppw: ppw, strokes: strokes, paper: a.doc.Paper, layers: slices.Clone(a.doc.Layers), back: Backdrop(a.exportBack.Peek()), name: "nanopaper"}}, false)
}

// exportScreen exports what the canvas shows, at the display's pixels.
func (a *app) exportScreen() {
	if a.exporting.Peek() != "" {
		return
	}
	c := a.canvas.Bounds()
	// The world the canvas shows, turned or not: the box about its corners.
	x0, y0 := float32(math.Inf(1)), float32(math.Inf(1))
	x1, y1 := float32(math.Inf(-1)), float32(math.Inf(-1))
	for _, p := range [4][2]float32{{0, 0}, {c.W, 0}, {0, c.H}, {c.W, c.H}} {
		x, y := a.toWorld(p[0], p[1])
		x0, y0, x1, y1 = min(x0, x), min(y0, y), max(x1, x), max(y1, y)
	}
	a.runExport([]exportJob{a.jobFor(Rect{x0, y0, x1, y1}, a.view.Zoom*max(a.unitPx, 1), "nanopaper")}, false)
}

// runExport draws jobs and saves them, on a goroutine: one picture, or
// many, numbered, as pages.
func (a *app) runExport(jobs []exportJob, many bool) {
	if many {
		a.runSave(jobs, exportMany)
		return
	}
	a.runSave(jobs, func(jobs []exportJob, _ func(int)) error { return exportOne(jobs[0]) })
}

// runSave runs save on jobs, on a goroutine; save calls progress with the
// number of each as it begins it.
func (a *app) runSave(jobs []exportJob, save func(jobs []exportJob, progress func(int)) error) {
	if a.exporting.Peek() != "" || len(jobs) == 0 {
		return
	}
	ctx := ui.Current()
	a.exportWork(func() error {
		return save(jobs, func(i int) {
			ctx.Post(func() { a.exporting.Set(locales.ExportingProgress(i, len(jobs))) })
		})
	})
}

// exportWork runs work, an export, on a goroutine, the button saying so
// meanwhile, and tells of its error.
func (a *app) exportWork(work func() error) {
	ctx := ui.Current()
	a.exporting.Set(locales.Exporting())
	if a.picturesHeld {
		return
	}
	go func() {
		err := work()
		ctx.Post(func() {
			a.exporting.Set("")
			if err != nil {
				mygo.Dialog.Error(locales.ExportFailed(), err.Error())
			}
		})
	}()
}

func stamp() string { return time.Now().Format("20060102-150405") }

func tempDir() string {
	if dir, err := mygo.App.Path(mygo.PathTemp); err == nil {
		return dir
	}
	return os.TempDir()
}

// exportOne draws j into a PNG and has the user save it.
func exportOne(j exportJob) error {
	name := j.name + "-" + stamp() + ".png"
	tmp := filepath.Join(tempDir(), name)
	if err := writeJob(j, tmp); err != nil {
		return err
	}
	defer os.Remove(tmp)
	_, err := mygo.Dialog.SaveCopy(tmp, name)
	return err
}

// exportMany draws jobs into PNGs: into a folder the user chooses, or on
// iPadOS, whose apps have no such folders, to the share sheet (Save to
// Files, Photos…).
func exportMany(jobs []exportJob, progress func(int)) error {
	share := runtime.GOOS == "ios" || runtime.GOOS == "android"
	var dir string
	if share {
		dir = filepath.Join(tempDir(), "pages-"+stamp())
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	} else {
		dirs, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Title: locales.ExportFolder(), ButtonLabel: locales.ExportHere(),
			Directory: true, CreateDirectories: true,
		})
		if err != nil || len(dirs) == 0 {
			return err
		}
		dir = dirs[0]
	}
	paths := make([]string, len(jobs))
	for i, j := range jobs {
		progress(i + 1)
		paths[i] = filepath.Join(dir, j.name+".png")
		if err := writeJob(j, paths[i]); err != nil {
			return err
		}
	}
	if share {
		return mygo.Share(mygo.ShareOptions{Files: paths})
	}
	return nil
}

// exportZip draws jobs into one zip, named after the drawing, and has the
// user save it, or on iPadOS share it. Tests of the controls replace it.
var exportZip = func(drawing string, jobs []exportJob, progress func(int)) error {
	name := zipName(drawing)
	tmp := filepath.Join(tempDir(), name)
	if err := writeZip(jobs, tmp, progress); err != nil {
		return err
	}
	return handOver(tmp, name)
}

// zipName is the file name of a zip of drawing's pages.
func zipName(drawing string) string { return fileName(drawing, ".zip") }

// fileName is the name of a file of drawing: the drawing's name without what
// file systems refuse, the time and ext.
func fileName(drawing, ext string) string {
	const maxName = 180 // bytes, of the 255 a file's name has
	name := strings.Map(func(r rune) rune {
		if r < ' ' || r == 0x7f || strings.ContainsRune(`/\:*?"<>|`, r) {
			return '-'
		}
		return r
	}, drawing)
	if len(name) > maxName {
		n := maxName
		for !utf8.RuneStart(name[n]) {
			n--
		}
		name = name[:n]
	}
	name = strings.Trim(name, " .")
	if name == "" {
		name = "nanopaper"
	}
	return name + "-" + stamp() + ext
}

// writeZip draws jobs into the zip at path, in their order, each named as
// exportMany names its file; it leaves no file when it fails.
func writeZip(jobs []exportJob, path string, progress func(int)) (err error) {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer func() {
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			os.Remove(path)
		}
	}()
	z := zip.NewWriter(f)
	for i, j := range jobs {
		progress(i + 1)
		// Stored: a PNG is compressed already.
		w, err := z.CreateHeader(&zip.FileHeader{Name: j.name + ".png", Method: zip.Store, Modified: time.Now()})
		if err != nil {
			return err
		}
		if err := drawJob(j, w); err != nil {
			return err
		}
	}
	return z.Close()
}

func writeJob(j exportJob, path string) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	if err := drawJob(j, f); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// drawJob draws j into w as a PNG.
func drawJob(j exportJob, w io.Writer) error {
	img, err := renderOn(j.strokes, j.area, j.ppw, j.paper, j.back, j.layers)
	if err != nil {
		return err
	}
	return png.Encode(w, img)
}

// exportArea returns the world rectangle an export of strokes shows and
// its pixels per world unit.
func exportArea(strokes []*Stroke) (Rect, float32) {
	b := emptyRect()
	for _, st := range strokes {
		b = Rect{min(b.X0, st.bounds.X0), min(b.Y0, st.bounds.Y0), max(b.X1, st.bounds.X1), max(b.Y1, st.bounds.Y1)}
	}
	b = Rect{b.X0 - exportMargin, b.Y0 - exportMargin, b.X1 + exportMargin, b.Y1 + exportMargin}
	ppw := float32(exportScale)
	if long := max(b.X1-b.X0, b.Y1-b.Y0) * ppw; long > exportMax {
		ppw *= exportMax / long
	}
	return b, ppw
}

// renderStrokes draws strokes on the paper, cropped to them.
func renderStrokes(strokes []*Stroke) (*image.RGBA, error) {
	area, ppw := exportArea(strokes)
	return renderArea(strokes, area, ppw, PaperSketch)
}

// renderArea draws strokes on the paper: area of the world, at ppw pixels
// a unit, offscreen. layers are those the strokes are on.
func renderArea(strokes []*Stroke, area Rect, ppw float32, paper Paper, layers ...Layer) (*image.RGBA, error) {
	return renderOn(strokes, area, ppw, paper, BackPaper, layers)
}

// renderOn is renderArea with back behind the strokes, which look as they
// do on the paper.
func renderOn(strokes []*Stroke, area Rect, ppw float32, paper Paper, back Backdrop, layers []Layer) (*image.RGBA, error) {
	w := int(math.Ceil(float64((area.X1 - area.X0) * ppw)))
	h := int(math.Ceil(float64((area.Y1 - area.Y0) * ppw)))
	if w <= 0 || h <= 0 {
		return nil, errors.New(locales.NothingToExport())
	}
	if (w > exportCell || h > exportCell) && faded(strokes, layers) {
		// In parts: what is faded takes pictures of its own, as large, and
		// all of one part's are let go before the next.
		out := image.NewRGBA(image.Rect(0, 0, w, h))
		for y := 0; y < h; y += exportCell {
			for x := 0; x < w; x += exportCell {
				cw, ch := min(exportCell, w-x), min(exportCell, h-y)
				img, err := renderPart(strokes, area, ppw, paper, back, layers, x, y, cw, ch)
				if err != nil {
					return nil, err
				}
				draw.Draw(out, image.Rect(x, y, x+cw, y+ch), img, img.Bounds().Min, draw.Src)
				runtime.GC()
			}
		}
		return out, nil
	}
	return renderPart(strokes, area, ppw, paper, back, layers, 0, 0, w, h)
}

// exportCell is the most pixels a side of a picture with anything faded is
// drawn in at once.
const exportCell = 2048

// renderPart is the w by h pixels at (x, y) of what renderArea draws.
func renderPart(strokes []*Stroke, area Rect, ppw float32, paper Paper, back Backdrop, layers []Layer, x, y, w, h int) (*image.RGBA, error) {
	comp := render.Composition{
		Width: w, Height: h, FPS: 30, Frames: 1, Scale: 1,
		Background: paper.color(), Transparent: back == BackClear,
		View: func(render.Frame) {
			ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Draw(func(p *ui.Painter, r ui.Rect) {
				// One DIP a pixel (Scale 1).
				ox, oy := -area.X0*ppw-float32(x), -area.Y0*ppw-float32(y)
				if back == BackPaper {
					// Not draw: offscreen, MyGo's Accelerated is false on
					// a GPU too.
					paper.fill(p, r, ox, oy, ppw)
				}
				t := target{zoom: ppw, ox: r.X + ox, oy: r.Y + oy, unitPx: p.Scale(), clip: Rect{r.X, r.Y, r.X + r.W, r.Y + r.H}, paper: paper}
				var e easel
				e.plan(p, strokes, layers, t, 0, nil).show(p)
			})
		},
	}
	img, err := render.Still(comp, 0, render.Options{})
	return img, err
}
