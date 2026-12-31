package main

import (
	"archive/zip"
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"nanopaper/locales"
)

// libApp is an app on a library in a folder of its own, with one drawing.
func libApp(t *testing.T) (*app, *ui.Tester) {
	t.Helper()
	dir := t.TempDir()
	a := newApp()
	a.thumbsNow = true
	tt := ui.NewTester(a.layout, 900, 600)
	a.dataDir, a.lib = dir, library{dir: dir}
	if err := a.lib.migrate(); err != nil {
		t.Fatal(err)
	}
	a.loadDrawing(a.startDrawing(""))
	t.Cleanup(func() { a.saver.Close() })
	tt.Frame()
	return a, tt
}

// frames runs the app until ok, which a goroutine brings about.
func frames(t *testing.T, tt *ui.Tester, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(10 * time.Second); !ok(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("%s: never", what)
		}
		tt.Frame()
	}
}

// drawAll draws one of all there is: brushes, a color, opacity, a fill, a
// piece of a stroke, layers, pages, a paper and a name; and a stroke erased.
func drawAll(a *app) {
	pts := []Point{{10, 10, 0.5}, {50, 90, 1}, {90, 40, 0.25}, {140, 60, 0.75}}
	a.doc.setLayers([]Layer{{ID: 0}, {ID: 1, Fade: fadeOf(40)}, {ID: 2, Hidden: true}})
	a.doc.Add(&Stroke{Brush: BrushInk, Size: 6, Color: [3]float32{0.8, 0.1, 0.2}, Flow: 8, Pts: pts})
	a.doc.Add(&Stroke{Brush: BrushInk, Size: 4, Flow: 8, Layer: 1, Fade: fadeOf(50), Pts: pts})
	a.doc.Add(&Stroke{Brush: BrushInk, Size: 5, Flow: 8, Layer: 2, Cut: Cut{From: 0.5, To: 2}, Pts: pts})
	a.doc.Add(&Stroke{Brush: BrushFill, Flow: 1, Color: [3]float32{0, 0, 1}, Pts: pts})
	a.doc.Add(&Stroke{Brush: BrushInk, Size: 77, Flow: 8, Pts: pts})
	a.doc.setDeleted(a.doc.Strokes[4], true)
	a.doc.Erase([]int{4})
	a.doc.SetBoards([]Board{{0, 0, 200, 100}, {-210, 0, 200, 100}})
	a.afterChange()
}

// said is all a drawing says, as its log has it.
func said(d *Document) string {
	var b bytes.Buffer
	var kept []*Stroke
	for _, s := range d.Strokes {
		if !s.deleted {
			kept = append(kept, s)
		}
	}
	encodeLog(&b, kept, d.Boards, d.Layers)
	return b.String()
}

// TestDrawingFile takes a drawing to another device by its file: it is there
// as it was, to draw on, with nothing of what was erased in the file.
func TestDrawingFile(t *testing.T) {
	a, _ := libApp(t)
	drawAll(a)
	a.setPaper(PaperFlyer)
	a.renameDrawing(a.current, "ネーム/1")
	a.view = View{TX: 12, TY: 34, Zoom: 2}
	want := said(a.doc)

	a.save()
	a.saver.flush()
	b, err := a.lib.drawingFile(a.current, true)
	if err != nil {
		t.Fatal(err)
	}
	c, err := unpack(b)
	if err != nil {
		t.Fatal(err)
	}
	strokes, _, _, stale, _ := readLog(c.log)
	if len(strokes) != 4 || stale {
		t.Errorf("the file has %d strokes, stale %v: what was erased goes along", len(strokes), stale)
	}
	if len(c.thumb) == 0 {
		t.Error("no picture in the file")
	}

	path := filepath.Join(t.TempDir(), "a.nanopaper")
	os.WriteFile(path, b, 0o644)
	other, ott := libApp(t)
	other.doc.Add(&Stroke{Size: 3, Flow: 1, Pts: []Point{{0, 0, 1}, {9, 9, 1}}})
	other.afterChange()
	own := other.current
	other.openFiles([]string{path})
	frames(t, ott, "importing", func() bool { return other.current != own })
	if got := said(other.doc); got != want {
		t.Error("the drawing is not as it was")
	}
	if other.docName.Peek() != "ネーム/1" || other.doc.Paper != PaperFlyer || other.view != a.view {
		t.Errorf("named %q, paper %v, view %v", other.docName.Peek(), other.doc.Paper, other.view)
	}
	other.doc.Add(&Stroke{Size: 3, Flow: 1, Pts: []Point{{0, 0, 1}, {9, 9, 1}}})
	other.afterChange()
	other.openDrawing(own)
	if len(other.doc.Strokes) != 1 {
		t.Errorf("the drawing there before has %d strokes", len(other.doc.Strokes))
	}

	// The same again: another drawing, that drawn on since left alone.
	other.openFiles([]string{path})
	frames(t, ott, "importing again", func() bool { return other.current != own })
	if n := len(other.lib.list()); n != 3 || said(other.doc) != want {
		t.Errorf("%d drawings after importing twice", n)
	}
}

// TestExportFile presses the menu's item, with changes not yet saved.
func TestExportFile(t *testing.T) {
	a, tt := libApp(t)
	drawAll(a)
	real := handOver
	defer func() { handOver = real }()
	type file struct {
		name string
		data []byte
	}
	got := make(chan file, 1)
	handOver = func(tmp, name string) error {
		b, err := os.ReadFile(tmp)
		got <- file{name, b}
		os.Remove(tmp)
		return err
	}
	a.renameDrawing(a.current, "ネーム/1")
	tt.Frame()
	tt.Click(locales.ExportPNG())
	tt.Frame()
	if err := tt.ChooseMenuItem(locales.ExportFile()); err != nil {
		t.Fatal(err)
	}
	frames(t, tt, "exporting", func() bool { return a.exporting.Peek() == "" })
	f := <-got
	if !strings.HasPrefix(f.name, "ネーム-1-") || !strings.HasSuffix(f.name, ".nanopaper") {
		t.Errorf("the file is called %q", f.name)
	}
	c, err := unpack(f.data)
	if err != nil {
		t.Fatal(err)
	}
	if strokes, _, _, _, _ := readLog(c.log); len(strokes) != 4 {
		t.Errorf("%d strokes in the file", len(strokes))
	}
}

// TestImportBad: what is not a drawing, one cut short and one of a later
// version add nothing and say so, by name; the good among them is added.
func TestImportBad(t *testing.T) {
	a, tt := libApp(t)
	drawAll(a)
	a.save()
	a.saver.flush()
	good, err := a.lib.drawingFile(a.current, false)
	if err != nil {
		t.Fatal(err)
	}
	var later bytes.Buffer
	z := zip.NewWriter(&later)
	w, _ := z.Create(packInfoName)
	fmt.Fprint(w, `{"format":2,"name":"x"}`)
	z.Close()

	dir := t.TempDir()
	var paths []string
	for _, f := range []struct {
		name string
		data []byte
	}{{"photo.nanopaper", []byte("not a zip")}, {"good.nanopaper", good}, {"short.nanopaper", good[:len(good)/2]}, {"later.nanopaper", later.Bytes()}} {
		p := filepath.Join(dir, f.name)
		os.WriteFile(p, f.data, 0o644)
		paths = append(paths, p)
	}
	real := showImportError
	defer func() { showImportError = real }()
	told := make(chan string, 1)
	showImportError = func(s string) { told <- s }

	was := a.current
	a.openFiles(paths)
	frames(t, tt, "importing", func() bool { return a.current != was })
	want := []string{locales.ImportNotDrawing("photo.nanopaper"), locales.ImportNotDrawing("short.nanopaper"), locales.ImportLater("later.nanopaper")}
	if got := strings.Split(<-told, "\n"); !slices.Equal(got, want) {
		t.Errorf("told %q, want %q", got, want)
	}
	if n := len(a.lib.list()); n != 2 {
		t.Errorf("%d drawings, want 2", n)
	}
}

// TestOpenedWithFile: the file that starts the app comes before its library
// and its window, and waits for them.
func TestOpenedWithFile(t *testing.T) {
	src, _ := libApp(t)
	drawAll(src)
	src.save()
	src.saver.flush()
	b, err := src.lib.drawingFile(src.current, false)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "a.nanopaper")
	os.WriteFile(path, b, 0o644)

	dir := t.TempDir()
	a := newApp()
	a.thumbsNow = true
	a.openFiles([]string{path})
	a.dataDir, a.lib = dir, library{dir: dir}
	if err := a.lib.migrate(); err != nil {
		t.Fatal(err)
	}
	a.loadDrawing(a.startDrawing(""))
	first := a.current
	tt := ui.NewTester(a.layout, 900, 600)
	t.Cleanup(func() { a.saver.Close() })
	frames(t, tt, "opening", func() bool { return a.current != first })
	if said(a.doc) != said(src.doc) {
		t.Error("the drawing is not as it was")
	}
}
