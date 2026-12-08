package main

import (
	"fmt"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/render"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

// Exporting writes the strokes selected, or all of them, as a PNG on the
// paper, cropped to them with a margin: drawn offscreen (on the GPU where
// the render plugin has one, the CPU else), then handed to the system's
// save dialog (the Files picker on iPadOS).

const (
	exportScale  = 2    // pixels per world unit: as at 100% on a Retina display
	exportMax    = 8192 // the longest side, in pixels; larger exports scale down
	exportMargin = 16   // world units about the strokes
)

func (a *app) export() {
	if a.exporting.Peek() != "" || a.sel.xf {
		return
	}
	var src []*Stroke
	if a.sel.any() {
		for _, i := range a.sel.idx {
			src = append(src, a.doc.Strokes[i])
		}
	} else {
		for _, st := range a.doc.Strokes {
			if !st.deleted {
				src = append(src, st)
			}
		}
	}
	if len(src) == 0 {
		return
	}
	// Copies, built here: the export draws them on its own, while the
	// drawing goes on changing.
	strokes := make([]*Stroke, len(src))
	for i, st := range src {
		strokes[i] = &Stroke{Brush: st.Brush, Size: st.Size, Color: st.Color, Flow: st.Flow, Pts: st.Pts}
		strokes[i].build()
	}
	ctx := ui.Current()
	a.exporting.Set("書き出し中…")
	go func() {
		err := exportPNG(strokes)
		ctx.Post(func() {
			a.exporting.Set("")
			if err != nil {
				mygo.Dialog.Error("書き出せませんでした", err.Error())
			}
		})
	}()
}

// exportPNG draws strokes into a PNG and has the user save it.
func exportPNG(strokes []*Stroke) error {
	img, err := renderStrokes(strokes)
	if err != nil {
		return err
	}
	dir, err := mygo.App.Path(mygo.PathTemp)
	if err != nil {
		dir = os.TempDir()
	}
	name := "hashpaper-" + time.Now().Format("20060102-150405") + ".png"
	tmp := filepath.Join(dir, name)
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	defer os.Remove(tmp)
	if err := png.Encode(f, img); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	_, err = mygo.Dialog.SaveCopy(tmp, name)
	return err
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

// renderStrokes draws strokes on the paper, offscreen.
func renderStrokes(strokes []*Stroke) (*image.RGBA, error) {
	area, ppw := exportArea(strokes)
	w := int(math.Ceil(float64((area.X1 - area.X0) * ppw)))
	h := int(math.Ceil(float64((area.Y1 - area.Y0) * ppw)))
	if w <= 0 || h <= 0 {
		return nil, fmt.Errorf("nothing to export")
	}
	comp := render.Composition{
		Width: w, Height: h, FPS: 30, Frames: 1, Scale: 1,
		Background: paperColor,
		View: func(render.Frame) {
			ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Draw(func(p *ui.Painter, r ui.Rect) {
				// One DIP a pixel (Scale 1).
				ox, oy := -area.X0*ppw, -area.Y0*ppw
				if p.Accelerated() {
					vals := paperShader.NewValues()
					vals.Float(paperZoom, ppw).Float(paperUnitPx, p.Scale()).
						Vec2(paperOffset, ox, oy).Color(paperPaper, paperColor)
					paperShader.Draw(p, r, shader.Options{Values: vals})
				}
				t := target{zoom: ppw, ox: r.X + ox, oy: r.Y + oy, unitPx: p.Scale(), clip: Rect{r.X, r.Y, r.X + r.W, r.Y + r.H}}
				var b batch
				for _, st := range strokes {
					b.addStroke(st, t)
				}
				b.flush(p, t)
			})
		},
	}
	return render.Still(comp, 0, render.Options{})
}
