package main

import (
	_ "embed"
	"nanopaper/locales"
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The colors to draw with, in the size's popover: a palette, one for all
// drawings, which starts as the standard one and which the user adds to and
// takes from. Any color is made there (mixer.go) or taken from the drawing
// (pick.go), and drawn with whether the palette has it or not.

var (
	//go:embed icons/palette.svg
	mixSVG []byte
	//go:embed icons/pipette.svg
	pipetteSVG []byte

	iconMix     = ui.MustParseSVG(mixSVG)
	iconPipette = ui.MustParseSVG(pipetteSVG)
)

// paletteMost is the most colors in the palette: five rows.
const paletteMost = 40

// standard is the palette to start with. The first is the ink's black.
var standard = [][3]uint8{
	{33, 33, 38}, {112, 112, 118}, {176, 176, 180}, {255, 255, 255},
	{214, 58, 48}, {238, 132, 44}, {242, 196, 48}, {96, 168, 72},
	{38, 140, 150}, {48, 98, 206}, {124, 78, 188}, {228, 112, 160},
	{132, 88, 56}, {238, 200, 168}, {150, 198, 238}, {34, 46, 96},
}

// strokeColor is the color c as a stroke's, of the brush b: the ink's black
// is a little darker than it shows, and lighter for the pencil, as before
// there were colors.
func strokeColor(c [3]uint8, b Brush) [3]float32 {
	if c == standard[0] {
		if is, _, _ := b.pencil(); is {
			return [3]float32{0.13, 0.13, 0.15}
		}
		return [3]float32{0.05, 0.05, 0.08}
	}
	return [3]float32{float32(c[0]) / 255, float32(c[1]) / 255, float32(c[2]) / 255}
}

// colorOf is strokeColor back.
func colorOf(st *Stroke) [3]uint8 {
	if st.Color == strokeColor(standard[0], st.Brush) {
		return standard[0]
	}
	c := rgbOf(st.Color, 1)
	return [3]uint8{c.R, c.G, c.B}
}

// rgbOf is a stroke's color c, at alpha.
func rgbOf(c [3]float32, alpha float32) s.Color {
	b := func(v float32) uint8 { return uint8(min(max(v, 0), 1)*255 + 0.5) }
	return s.RGBA(b(c[0]), b(c[1]), b(c[2]), alpha)
}

func opaque(c [3]uint8) s.Color { return s.RGB(c[0], c[1], c[2]) }

// colorFor is the color drawn with, as a stroke's of the brush b.
func (a *app) colorFor(b Brush) [3]float32 { return strokeColor(a.color.Peek(), b) }

// swatch is a round button of the color c, named name.
func swatch(c [3]uint8, name string) ui.Element {
	bg := s.Background(opaque(c))
	return ui.Button("").Label(name).Style(
		s.Width(24), s.Height(24), s.Padding(0), s.Radius(99),
		bg, s.BorderWidth(1), s.BorderColor(s.RGBA(0, 0, 0, 0.12)),
		s.Hover(bg, s.BorderColor(s.RGBA(0, 0, 0, 0.3))),
		s.Pressed(bg),
		// Chosen: a white gap, then a thin dark ring.
		s.Checked(bg, s.BorderWidth(2), s.BorderColor(s.RGB(255, 255, 255)),
			s.Shadow(s.BoxShadow{Spread: 1.5, Color: ink})),
	)
}

// colorPanel is the palette, the color drawn with checked, and what makes
// others and keeps them there. Picking one with strokes selected colors them
// too.
func (a *app) colorPanel() {
	ui.Dynamic(func() {
		colors := a.palette.Get()
		ui.Column().Style(s.Gap(8)).Children(func() {
			for from := 0; from < len(colors); from += 8 {
				ui.Row().Style(s.Justify(s.SpaceBetween)).Children(func() {
					for i := from; i < from+8; i++ {
						if i >= len(colors) {
							ui.Box().Style(s.Width(24))
							continue
						}
						c := colors[i]
						swatch(c, locales.ColorN(i+1)).Checked(func() bool { return a.color.Get() == c }).
							OnClick(func() { a.pickColor(c) })
					}
				})
			}
		})
	})
	ui.Show(a.mixOpen.Get, a.mixer)
	ui.Row().Style(s.Align(s.Center), s.Gap(2)).Children(func() {
		small := s.Of(s.Width(36), s.Height(32), s.FontSize(18))
		iconButton(iconMix, locales.MixColor()).Style(small).Checked(a.mixOpen).
			OnClick(func() { a.mixOpen.Set(!a.mixOpen.Peek()) })
		iconButton(iconPipette, locales.PickColorKey()).Style(small).OnClick(a.startPicking)
		ui.Box().Style(s.Grow(1), s.Padding(0, 4)).Children(func() { ui.Show(a.mixOpen.Get, a.codeField) })
		iconButton(iconPlus, locales.AddColor()).Style(small).
			Disabled(func() bool { return !a.canAddColor() }).OnClick(a.addColor)
		iconButton(iconTrash, locales.RemoveColor()).Style(small).
			Disabled(func() bool { return a.colorAt() < 0 }).OnClick(a.removeColor)
	})
}

// colorAt is where the color drawn with is in the palette, or -1; it follows
// both.
func (a *app) colorAt() int { return slices.Index(a.palette.Get(), a.color.Get()) }

func (a *app) canAddColor() bool { return a.colorAt() < 0 && len(a.palette.Get()) < paletteMost }

// addColor adds the color drawn with to the palette, after the others.
func (a *app) addColor() {
	if a.canAddColor() {
		a.palette.Set(append(slices.Clone(a.palette.Peek()), a.color.Peek()))
		a.keepSettings()
	}
}

// removeColor takes the color drawn with out of the palette. It is drawn
// with still, and so can be added again.
func (a *app) removeColor() {
	if i := a.colorAt(); i >= 0 {
		a.palette.Set(slices.Delete(slices.Clone(a.palette.Peek()), i, i+1))
		a.keepSettings()
	}
}

// pickColor draws with c, and colors the strokes selected with it, undoably.
func (a *app) pickColor(c [3]uint8) {
	a.color.Set(c)
	a.colorPicked()
}

// colorPicked keeps the color drawn with, and colors the selection.
func (a *app) colorPicked() {
	a.keepSettings()
	a.restyleSelection(func(st *Stroke) bool {
		c := a.colorFor(st.Brush)
		if st.Color == c {
			return false
		}
		st.Color = c
		return true
	})
}

// keepSettings saves the settings, once the app has a folder for them.
func (a *app) keepSettings() {
	if a.dataDir != "" {
		saveSettings(a.dataDir, a.settingsNow())
	}
}
