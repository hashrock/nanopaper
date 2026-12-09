package main

import (
	"hashpaper/locales"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The colors to draw with: a palette, in the size's popover. The first is
// the ink's black, a little lighter for the pencil, as before there were
// colors.

var palette = [][3]uint8{
	{33, 33, 38}, {112, 112, 118}, {176, 176, 180}, {255, 255, 255},
	{214, 58, 48}, {238, 132, 44}, {242, 196, 48}, {96, 168, 72},
	{38, 140, 150}, {48, 98, 206}, {124, 78, 188}, {228, 112, 160},
	{132, 88, 56}, {238, 200, 168}, {150, 198, 238}, {34, 46, 96},
}

// colorOf returns the palette's color i, as a stroke's, for the brush b.
func colorOf(i int, b Brush) [3]float32 {
	if i <= 0 || i >= len(palette) {
		if b == BrushPencil || b == BrushPencilSmooth {
			return [3]float32{0.13, 0.13, 0.15}
		}
		return [3]float32{0.05, 0.05, 0.08}
	}
	c := palette[i]
	return [3]float32{float32(c[0]) / 255, float32(c[1]) / 255, float32(c[2]) / 255}
}

// rgbOf is a stroke's color c, at alpha.
func rgbOf(c [3]float32, alpha float32) s.Color {
	b := func(v float32) uint8 { return uint8(min(max(v, 0), 1)*255 + 0.5) }
	return s.RGBA(b(c[0]), b(c[1]), b(c[2]), alpha)
}

// swatchColor is the palette's color i, as it shows.
func swatchColor(i int) s.Color {
	c := palette[i]
	return s.RGB(c[0], c[1], c[2])
}

// paletteGrid shows the palette, the color drawn with checked. Picking one
// with strokes selected colors them too.
func (a *app) paletteGrid() {
	ui.Column().Style(s.Gap(8)).Children(func() {
		for row := 0; row < len(palette); row += 8 {
			ui.Row().Style(s.Gap(8), s.Justify(s.SpaceBetween)).Children(func() {
				for i := row; i < min(row+8, len(palette)); i++ {
					ui.Button("").Label(locales.ColorN(i+1)).Style(
						s.Width(24), s.Height(24), s.Padding(0), s.Radius(99),
						s.Background(swatchColor(i)),
						s.BorderWidth(1), s.BorderColor(s.RGBA(0, 0, 0, 0.12)),
						s.Hover(s.Background(swatchColor(i)), s.BorderColor(s.RGBA(0, 0, 0, 0.3))),
						s.Pressed(s.Background(swatchColor(i))),
						// Chosen: a white gap, then a thin dark ring.
						s.Checked(s.Background(swatchColor(i)), s.BorderWidth(2), s.BorderColor(s.RGB(255, 255, 255)),
							s.Shadow(s.BoxShadow{Spread: 1.5, Color: ink})),
					).Checked(func() bool { return a.color.Get() == i }).
						OnClick(func() { a.pickColor(i) })
				}
			})
		}
	})
}

// pickColor draws with the palette's color i, and colors the strokes
// selected with it, undoably.
func (a *app) pickColor(i int) {
	a.color.Set(i)
	if a.dataDir != "" {
		saveSettings(a.dataDir, a.settingsNow())
	}
	if !a.sel.any() || a.sel.xf {
		return
	}
	recolored := make([]*Stroke, len(a.sel.idx))
	for n, j := range a.sel.idx {
		st := a.doc.Strokes[j]
		c := st.transformed(1, 0, 0)
		c.Color = colorOf(i, st.Brush)
		recolored[n] = c
	}
	added := a.doc.Replace(a.sel.idx, recolored)
	a.setSelection(added)
	a.afterChange()
}
