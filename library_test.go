package main

import (
	"fmt"
	"nanopaper/locales"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestLibrary starts on a data folder holding one drawing as before the
// library: it moves into the library and shows; a new drawing is empty,
// and going back shows the first as it was. Renaming, copying and
// deleting, the shown one last.
func TestLibrary(t *testing.T) {
	dir := t.TempDir()
	old := []*Stroke{{Size: 3, Flow: 1.1, Pts: []Point{{10, 10, 0.5}, {90, 40, 0.5}}}}
	if err := writeLog(filepath.Join(dir, logName), old, nil, nil); err != nil {
		t.Fatal(err)
	}
	a := newApp()
	a.thumbsNow = true
	tt := ui.NewTester(a.layout, 900, 600)
	a.dataDir = dir
	a.lib = library{dir: dir}
	if err := a.lib.migrate(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, logName)); !os.IsNotExist(err) {
		t.Error("the old log is still in the data folder")
	}
	a.loadDrawing(a.startDrawing(""))
	tt.Frame()
	first := a.current
	if len(a.doc.Strokes) != 1 || a.docName.Peek() != locales.Sketch() {
		t.Fatalf("after moving: %d strokes, named %q", len(a.doc.Strokes), a.docName.Peek())
	}

	a.newDrawing()
	tt.Frame()
	second := a.current
	if second == first || len(a.doc.Strokes) != 0 {
		t.Fatalf("a new drawing %q with %d strokes", second, len(a.doc.Strokes))
	}
	a.doc.Add(&Stroke{Size: 3, Flow: 1.1, Pts: []Point{{0, 0, 0.5}, {50, 50, 0.5}}})
	a.doc.Add(&Stroke{Size: 3, Flow: 1.1, Pts: []Point{{0, 50, 0.5}, {50, 0, 0.5}}})
	a.afterChange()

	a.openDrawing(first)
	tt.Frame()
	if len(a.doc.Strokes) != 1 {
		t.Errorf("the first drawing has %d strokes", len(a.doc.Strokes))
	}
	a.openDrawing(second)
	if len(a.doc.Strokes) != 2 {
		t.Errorf("the second drawing has %d strokes", len(a.doc.Strokes))
	}
	if st := loadSettings(dir); st.Current != second {
		t.Errorf("the settings keep %q open, not %q", st.Current, second)
	}
	a.thumbing.Wait()
	if _, err := os.Stat(filepath.Join(a.lib.path(first), thumbName)); err != nil {
		t.Errorf("no thumbnail of the first: %v", err)
	}

	a.renameDrawing(second, "ネーム 1")
	if a.docName.Peek() != "ネーム 1" || a.lib.meta(second).Name != "ネーム 1" {
		t.Error("renaming")
	}
	a.duplicateDrawing(second)
	l := a.lib.list()
	if len(l) != 3 {
		t.Fatalf("%d drawings after copying", len(l))
	}
	var cp string
	for _, d := range l {
		if d.Name == locales.CopyName("ネーム 1") {
			cp = d.ID
		}
	}
	if cp == "" {
		t.Fatalf("no copy among %+v", l)
	}
	if d, _, _ := load(a.lib.path(cp)); len(d.Strokes) != 2 {
		t.Errorf("the copy has %d strokes", len(d.Strokes))
	}

	// Deleting the one shown shows the last changed of the others.
	a.deleteDrawing(second)
	if a.current == second || a.current == "" {
		t.Errorf("showing %q after deleting it", a.current)
	}
	if len(a.lib.list()) != 2 {
		t.Errorf("%d drawings after deleting", len(a.lib.list()))
	}
	if _, err := os.Stat(filepath.Join(dir, trashName, second)); err != nil {
		t.Errorf("not in the trash: %v", err)
	}
	// The gallery lists them; New in it starts one and closes it.
	a.showGallery()
	tt.Frame()
	if !a.galleryOpen.Peek() {
		t.Fatal("the gallery is not open")
	}
	// Copied with the gallery open, the copy shows in it.
	a.duplicateDrawing(a.current)
	tt.Frame()
	if _, ok := tt.Find(locales.OpenDrawing(locales.CopyName(a.docName.Peek()))); !ok {
		t.Error("the copy is not in the gallery open")
	}
	n := len(a.lib.list())
	tt.Click(locales.NewDrawing())
	tt.Frame()
	if a.galleryOpen.Peek() || len(a.lib.list()) != n+1 {
		t.Errorf("after New in the gallery: open %v, %d drawings", a.galleryOpen.Peek(), len(a.lib.list()))
	}
	a.leaveDrawing()
	a.thumbing.Wait()
}

// TestGalleryScrolls fills the gallery past its height: it scrolls to the
// last.
func TestGalleryScrolls(t *testing.T) {
	dir := t.TempDir()
	a := newApp()
	a.thumbsNow = true
	tt := ui.NewTester(a.layout, 1000, 700)
	a.dataDir = dir
	a.lib = library{dir: dir}
	a.lib.migrate()
	for i := range 30 {
		id, _ := a.lib.create(fmt.Sprintf("絵 %02d", i))
		_ = id
	}
	a.loadDrawing(a.startDrawing(""))
	tt.Frame()
	a.showGallery()
	tt.Frame()
	a.thumbing.Wait()
	// The list is the last changed first: "絵 00" last.
	last, ok := tt.Find("絵 00")
	if !ok {
		t.Fatal("the last drawing is not in the gallery")
	}
	if last.Y < 700 {
		t.Fatalf("the last drawing shows at %v, in a window 700 high: nothing to scroll", last.Y)
	}
	tt.Scroll(ui.Point{X: 500, Y: 400}, 0, 3000)
	tt.Frame()
	if got, _ := tt.Find("絵 00"); got.Y >= last.Y || got.Y > 700 {
		t.Errorf("scrolled, the last drawing is at %v, was at %v", got.Y, last.Y)
	}
	a.leaveDrawing()
	a.thumbing.Wait()
}
