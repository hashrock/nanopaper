package main

import "testing"

func TestUndoRedoErase(t *testing.T) {
	d := &Document{}
	d.Add(&Stroke{Size: 2, Flow: 1, Pts: []Point{{0, 0, 0.5}, {10, 0, 0.5}}})
	d.Add(&Stroke{Size: 2, Flow: 1, Pts: []Point{{0, 20, 0.5}, {10, 20, 0.5}}})
	if !d.Strokes[0].hit(5, 1, 1) || d.Strokes[1].hit(5, 1, 1) {
		t.Fatal("hit test")
	}
	d.Strokes[0].deleted = true
	d.Erase([]int{0})
	d.Undo()
	if d.Strokes[0].deleted {
		t.Fatal("undo erase")
	}
	d.Undo()
	if !d.Strokes[1].deleted {
		t.Fatal("undo add")
	}
	d.Redo()
	if d.Strokes[1].deleted {
		t.Fatal("redo add")
	}
}
