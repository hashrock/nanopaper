// How a frame of the canvas is drawn (main.go, paint; boards.go,
// paintBoards; select.go, paintSelection; fill.go; sheet.go), and that no
// frame takes a slow way over a large part of the screen while a hand is
// on it.
//
// With MyGo v1.0.0-beta.17 on Metal there are three slow ways:
//
//   general   MyGo's own shapes (Fill, ImageRegion, a path's mask) under a
//             transform: internal/gpu/gpu.go, classOf, says ClassGeneral of
//             all of them, and internal/gpu/metal/pipelines.go,
//             specializable, has no pipeline for it but the whole shader.
//   made      A picture made on the CPU in this frame: a path's mask
//             (ui/path.go, drawPath), as large as the path's box, kept by
//             the shape's points to a quarter of a pixel, so made anew as
//             its size changes; or a bitmap (drawFill). Taking a mask to
//             the GPU also waits for the frames under way (metal.go,
//             waitLast).
//   layers    A shader of ours (package ui/shader), or an image, over all
//             of the screen: fast alone, but the paper, the lines and what
//             is laid over them add up.
//
// A thing is big when it can take as much as a page or the canvas does; an
// outline of four thin lines, a tab, a handle, a dash are not. Pages,
// selections and shapes are taken to be large, as zoomed in: the worst.
//
// Of the app as it was the model says a little more than is so: a mask it
// has as made may be kept from before, as it comes to a shape it had.
//
//   PAGES  the pages are drawn with rectangles, not paths (since 74aee6b)
//   PICKS  the selection's box and the lasso are drawn as pieces of lines
//          (line.go); a shape being filled is a picture of few pixels
//          (draftMax), and one moved is made once, as it is taken (which
//          noneMade lets pass)
//   SHEET  while two fingers move the view, the paper and the lines are one
//          picture, made as they start (gesturesheet.go)
//
// noGeneral, noneMade: no big thing takes those ways. oneLayer: one big
// layer in each frame of a gesture after its first.
//
// The states are few, and TLC goes through all of them, so what holds does
// for traces of any length:
//
//   Q="quint verify specs/routes.qnt --backend=tlc"
//   $Q --main=routesNow --invariant=noGeneral      (holds)
//   $Q --main=routesNow --invariant=noneMade       (holds)
//   $Q --main=routesNow --invariant=oneLayerFingers (holds: two fingers, the
//     pages not being edited)
//   $Q --main=routesNow --invariant=oneLayer       (does not: a finger that
//     pans moves the paper and the lines; what dims off the pages is a second
//     layer)
//   $Q --main=routesMain --invariant=noGeneral     (does not: the pages'
//     outlines, and while they are edited, what dims off them)
//   $Q --main=routesMain --invariant=noneMade      (does not: the same)
//   $Q --main=routesPages --invariant=noGeneral    (does not: a selection)
//   $Q --main=routesPages --invariant=noneMade     (does not: a selection,
//     the lasso, a shape being filled)
//   $Q --main=routesPicks --invariant=oneLayerFingers (does not: the paper
//     and the lines; on an iPad the lines take most of the frame)
//
// routes_test.go replays traces of routesNow on the app, and compares what
// each frame draws. testdata/routes.json has them, made by:
//
//   quint run specs/routes.qnt --main=routesNow --backend=typescript \
//     --max-samples=300 --n-traces=40 --max-steps=60 --seed=7 --out-itf=/tmp/routes{seq}.json
//   jq -c -n '[inputs.states | map(with_entries(.key |= split("::")[-1])
//     | {act, general: any(.big["#set"][]; .general), made: any(.big["#set"][]; .made),
//        layers: (.big["#set"] | length)})]' /tmp/routes*.json > testdata/routes.json
//
// Not here: how long anything takes; how many tiles or strokes there are;
// the tiles drawn anew as the zoom settles or a line ends (tiles.qnt,
// pen.qnt); what MyGo draws of the controls, which do not turn; that the
// general shader draws all in the first frames, until its worker has made
// the others.
module routes {
  const PAGES: bool
  const PICKS: bool
  const SHEET: bool

  // What the hand on the screen does.
  type Hand =
    | Idle | Fingers | Panning | Drawing | Erasing
    | Lasso | Moving | Scaling | Filling | PageDrag

  type Sel = NoSel | Lines | Shape // Shape: a filled one among them

  type Draw = { what: str, general: bool, made: bool }

  var turned: bool
  var editing: bool
  var preview: bool // the setting
  var pages: int    // 0, 1, or 2 for more
  var pageSel: bool
  var hasShape: bool // the drawing has a filled shape
  var sel: Sel
  var hand: Hand
  // The frame: what is big in it, whether the view moved, and for how many
  // frames it has (up to 2).
  var big: Set[Draw]
  var moved: int
  var act: str // the last action, for replaying

  // The view's change in a frame.
  type View = { turn: bool, zoom: bool, pan: bool }
  pure val STILL: View = { turn: false, zoom: false, pan: false }

  pure def draw(what: str, general: bool, made: bool): Draw =
    { what: what, general: general, made: made }

  pure def when(c: bool, s: Set[Draw]): Set[Draw] = if (c) s else Set()

  // drawn is what is big in a frame of these.
  def drawn(t: bool, ed: bool, prev: bool, n: int, sl: Sel, h: Hand, v: View, count: int): Set[Draw] = {
    val viewMoved = v.turn or v.zoom or v.pan
    // sheet.go: a frame like the one before shows a picture of the paper
    // and the lines, of the canvas's pixels, so not turned; with SHEET, one
    // of a gesture does too, through a shader of ours.
    val pictured = not(viewMoved) or (SHEET and h == Fingers and count >= 2)
    Set(
      when(pictured, Set(draw("picture", false, false))),
      when(not(pictured), Set(draw("paper", false, false), draw("lines", false, false))),
      // Off the pages, dimmed; the next page's preview is as large only in
      // the middle of a canvas without pages.
      when(ed, Set(if (PAGES) draw("dim", false, false)
                   // The canvas's box less the pages: without any, it changes
                   // only as the view turns.
                   else draw("dim", t, v.turn or (n > 0 and viewMoved) or h == PageDrag))),
      when(ed and prev and n == 0 and h != PageDrag, Set(draw("next", false, false))),
      when(n > 0 and not(PAGES), Set(draw("pages", t, v.zoom or h == PageDrag))),
      when(sl != NoSel and not(PICKS), Set(draw("box", t, v.zoom or h == Moving or h == Scaling))),
      when(h == Lasso and not(PICKS), Set(draw("lasso", t, true))),
      when(h == Filling, Set(if (PICKS) draw("filling", false, false) else draw("filling", t, true))),
      // The strokes moving are drawn anew over the tiles without them.
      when(h == Moving or h == Scaling, Set(draw("strokes", false, false))),
      when((h == Moving or h == Scaling) and sl == Shape,
        Set(if (PICKS) draw("shape", false, false) else draw("shape", t, true)))
    ).flatten()
  }

  // frame draws the next one, the view changed as v.
  action frame(t: bool, ed: bool, prev: bool, n: int, sl: Sel, h: Hand, v: View): bool = {
    val count = if (v.turn or v.zoom or v.pan) (if (moved >= 1) 2 else 1) else 0
    all {
      turned' = t, editing' = ed, preview' = prev, pages' = n, sel' = sl, hand' = h,
      moved' = count,
      big' = drawn(t, ed, prev, n, sl, h, v, count),
    }
  }

  action keep = all { pageSel' = pageSel, hasShape' = hasShape }

  action init = all {
    turned' = false, editing' = false, preview' = true, pages' = 0, pageSel' = false,
    hasShape' = false, sel' = NoSel, hand' = Idle, moved' = 0,
    big' = Set(draw("picture", false, false)), act' = "init",
  }

  // --- The hand -------------------------------------------------------

  // begin: a pen, or a finger, down (main.go, begin).
  action begin(h: Hand, sl: Sel): bool = all {
    hand == Idle,
    frame(turned, editing, preview, pages, sl, h, STILL), keep,
  }

  action begins = any {
    all { not(editing), begin(Drawing, NoSel), act' = "draw" },
    all { not(editing), begin(Erasing, NoSel), act' = "erase" },
    all { not(editing), begin(Filling, NoSel), act' = "fill" },
    // The select tool, off the selection: a lasso. In its box or at a
    // corner, it moves or scales.
    all { not(editing), begin(Lasso, NoSel), act' = "lasso" },
    all { not(editing), sel != NoSel, begin(Moving, sel), act' = "grab" },
    all { not(editing), sel != NoSel, begin(Scaling, sel), act' = "grabCorner" },
    all { editing, pages > 0, hand == Idle,
      frame(turned, editing, preview, pages, sel, PageDrag, STILL),
      pageSel' = true, hasShape' = hasShape, act' = "dragPage" },
    // Two fingers, or one that pans; the selection stays.
    all { begin(Fingers, sel), act' = "fingers" },
    all { begin(Panning, sel), act' = "pan" },
  }

  // The hand goes on, not moving the view.
  action goOn = all {
    hand.in(Set(Drawing, Erasing, Filling, Lasso, Moving, Scaling, PageDrag)),
    frame(turned, editing, preview, pages, sel, hand, STILL), keep,
    act' = "move",
  }

  // Two fingers turn, zoom and move the view, each or not; on a right
  // angle it is upright again only at 0 (snapTurn: at others it is turned).
  action twoFingers = all {
    hand == Fingers,
    nondet turn = Set(true, false).oneOf()
    nondet zoom = Set(true, false).oneOf()
    nondet toTurned = (if (turn) Set(true, false) else Set(turned)).oneOf()
    all {
      turn or zoom,
      frame(toTurned, editing, preview, pages, sel, hand, { turn: turn, zoom: zoom, pan: true }), keep,
      act' = if (turn and zoom) (if (toTurned) "turnZoom" else "uprightZoom")
             else if (turn) (if (toTurned) "turn" else "upright") else "zoom",
    }
  }

  action pans = all {
    hand == Panning,
    frame(turned, editing, preview, pages, sel, hand, { turn: false, zoom: false, pan: true }), keep,
    act' = "panBy",
  }

  // The hand leaves. A lasso may pick strokes, a filled shape among them
  // if there is one; a shape filled is there after.
  action lifts = all {
    hand != Idle,
    nondet picked = (if (hand == Lasso) (if (hasShape) Set(NoSel, Shape) else Set(NoSel, Lines)) else Set(sel)).oneOf()
    all {
      frame(turned, editing, preview, pages, picked, Idle, STILL),
      pageSel' = pageSel,
      hasShape' = (hasShape or hand == Filling),
      act' = if (hand == Lasso) (if (picked == NoSel) "liftNone" else "liftPick") else "lift",
    }
  }

  // --- The controls ---------------------------------------------------

  action controls = all {
    hand == Idle,
    any {
      // startBoards lets the selection go.
      all { not(editing), frame(turned, true, preview, pages, NoSel, Idle, STILL), keep, act' = "edit" },
      all { editing, frame(turned, false, preview, pages, sel, Idle, STILL),
        pageSel' = false, hasShape' = hasShape, act' = "done" },
      all { editing, pages < 2, frame(turned, editing, preview, pages + 1, sel, Idle, STILL),
        pageSel' = true, hasShape' = hasShape, act' = "addPage" },
      all { editing, pageSel, pages > 0, frame(turned, editing, preview, pages - 1, sel, Idle, STILL),
        pageSel' = false, hasShape' = hasShape, act' = "deletePage" },
      all { frame(turned, editing, not(preview), pages, sel, Idle, STILL), keep, act' = "setPreview" },
    }
  }

  action step = any { begins, goOn, twoFingers, pans, lifts, controls }

  // --- What is to hold ------------------------------------------------

  val noGeneral = big.forall(d => not(d.general))
  val noneMade = big.forall(d => not(d.made))
  val oneLayer = moved >= 2 implies big.size() <= 1
  val oneLayerFingers = (moved >= 2 and hand == Fingers and not(editing)) implies big.size() <= 1

  // That the model reaches what it is to look at.
  val sawEditTurned = not(editing and turned and moved >= 2 and pages > 0)
}

module routesMain { import routes(PAGES = false, PICKS = false, SHEET = false).* }
module routesPages { import routes(PAGES = true, PICKS = false, SHEET = false).* }
module routesPicks { import routes(PAGES = true, PICKS = true, SHEET = false).* }
module routesNow { import routes(PAGES = true, PICKS = true, SHEET = true).* }
