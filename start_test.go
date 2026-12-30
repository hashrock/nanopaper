package main

import "testing"

// TestStartSteady draws a stroke begun slowly, frame by frame: its darkness
// holds as its second sample comes and it goes from a dot to a line, rather
// than flashing dark and fading.
func TestStartSteady(t *testing.T) {
	for _, b := range []Brush{BrushPencil, BrushPencilSmooth, BrushPencilFaint, BrushPencilSmoothFaint, BrushInk} {
		st := &Stroke{Brush: b, Size: 3, Flow: 1.1}
		if b == BrushInk {
			st.Flow = 8
		}
		before := 0
		for i := range 20 {
			st.Pts = append(st.Pts, Point{0.35 * float32(i), 0, 0.3})
			st.grow()
			img, err := renderArea([]*Stroke{st}, Rect{-8, -8, 16, 8}, 4, PaperSketch)
			if err != nil {
				t.Fatal(err)
			}
			dark := 0 // the darkest pixel's
			for y := range img.Rect.Dy() {
				for x := range img.Rect.Dx() {
					dark = max(dark, 255-int(img.RGBAAt(x, y).G))
				}
			}
			if dark < before*3/4 {
				t.Errorf("brush %d: darkness fell from %d to %d at sample %d", b, before, dark, i+1)
			}
			before = dark
		}
	}
}
