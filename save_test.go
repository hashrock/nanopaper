package main

import (
	"encoding/gob"
	"math"
	"os"
	"path/filepath"
	"testing"
)

// TestSaveLog draws, erases, undoes and clears with the saver writing as
// the app does, then checks that loading gives back the strokes shown,
// and that the log compacted at start holds only those.
func TestSaveLog(t *testing.T) {
	dir := t.TempDir()
	a := newApp()
	a.saver = &saver{dir: dir}
	save := func() {
		a.save()
		a.saver.flush()
	}
	add := func(x float32) {
		a.doc.Add(&Stroke{Size: 2, Color: [3]float32{0.1, 0.2, 0.3}, Flow: 1.1,
			Pts: []Point{{x, 10, 0.2}, {x + 50.3, -20.7, 0.9}, {x + 80, 5, 0.5}}})
		save()
	}
	for i := 0; i < 6; i++ {
		add(float32(i) * 100)
	}
	a.doc.setDeleted(a.doc.Strokes[1], true) // the eraser
	a.doc.Erase([]int{1})
	save()
	a.doc.Undo() // brings 1 back
	save()
	a.doc.Undo() // takes away 5
	save()
	a.view = View{TX: 12, TY: -3, Zoom: 2}
	add(900)
	a.doc.setDeleted(a.doc.Strokes[2], true)
	a.doc.Erase([]int{2})
	save()

	want := shown(a.doc)
	d, view, compact := load(dir)
	if !compact {
		t.Error("a log with erased strokes is not compacted")
	}
	same(t, "loaded", shown(d), want)
	if view != [3]float32{12, -3, 2} {
		t.Errorf("view %v", view)
	}

	// Compact, then append to the compacted log.
	sv := &saver{dir: dir}
	sv.Compact(d.Strokes, nil, nil)
	sv.flush()
	d.Add(&Stroke{Size: 1, Flow: 1, Pts: []Point{{1, 2, 0.5}}})
	sv.Append(d.takeJournal(), view)
	sv.flush()
	want = shown(d)
	d2, _, compact := load(dir)
	if compact {
		t.Error("a compacted log is compacted again")
	}
	same(t, "compacted", shown(d2), want)

	// A record cut short ends the log.
	data, _ := os.ReadFile(filepath.Join(dir, logName))
	os.WriteFile(filepath.Join(dir, logName), data[:len(data)-3], 0o644)
	d3, _, _ := load(dir)
	same(t, "cut short", shown(d3), want[:len(want)-1])
}

// TestSaveFromGob reads the gob file of earlier versions.
func TestSaveFromGob(t *testing.T) {
	dir := t.TempDir()
	f, _ := os.Create(filepath.Join(dir, oldGobName))
	gob.NewEncoder(f).Encode(&savedDoc{Version: 1, View: [3]float32{1, 2, 3},
		Strokes: []savedStroke{{Size: 2, Flow: 1, Pts: []Point{{0, 0, 0.5}, {10, 10, 0.5}}}}})
	f.Close()
	d, view, compact := load(dir)
	if len(d.Strokes) != 1 || view != [3]float32{1, 2, 3} || !compact {
		t.Fatalf("%d strokes, view %v, compact %v", len(d.Strokes), view, compact)
	}
	sv := &saver{dir: dir}
	sv.Compact(d.Strokes, nil, nil)
	sv.flush()
	if _, err := os.Stat(filepath.Join(dir, oldGobName+".bak")); err != nil {
		t.Error("the gob file is not kept aside")
	}
	d2, _, _ := load(dir)
	if len(d2.Strokes) != 1 {
		t.Errorf("%d strokes after compacting", len(d2.Strokes))
	}
}

func shown(d *Document) []*Stroke {
	var out []*Stroke
	for _, s := range d.Strokes {
		if !s.deleted {
			out = append(out, s)
		}
	}
	return out
}

// same compares strokes, positions to the log's 1/256 and pressures to
// its 1/255.
func same(t *testing.T, what string, got, want []*Stroke) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s: %d strokes, want %d", what, len(got), len(want))
	}
	for i := range got {
		g, w := got[i], want[i]
		if g.Size != w.Size || g.Color != w.Color || g.Flow != w.Flow || g.Brush != w.Brush || len(g.Pts) != len(w.Pts) {
			t.Fatalf("%s: stroke %d differs: %+v vs %+v", what, i, g, w)
		}
		for j := range g.Pts {
			gp, wp := g.Pts[j], w.Pts[j]
			if math.Abs(float64(gp.X-wp.X)) > 0.5/posQuantum || math.Abs(float64(gp.Y-wp.Y)) > 0.5/posQuantum ||
				math.Abs(float64(gp.Pressure-wp.Pressure)) > 0.5/255+1e-6 {
				t.Fatalf("%s: stroke %d point %d: %v vs %v", what, i, j, gp, wp)
			}
		}
	}
}
