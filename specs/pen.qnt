// A pen stroke and the tiles (main.go, begin, move, end, paintWorld;
// render.go, cache.draw, sortIntoTiles, liveDraw): that drawing redraws
// no tile, that the stroke ends up in every tile it crosses, and what it
// costs.
//
// While the pen draws, the stroke is drawn each frame over the tiles, not
// into them (a.cur). As it lifts, the stroke joins the document, and the
// tiles over its bounds are marked to draw again (touch, invalidate), each
// with the strokes sorted into it.
//
// The canvas is a grid of G × G tiles, all in view, at one zoom; a stroke
// is the path of tiles it crosses, each next to the last; a segment is a
// step of it. The last TAIL segments change as samples come (grow).
//
// FIXED is the cache as it is: a stroke sorted into the tiles its segments
// cross, a tile drawn as it was not drawn again, the settled segments of
// the stroke being drawn kept made. Before (penOld), a stroke went into
// every tile of its bounds, and the live stroke was made whole each frame:
//
//   quint verify specs/pen.qnt --main=penFixed --invariant=quietWhileDrawing   (holds)
//   quint verify specs/pen.qnt --main=penFixed --invariant=fresh               (holds)
//   quint verify specs/pen.qnt --main=penFixed --invariant=onlyChanged         (holds)
//   quint verify specs/pen.qnt --main=penFixed --invariant=liveIncremental     (holds)
//   quint run specs/pen.qnt --main=penOld --invariant=onlyChanged              (does not:
//     a stroke across a tile's corner draws again the tiles of its bounds it never crosses)
//   quint run specs/pen.qnt --main=penOld --invariant=liveIncremental          (does not:
//     the live stroke is made whole each frame)
module pen {
  const FIXED: bool
  pure val TAIL = 2
  pure val G = 3
  pure val CELLS = tuples(0.to(G - 1), 0.to(G - 1))
  pure val MAXLEN = 4
  pure val MAXSTROKES = 2

  type Cell = (int, int)
  // A stroke in the document: the tiles it crosses and its bounds.
  type Stroke = { crossed: Set[Cell], bounds: Set[Cell] }

  var drawing: bool
  var path: List[Cell] // the live stroke
  var strokes: List[Stroke]
  var dirty: List[Set[Cell]] // the bounds of the strokes touched
  // Each tile: valid, the strokes it was drawn with (sorted into it), and
  // those it shows (crossing it).
  var valid: Cell -> bool
  var drawnWith: Cell -> Set[int]
  var shows: Cell -> Set[int]
  var held: int // segments of the live stroke kept made
  // The last step: a frame, the tiles it drew, the live segments it drew,
  // and the segments the pen added since the frame before.
  var framed: bool
  var redrawn: Set[Cell]
  var liveDrawn: int
  var added: int     // segments the pen added since the last frame
  var sinceLast: int // added, as the last frame found it
  var wasted: Set[Cell] // tiles the last frame drew again as they were
  var hadChanges: bool  // the last frame found strokes changed

  pure def near(a: Cell, b: Cell): bool =
    a != b and -1 <= a._1 - b._1 and a._1 - b._1 <= 1 and -1 <= a._2 - b._2 and a._2 - b._2 <= 1

  pure def boundsOf(cs: Set[Cell]): Set[Cell] = {
    val i0 = cs.fold(G, (m, c) => if (c._1 < m) c._1 else m)
    val i1 = cs.fold(-1, (m, c) => if (c._1 > m) c._1 else m)
    val j0 = cs.fold(G, (m, c) => if (c._2 < m) c._2 else m)
    val j1 = cs.fold(-1, (m, c) => if (c._2 > m) c._2 else m)
    CELLS.filter(c => i0 <= c._1 and c._1 <= i1 and j0 <= c._2 and c._2 <= j1)
  }

  // What tile c shows of the strokes, drawn now: those crossing it.
  pure def content(ss: List[Stroke], c: Cell): Set[int] = ss.indices().filter(k => ss[k].crossed.contains(c))

  // The strokes sorted into tile c (sortIntoTiles).
  pure def sorted(ss: List[Stroke], c: Cell): Set[int] =
    ss.indices().filter(k => if (FIXED) ss[k].crossed.contains(c) else ss[k].bounds.contains(c))

  pure def pathCells(p: List[Cell]): Set[Cell] = p.indices().map(k => p[k])

  action init = all {
    drawing' = false,
    path' = [],
    strokes' = [],
    dirty' = [],
    valid' = CELLS.mapBy(c => true),
    drawnWith' = CELLS.mapBy(c => Set()),
    shows' = CELLS.mapBy(c => Set()),
    held' = 0,
    framed' = false,
    redrawn' = Set(),
    liveDrawn' = 0,
    added' = 0,
    sinceLast' = 0,
    wasted' = Set(),
    hadChanges' = false,
  }

  action unchangedTiles = all {
    valid' = valid, drawnWith' = drawnWith, shows' = shows, framed' = false, redrawn' = Set(), liveDrawn' = 0,
    sinceLast' = 0, wasted' = Set(), hadChanges' = false,
  }

  // The pen goes down (begin).
  action penDown = all {
    not(drawing),
    strokes.length() < MAXSTROKES,
    nondet c = CELLS.oneOf()
    all { drawing' = true, path' = [c], strokes' = strokes, dirty' = dirty, added' = 0, held' = 0, unchangedTiles },
  }

  // The pen moves into the next tile (move, addSample).
  action penMoves = all {
    drawing,
    path.length() < MAXLEN,
    nondet c = CELLS.oneOf()
    all {
      near(path[path.length() - 1], c),
      path' = path.append(c), added' = added + 1,
      drawing' = true, strokes' = strokes, dirty' = dirty, held' = held, unchangedTiles,
    },
  }

  // The pen lifts: the stroke joins the document (end, Add, touch).
  action penUp = all {
    drawing,
    path.length() >= 2,
    val cs = pathCells(path)
    all {
      drawing' = false, path' = [],
      strokes' = strokes.append({ crossed: cs, bounds: boundsOf(cs) }),
      dirty' = dirty.append(boundsOf(cs)),
      added' = 0, held' = 0, unchangedTiles,
    },
  }

  // A frame (paintWorld: cache.draw, then the live stroke over it).
  action frame = {
    val marked = dirty.foldl(Set(), (m, b) => m.union(b))
    val stale = CELLS.filter(c => not(valid.get(c)) or marked.contains(c))
    // Drawn as it was drawn: not drawn (drawTiles).
    val drawnNow = if (FIXED) stale.filter(c => drawnWith.get(c) != sorted(strokes, c)) else stale
    val segs = path.length() - 1
    val settled = if (segs > TAIL) segs - TAIL else 0
    all {
      redrawn' = drawnNow,
      wasted' = drawnNow.filter(c => shows.get(c) == content(strokes, c)),
      sinceLast' = added,
      hadChanges' = dirty.length() > 0,
      valid' = CELLS.mapBy(c => true),
      drawnWith' = CELLS.mapBy(c => if (stale.contains(c)) sorted(strokes, c) else drawnWith.get(c)),
      shows' = CELLS.mapBy(c => if (drawnNow.contains(c)) content(strokes, c) else shows.get(c)),
      // Made this frame: the settled segments not kept yet, and the tail.
      liveDrawn' = if (not(drawing)) 0 else if (FIXED) (settled - held) + (segs - settled) else segs,
      held' = if (drawing and FIXED) settled else 0,
      framed' = true,
      dirty' = [],
      added' = 0,
      drawing' = drawing, path' = path, strokes' = strokes,
    }
  }

  action step = any { penDown, penMoves, penUp, frame }

  // While the pen draws, a frame draws no tile again (but for a stroke
  // the pen lifted from before it).
  val quietWhileDrawing = (framed and drawing and not(hadChanges)) implies redrawn == Set()

  // After a frame, each tile shows the strokes crossing it.
  val fresh = framed implies CELLS.forall(c => shows.get(c) == content(strokes, c))

  // A frame draws again only tiles whose strokes changed: those a new
  // stroke crosses.
  val onlyChanged = wasted == Set()

  // A frame makes of the live stroke only what the pen added since the
  // frame before, and its tail.
  val liveIncremental = framed implies liveDrawn <= sinceLast + TAIL
}

module penFixed {
  import pen(FIXED = true).*
}

module penOld {
  import pen(FIXED = false).*
}
