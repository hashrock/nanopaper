// The fingers moving the paper on iPad, and that the paper never jumps.
//
// UIKit tells each touch twice, and the two tellings race: MyGo's surface
// (internal/mobile/surface.go) turns the touches into the canvas's pointer
// events (main.go, pointer), and the pencil module tells the fingers on the
// screen (gesture.go, fingers). Each hears the touches in their order, but
// either may run ahead of the other. A finger alone pans; a second landing,
// MyGo cancels the first's press, moving it first far off or, held to the
// window, to its corner; two fingers move the view from where they started.
//
// The paper jumps when the view moves by more than a finger could have: by
// a pan step to where MyGo let the press go. noJump says it never does.
//
// One dimension does: the corner is a point no finger touches here, as the
// window's corner is in two. Views are in half steps, so that the point
// between two fingers is whole.
//
//   quint verify specs/touch.qnt --main=touchFixed --invariant=noJump
//   quint verify specs/touch.qnt --main=touchOld --invariant=noJump   (finds the jump)
module touch {
  // FIXED: the canvas takes the corner too for a let-go press (letGoAway).
  const FIXED: bool

  pure val MINPOS = 10
  pure val MAXPOS = 12
  pure val POS = MINPOS.to(MAXPOS)
  // Where MyGo lets a canceled press go.
  pure val FAR = -1000000
  pure val CORNER = 0
  // Fingers in a run, and on the screen at once.
  pure val MAXID = 3

  // A touch as UIKit tells it: the finger and where it is.
  type Touch = Down({ id: int, x: int }) | Moved({ id: int, x: int }) | Up({ id: int, x: int })

  // A pointer event the canvas hears from MyGo.
  type PEv = Press(int) | Move(int) | Release(int) | Cancel

  // MyGo's surface: the fingers it knows, and the one pressing.
  type Surface = { down: int -> int, touching: bool, primary: int }

  // The app's state of the fingers (app in main.go and gesture.go).
  type App = {
    fingersDown: int, // as the pencil module last told
    onCanvas: bool,   // fingerOnCanvas
    panning: bool,
    panLast: int,
    two: bool,        // two.on
    sum0: int,        // where the two fingers were, summed
    v0: int,          // the view then
    view: int,
    delta: int,       // the largest move of the view in the last step
  }

  var fingers: int -> int // on the screen: finger to place
  var nextId: int
  var toSurface: List[Touch]
  var toNative: List[Touch]
  var surface: Surface
  var native: int -> int // the fingers the pencil module knows
  var app: App

  pure def abs(v: int): int = if (v < 0) -v else v

  // letGoAway.
  pure def away(x: int): bool = x == FAR or (FIXED and x == CORNER)

  // The app hears a pointer event (pointer, for a finger, the pencil
  // drawing: fingers pan).
  pure def onPointer(a: App, ev: PEv): App = match ev {
    | Press(x) => { ...a, onCanvas: true, panning: true, panLast: x }
    | Move(x) =>
      if (not(a.panning) or away(x) or a.two or a.fingersDown >= 2) a
      else {
        val d = 2 * (x - a.panLast)
        { ...a, view: a.view + d, panLast: x, delta: if (abs(d) > a.delta) abs(d) else a.delta }
      }
    | Release(x) => { ...a, panning: false }
    | Cancel => { ...a, panning: false }
  }

  // The app hears the fingers on the screen (fingers, twoFingers).
  pure def onFingers(a: App, fs: int -> int): App =
    val n = fs.keys().size()
    val sum = fs.keys().fold(0, (s, k) => s + fs.get(k))
    val a1 =
      if (n == 2 and not(a.two) and a.onCanvas) { ...a, two: true, sum0: sum, v0: a.view, panning: false }
      else if (n == 2 and a.two) {
        val v = a.v0 + sum - a.sum0
        { ...a, view: v, delta: if (abs(v - a.view) > a.delta) abs(v - a.view) else a.delta }
      }
      else a
    val a2 = if (n != 2) { ...a1, two: false } else a1
    val a3 = if (n == 0) { ...a2, onCanvas: false } else a2
    { ...a3, fingersDown: n }

  // MyGo's surface hears a touch, and tells the canvas (surface.touch); a
  // canceled press goes to where.
  pure def onTouch(s: Surface, t: Touch, where: int): (Surface, List[PEv]) = match t {
    | Down(d) =>
      val down = s.down.put(d.id, d.x)
      val n = down.keys().size()
      if (n == 2 and s.touching) ({ ...s, down: down, touching: false }, [Move(where), Cancel])
      else if (n == 1) ({ down: down, touching: true, primary: d.id }, [Press(d.x)])
      else ({ ...s, down: down }, [])
    | Moved(m) =>
      val down = s.down.put(m.id, m.x)
      if (down.keys().size() == 1 and s.touching and m.id == s.primary) ({ ...s, down: down }, [Move(m.x)])
      else ({ ...s, down: down }, []) // two fingers: a pinch, not the press
    | Up(u) =>
      val down = s.down.keys().exclude(Set(u.id)).mapBy(k => s.down.get(k))
      if (s.touching and u.id == s.primary) ({ ...s, down: down, touching: false }, [Release(u.x)])
      else ({ ...s, down: down }, [])
  }

  pure def touchId(t: Touch): int = match t { | Down(d) => d.id | Moved(m) => m.id | Up(u) => u.id }

  action init = all {
    fingers' = Map(),
    nextId' = 1,
    toSurface' = [],
    toNative' = [],
    surface' = { down: Map(), touching: false, primary: 0 },
    native' = Map(),
    app' = { fingersDown: 0, onCanvas: false, panning: false, panLast: 0, two: false, sum0: 0, v0: 0, view: 0, delta: 0 },
  }

  // UIKit tells a touch to both.
  action tell(f: int -> int, t: Touch): bool = all {
    fingers' = f,
    toSurface' = toSurface.append(t),
    toNative' = toNative.append(t),
    surface' = surface,
    native' = native,
    app' = { ...app, delta: 0 },
  }

  action fingerDown = all {
    fingers.keys().size() < 2,
    nextId <= MAXID,
    nondet x = POS.oneOf()
    all { tell(fingers.put(nextId, x), Down({ id: nextId, x: x })), nextId' = nextId + 1 },
  }

  action fingerMoves = all {
    fingers.keys().size() > 0,
    nondet id = fingers.keys().oneOf()
    nondet x = POS.oneOf()
    all { abs(x - fingers.get(id)) == 1, tell(fingers.put(id, x), Moved({ id: id, x: x })), nextId' = nextId },
  }

  action fingerUp = all {
    fingers.keys().size() > 0,
    nondet id = fingers.keys().oneOf()
    all {
      tell(fingers.keys().exclude(Set(id)).mapBy(k => fingers.get(k)), Up({ id: id, x: fingers.get(id) })),
      nextId' = nextId,
    },
  }

  // MyGo hears the next touch.
  action surfaceHears = all {
    toSurface.length() > 0,
    nondet where = Set(FAR, CORNER).oneOf()
    val r = onTouch(surface, toSurface.head(), where)
    all {
      surface' = r._1,
      app' = r._2.foldl({ ...app, delta: 0 }, (a, ev) => onPointer(a, ev)),
      toSurface' = toSurface.tail(),
      toNative' = toNative,
      native' = native,
      fingers' = fingers,
      nextId' = nextId,
    },
  }

  // The pencil module hears the next touch.
  action nativeHears = all {
    toNative.length() > 0,
    val t = toNative.head()
    val n = match t {
      | Down(d) => native.put(d.id, d.x)
      | Moved(m) => native.put(m.id, m.x)
      | Up(u) => native.keys().exclude(Set(u.id)).mapBy(k => native.get(k))
    }
    all {
      native' = n,
      app' = onFingers({ ...app, delta: 0 }, n),
      toNative' = toNative.tail(),
      toSurface' = toSurface,
      surface' = surface,
      fingers' = fingers,
      nextId' = nextId,
    },
  }

  action step = any { fingerDown, fingerMoves, fingerUp, surfaceHears, nativeHears }

  // The view moves by no more than a finger could: the paper stays under
  // the fingers.
  val noJump = app.delta <= 2 * (MAXPOS - MINPOS)
}

module touchFixed {
  import touch(FIXED = true).*
}

module touchOld {
  import touch(FIXED = false).*
}
