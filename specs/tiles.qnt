// The tile cache of the committed strokes (render.go, cache.draw), and
// that it draws no tile in vain nor shows one stale.
//
// The strokes are drawn into tiles fixed to the world at the view's zoom.
// A change marks the tiles over the bounds of the strokes it touched
// (doc.go, touch; cache.invalidate), or all of them past a number of
// changes (dirtyAll); a zoom draws them all, once it rests (zoomSettle)
// and while two fingers do not hold it (hold); a pan draws the tiles it
// brings into view; tiles far from the view are let go.
//
// One dimension: the world is CELLS cells, a stroke covers a run of them;
// at zoom z a cell spans z tiles. The view shows VIEW tiles.
//
// A tile to draw again with the strokes it was drawn with, at the zoom it
// was drawn at, is drawn as it is already (drawTiles, tile.drawn):
//
//   quint verify specs/tiles.qnt --main=tilesFixed --invariant=fresh     (holds)
//   quint verify specs/tiles.qnt --main=tilesFixed --invariant=noWaste   (holds)
//
// Without that (tilesOld), fresh holds and noWaste does not, in three
// ways, each drawing tiles as they were:
//   - strokes added and erased (or erased and brought back) between two
//     frames: the tiles they lay over, their strokes as before;
//   - more than CAP changes in a frame (dirtyAll): every tile;
//   - a zoom away and back: the tiles not shown at the zoom between, which
//     hold what they showed still.
module tiles {
  // SKIP: a tile to draw as it was drawn is not drawn.
  const SKIP: bool

  pure val CELLS = 4
  pure val ZOOMS = Set(1, 2)
  pure val VIEW = 2
  pure val MAXSTROKES = 3
  // doc.go keeps 256 rects before it says everywhere; 2 here.
  pure val CAP = 2

  type Stroke = { lo: int, hi: int, deleted: bool }
  // A tile: drawn says what it was drawn with (the strokes over it, at
  // drawnZoom), valid that it is to show as it is.
  type Tile = { valid: bool, drawn: Set[int], drawnZoom: int }

  var strokes: List[Stroke]
  var version: int
  var dirty: List[(int, int)]
  var dirtyAll: bool

  var zoom: int     // the view's
  var offset: int   // the first tile the view shows
  var settled: bool // the zoom rested zoomSettle
  var hold: bool    // two fingers on the screen

  var czoom: int    // the zoom the tiles are drawn at, 0 before any
  var cversion: int
  var tiles: int -> Tile

  // What the last step did: a frame drawn (and whether a preview), the
  // tiles drawn in vain in it.
  var drew: bool
  var preview: bool
  var wasted: Set[int]

  pure def tileCount(z: int): int = CELLS * z
  pure def cellOf(t: int, z: int): int = t / z

  // The strokes over tile t at zoom z (sortIntoTiles).
  pure def content(ss: List[Stroke], t: int, z: int): Set[int] =
    ss.indices().filter(i => not(ss[i].deleted) and ss[i].lo <= cellOf(t, z) and cellOf(t, z) <= ss[i].hi)

  pure def visibleOf(o: int): Set[int] = Set(o, o + 1) // VIEW tiles

  // The tiles of ts over the cells lo..hi at zoom z, marked to draw again.
  pure def invalidate(ts: int -> Tile, lo: int, hi: int, z: int): int -> Tile =
    ts.keys().mapBy(t =>
      if (lo <= cellOf(t, z) and cellOf(t, z) <= hi) { ...ts.get(t), valid: false } else ts.get(t))

  pure def invalidateAll(ts: int -> Tile): int -> Tile = ts.keys().mapBy(t => { ...ts.get(t), valid: false })

  action init = all {
    strokes' = [],
    version' = 0,
    dirty' = [],
    dirtyAll' = false,
    zoom' = 1,
    offset' = 0,
    settled' = true,
    hold' = false,
    czoom' = 0,
    cversion' = 0,
    tiles' = Map(),
    drew' = false,
    preview' = false,
    wasted' = Set(),
  }

  // The document, its strokes changed (touch).
  action changeDoc(ss: List[Stroke], s: Stroke): bool = all {
    strokes' = ss,
    version' = version + 1,
    if (dirtyAll) all { dirty' = dirty, dirtyAll' = dirtyAll }
    else if (dirty.length() >= CAP) all { dirty' = [], dirtyAll' = true }
    else all { dirty' = dirty.append((s.lo, s.hi)), dirtyAll' = false },
    zoom' = zoom, offset' = offset, settled' = settled, hold' = hold,
    czoom' = czoom, cversion' = cversion, tiles' = tiles,
    drew' = false, preview' = false, wasted' = Set(),
  }

  action add = all {
    strokes.length() < MAXSTROKES,
    nondet lo = 0.to(CELLS - 1).oneOf()
    nondet hi = 0.to(CELLS - 1).oneOf()
    val s = { lo: lo, hi: hi, deleted: false }
    all { lo <= hi, changeDoc(strokes.append(s), s) },
  }

  // Erased, or brought back by undo (setDeleted).
  action toggle = all {
    strokes.length() > 0,
    nondet i = strokes.indices().oneOf()
    val s = { ...strokes[i], deleted: not(strokes[i].deleted) }
    changeDoc(strokes.replaceAt(i, s), s),
  }

  action view(z: int, o: int, st: bool, h: bool): bool = all {
    zoom' = z, offset' = o, settled' = st, hold' = h,
    strokes' = strokes, version' = version, dirty' = dirty, dirtyAll' = dirtyAll,
    czoom' = czoom, cversion' = cversion, tiles' = tiles,
    drew' = false, preview' = false, wasted' = Set(),
  }

  action pan = all {
    nondet o = 0.to(CELLS * 2 - VIEW).oneOf()
    all { o != offset, o <= tileCount(zoom) - VIEW, view(zoom, o, settled, hold) },
  }

  // A zoom, about the view's first tile, from rest.
  action zoomTo = all {
    nondet z = ZOOMS.oneOf()
    val o = offset * z / zoom
    all { z != zoom, view(z, if (o > tileCount(z) - VIEW) tileCount(z) - VIEW else o, false, hold) },
  }

  action settle = all { not(settled), view(zoom, offset, true, hold) }
  action fingers = view(zoom, offset, settled, not(hold))

  // A frame (cache.draw).
  action frame = {
    if (czoom != 0 and zoom != czoom and tiles.keys().size() > 0 and version == cversion and (hold or not(settled)))
      // The tiles, scaled, over the overview.
      all {
        drew' = true, preview' = true, wasted' = Set(),
        tiles' = tiles, czoom' = czoom, cversion' = cversion,
        strokes' = strokes, version' = version, dirty' = dirty, dirtyAll' = dirtyAll,
        zoom' = zoom, offset' = offset, settled' = settled, hold' = hold,
      }
    else {
      val t1 = if (zoom != czoom) invalidateAll(tiles) else tiles
      val changed = version != cversion
      val t2 = if (changed and dirtyAll) invalidateAll(t1) else t1
      val t3 = if (changed) dirty.foldl(t2, (ts, r) => invalidate(ts, r._1, r._2, zoom)) else t2
      val vis = visibleOf(offset)
      val fresh = { valid: false, drawn: Set(-1), drawnZoom: 0 } // a canvas of the free list
      val t4 = t3.keys().union(vis).mapBy(t => if (t3.keys().contains(t)) t3.get(t) else fresh)
      val stale = vis.filter(t => not(t4.get(t).valid))
      val same = stale.filter(t => t4.get(t).drawnZoom == zoom and t4.get(t).drawn == content(strokes, t, zoom))
      val drawnNow = if (SKIP) stale.exclude(same) else stale
      val t5 = t4.keys().mapBy(t =>
        if (stale.contains(t)) { valid: true, drawn: content(strokes, t, zoom), drawnZoom: zoom } else t4.get(t))
      // Keep the tiles about the view; let the others go.
      val t6 = if (t5.keys().size() > 3 * VIEW) vis.mapBy(t => t5.get(t)) else t5
      all {
        wasted' = drawnNow.intersect(same),
        drew' = true, preview' = false,
        tiles' = t6, czoom' = zoom, cversion' = version,
        dirty' = if (changed) [] else dirty, dirtyAll' = if (changed) false else dirtyAll,
        strokes' = strokes, version' = version,
        zoom' = zoom, offset' = offset, settled' = settled, hold' = hold,
      }
    }
  }

  action step = any { add, toggle, pan, zoomTo, settle, fingers, frame }

  // After a frame that drew the tiles, each the view shows is the strokes
  // over it now, at the zoom now.
  val fresh = (drew and not(preview)) implies visibleOf(offset).forall(t =>
    tiles.keys().contains(t) and tiles.get(t).drawnZoom == zoom and tiles.get(t).drawn == content(strokes, t, zoom))

  // No tile is drawn again as it was.
  val noWaste = wasted == Set()
}

module tilesFixed {
  import tiles(SKIP = true).*
}

module tilesOld {
  import tiles(SKIP = false).*
}
