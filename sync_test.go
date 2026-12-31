package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"nanopaper/locales"
	"nanopaper/modules/cloud"
)

// fakeCloud is the folder in iCloud, which every device sees at once.
type fakeCloud struct {
	files     map[string][]byte
	stamps    map[string]int
	conflicts map[string][]cloud.Version
	away      map[string]bool // not on this device yet
	fetched   []string
	writes, n int
	out       bool // signed out
}

func newFakeCloud() *fakeCloud {
	return &fakeCloud{files: map[string][]byte{}, stamps: map[string]int{}, conflicts: map[string][]cloud.Version{}, away: map[string]bool{}}
}

type nothing struct{}

func (nothing) Close() error { return nil }

func (f *fakeCloud) Open(context.Context, string) error { return nil }
func (f *fakeCloud) Watch(func()) io.Closer             { return nothing{} }
func (f *fakeCloud) Awake() io.Closer                   { return nothing{} }
func (f *fakeCloud) List(context.Context) ([]cloud.File, error) {
	if f.out {
		return nil, cloud.ErrUnavailable
	}
	var out []cloud.File
	for n := range f.files {
		out = append(out, cloud.File{Name: n, Stamp: fmt.Sprint(f.stamps[n]), Ready: !f.away[n], Conflicted: len(f.conflicts[n]) > 0})
	}
	return out, nil
}
func (f *fakeCloud) Fetch(_ context.Context, n string) error {
	f.fetched = append(f.fetched, n)
	return nil
}
func (f *fakeCloud) Read(_ context.Context, n string) ([]byte, error) {
	b, ok := f.files[n]
	if !ok {
		return nil, os.ErrNotExist
	}
	return b, nil
}
func (f *fakeCloud) Write(_ context.Context, n string, data, was []byte) error {
	if !bytes.Equal(f.files[n], was) {
		return cloud.ErrChanged
	}
	f.n++
	f.writes++
	f.files[n], f.stamps[n] = data, f.n
	return nil
}
func (f *fakeCloud) Remove(_ context.Context, n string, was []byte) error {
	if !bytes.Equal(f.files[n], was) {
		return cloud.ErrChanged
	}
	delete(f.files, n)
	return nil
}
func (f *fakeCloud) Conflicts(_ context.Context, n string) ([]cloud.Version, error) {
	return f.conflicts[n], nil
}
func (f *fakeCloud) Resolve(_ context.Context, n string, ids []string) error {
	delete(f.conflicts, n)
	return nil
}

// device is a library syncing, with no drawing open.
type device struct {
	*syncer
	t *testing.T
}

func newDevice(t *testing.T, f cloud.Folder) device {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, libName), 0o755); err != nil {
		t.Fatal(err)
	}
	return device{&syncer{lib: library{dir: dir}, folder: f,
		onMain:  func(_ context.Context, f func()) error { f(); return nil },
		replace: func(_ string, _ bool, write func() error) (bool, error) { return true, write() }}, t}
}

func (d device) sync() {
	d.t.Helper()
	for range 5 {
		waiting, _, err := d.run(context.Background())
		if err != nil {
			d.t.Fatal(err)
		}
		if !waiting {
			return
		}
	}
	d.t.Fatal("syncing does not settle")
}

// draw adds a stroke ending at x to the drawing id, made if there is none.
func (d device) draw(id string, x float32) {
	d.t.Helper()
	if err := os.MkdirAll(d.lib.path(id), 0o755); err != nil {
		d.t.Fatal(err)
	}
	if d.lib.meta(id).Created.IsZero() {
		d.lib.writeMeta(id, drawingMeta{Name: "絵", Created: start})
	}
	sv := &saver{dir: d.lib.path(id)}
	sv.Append(appendStrokeRecord(nil, &Stroke{Size: 3, Flow: 1, Pts: []Point{{0, 0, 0.5}, {x, 9, 0.5}}}), [3]float32{0, 0, 1})
	sv.Close()
}

// has checks the drawings, each as its name and where its strokes end.
func (d device) has(what string, want ...string) {
	d.t.Helper()
	got := map[string]bool{}
	for _, i := range d.lib.list() {
		doc, _, _ := load(d.lib.path(i.ID))
		s := i.Name
		for _, st := range doc.Strokes {
			s += fmt.Sprint(" ", st.Pts[1].X)
		}
		got[s] = true
	}
	ok := len(got) == len(want) && len(d.lib.list()) == len(want)
	for _, w := range want {
		ok = ok && got[w]
	}
	if !ok {
		d.t.Fatalf("%s: %v, want %q", what, got, want)
	}
}

func TestSyncDevices(t *testing.T) {
	f := newFakeCloud()
	a, b := newDevice(t, f), newDevice(t, f)
	a.draw("one", 1)
	a.lib.create("empty")
	a.sync()
	if len(f.files) != 1 {
		t.Fatalf("%d files: an empty drawing went too", len(f.files))
	}
	b.sync()
	b.has("new there", "絵 1")

	// Synced, nothing is written again, not after compacting either.
	n := f.writes
	a.sync()
	doc, _, _ := load(a.lib.path("one"))
	sv := &saver{dir: a.lib.path("one")}
	sv.Append(appendDeletedRecord(appendDeletedRecord(nil, 0, true), 0, false), [3]float32{0, 0, 1})
	sv.flush()
	a.sync()
	sv.Compact(doc.Strokes, nil, nil)
	sv.Close()
	a.sync()
	if f.writes != n {
		t.Errorf("%d writes with nothing changed", f.writes-n)
	}

	// Changed on one side, then renamed on the other.
	b.draw("one", 2)
	b.sync()
	a.sync()
	a.lib.rename("one", "名前")
	a.sync()
	b.sync()
	b.has("renamed", "名前 1 2")

	// Changed on both: both kept, on both.
	a.draw("one", 3)
	b.draw("one", 4)
	a.sync()
	b.sync()
	a.sync()
	both := []string{"名前 1 2 4", locales.ConflictName("名前") + " 1 2 3"}
	b.has("changed on both", both...)
	a.has("changed on both", append(both, "empty")...)

	// Deleted: to the trash there too.
	a.lib.trash("one")
	a.sync()
	b.sync()
	b.has("deleted", both[1])
	if !b.lib.inTrash("one") {
		t.Error("not in the trash")
	}
	b.sync()
	a.sync()
	a.has("deleted", both[1], "empty")
}

// TestSyncKeeps: a drawing deleted on one device and changed on the other
// comes back; one missing with nothing saying it was deleted stays.
func TestSyncKeeps(t *testing.T) {
	f := newFakeCloud()
	a, b := newDevice(t, f), newDevice(t, f)
	a.draw("one", 1)
	a.sync()
	b.sync()
	a.lib.trash("one")
	a.sync()
	b.draw("one", 2)
	b.sync()
	a.sync()
	a.has("changed after", "絵 1 2")
	b.has("changed after", "絵 1 2")

	clear(f.files) // another account, or iCloud emptied
	b.sync()
	b.has("emptied", "絵 1 2")
	if len(f.files) != 1 {
		t.Error("not written again")
	}
	f.out = true
	if _, _, err := a.run(context.Background()); !errors.Is(err, cloud.ErrUnavailable) {
		t.Errorf("signed out: %v", err)
	}
	a.has("signed out", "絵 1 2")
	f.out = false

	// Not on this device yet: asked for, and nothing written over it.
	a.draw("one", 3)
	f.away["one"+cloudExt] = true
	n := f.writes
	if waiting, _, err := a.run(context.Background()); err != nil || !waiting || len(f.fetched) != 1 || f.writes != n {
		t.Errorf("away: waiting %v, %v, fetched %v", waiting, err, f.fetched)
	}
	f.away = map[string]bool{}

	// A drawing that cannot be read here is not written there, nor one there
	// taken here.
	a.sync()
	was := f.files["one"+cloudExt]
	os.WriteFile(filepath.Join(a.lib.path("one"), logName), []byte("broken"), 0o644)
	if _, _, err := a.run(context.Background()); err == nil || !bytes.Equal(f.files["one"+cloudExt], was) {
		t.Errorf("broken here: %v", err)
	}
	b.sync()
	f.files["one"+cloudExt], f.stamps["one"+cloudExt] = []byte("broken"), 999
	if _, _, err := b.run(context.Background()); err == nil {
		t.Error("broken there: no error")
	}
	b.has("broken there", "絵 1 2 3")
}

// TestSyncVersions: versions iCloud could not choose between are all kept.
func TestSyncVersions(t *testing.T) {
	f := newFakeCloud()
	a, b := newDevice(t, f), newDevice(t, f)
	a.draw("one", 1)
	a.sync()
	b.draw("two", 7)
	c, err := b.lib.content("two")
	if err != nil {
		t.Fatal(err)
	}
	data, _ := c.pack()
	f.conflicts["one"+cloudExt] = []cloud.Version{{ID: "x", Data: data}}
	a.sync()
	a.has("versions", "絵 1", locales.ConflictName("絵")+" 7")
	if len(f.conflicts) != 0 || len(f.files) != 2 {
		t.Errorf("%d conflicts, %d files", len(f.conflicts), len(f.files))
	}
}

// TestSyncShown: the drawing shown is replaced only while the user is not
// at it, and never with what was just drawn lost.
func TestSyncShown(t *testing.T) {
	f := newFakeCloud()
	far := newDevice(t, f)
	a := newApp()
	a.thumbsNow, a.picturesHeld = true, true
	ui.NewTester(a.layout, 900, 600).Frame()
	near := newDevice(t, f)
	near.replace = a.replaceDrawing
	a.dataDir, a.lib = near.lib.dir, near.lib
	near.draw("one", 1)
	a.loadDrawing("one")
	near.sync()
	far.sync()
	far.draw("one", 2)
	far.sync()

	a.penDown = true
	if waiting, _, err := near.run(context.Background()); err != nil || !waiting || len(a.doc.Strokes) != 1 {
		t.Fatalf("while drawing: waiting %v, %v, %d strokes", waiting, err, len(a.doc.Strokes))
	}
	a.penDown = false
	a.view.TX = 33
	near.sync()
	if len(a.doc.Strokes) != 2 || a.view.TX != 33 {
		t.Fatalf("%d strokes, view %v", len(a.doc.Strokes), a.view)
	}

	// Drawn here with the saver yet to write it, as the other's comes.
	far.draw("one", 3)
	far.sync()
	a.doc.Add(&Stroke{Size: 3, Flow: 1, Pts: []Point{{0, 0, 0.5}, {5, 9, 0.5}}})
	near.sync()
	if len(a.doc.Strokes) != 3 || a.doc.Strokes[2].Pts[1].X != 5 {
		t.Errorf("what was drawn is lost: %d strokes", len(a.doc.Strokes))
	}
	near.has("both", "絵 1 2 5", locales.ConflictName("絵")+" 1 2 3")
	a.leaveDrawing()
}

// TestSyncOff: off, as at first, iCloud is not asked for anything; the
// settings show the switch where there is iCloud, and keep it.
func TestSyncOff(t *testing.T) {
	a := newApp()
	asked := 0
	a.newFolder = func() (cloud.Folder, error) { asked++; return newFakeCloud(), nil }
	a.dataDir = t.TempDir()
	a.lib = library{dir: a.dataDir}
	a.lib.migrate()
	tt := ui.NewTester(a.layout, 900, 900)
	a.settingsOpen.Set(true)
	tt.Frame()
	if a.syncOn.Peek() || asked != 0 {
		t.Fatal("syncing before it is turned on")
	}
	if err := tt.Click(locales.ICloudSync()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if asked != 1 || !loadSettings(a.dataDir).Sync {
		t.Errorf("on: asked %d times", asked)
	}
	tt.Click(locales.ICloudSync())
	tt.Frame()
	if a.syncing != nil || loadSettings(a.dataDir).Sync {
		t.Error("still on")
	}
	b, _ := os.ReadFile(filepath.Join(a.dataDir, settingsName))
	if strings.Contains(string(b), `"sync"`) {
		t.Error("off is not as at first")
	}
}

// TestSyncCut: a stroke erased in part, its pieces in its place, is the same
// drawing once its log is written anew.
func TestSyncCut(t *testing.T) {
	st := func(x float32) *Stroke {
		return &Stroke{Size: 3, Flow: 1, Pts: []Point{{0, 0, 0.5}, {x, 9, 0.5}, {x, 20, 0.5}}}
	}
	piece := st(1)
	piece.Cut, piece.place = Cut{From: 0.5, To: 1.5}, 1
	log := []byte(logMagic)
	for _, s := range []*Stroke{st(1), st(2), piece} {
		log = appendStrokeRecord(log, s)
	}
	log = appendDeletedRecord(log, 0, true)
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, logName), log, 0o644)
	doc, _, compact := load(dir)
	if !compact || doc.Strokes[0].Pts[1].X != 1 {
		t.Fatal("the piece is not in its place")
	}
	if err := writeLog(filepath.Join(dir, "anew"), doc.Strokes, nil, nil); err != nil {
		t.Fatal(err)
	}
	anew, _ := os.ReadFile(filepath.Join(dir, "anew"))
	a, err1 := newContent(log, drawingMeta{})
	b, err2 := newContent(anew, drawingMeta{})
	if err1 != nil || err2 != nil || a.hash != b.hash {
		t.Errorf("another drawing once written anew: %v, %v", err1, err2)
	}
}
