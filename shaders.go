package main

import "github.com/egoist/mygo/ui/shader"

// strokeShader draws one segment of a stroke per instance.
//
// A stroke is a chain of segments a→b whose radius and pressure change
// linearly along them. Rather than meshing an outline, each segment's quad
// integrates a continuous line of round "stamps" over its own part of the
// stroke's length:
//
//	I = ∫ kernel(|q - c(s)| / r(s)) · deposition(s) · ds / r(s)
//
// and outputs alpha = 1 - exp(-I). Because transmittances multiply under
// source-over blending, the segments of a stroke compose exactly into
// 1 - exp(-ΣI): no seams or dark beads where segments meet, however short
// they are, and strokes darken as they overlap, as graphite does.
//
// The pencil's deposition follows the paper: a grain field fixed in world
// coordinates (so crossing strokes share the same tooth) is the height of
// the paper, and light pressure only reaches its peaks while heavy pressure
// fills the valleys too.
//
// Instance data (16 floats), in world units relative to the quad's corner:
//
//	0-3   a.x a.y b.x b.y
//	4-5   r0 r1         radius at a and b
//	6-7   p0 p1         pressure at a and b (0..1)
//	8-9   ox oy         world position of the quad's corner (for the grain)
//	10-12 r g b         color, not premultiplied
//	13    flow          density multiplier
//	14    kind          0 pencil, 1 ink, 2 pencil without the grain
//	15    faint         1 for a pencil that goes faint (deposit)
var strokeShader = shader.MustCompile(strokeSrc)

const strokeSrc = `package main

// Zoom is target units per world unit, and UnitPx device pixels per
// target unit.
var Zoom float
var UnitPx float
// Tooth is how much of the paper's grain a pencil catches on, of 1.
var Tooth float

` + grainCode + `
// deposit is how much graphite a pencil pressing at pr leaves where the
// paper is g high: the peaks take it first and the valleys more as the
// pressure grows, but even the hardest press leaves the deepest of them
// lighter, so the tooth always shows. A little reaches everywhere, so
// layers slowly fill it. A faint one goes on to next to nothing below half
// the pressure; above it the two are the same.
func deposit(g float, pr float, faint float) float {
	th := 0.62 - 0.4*pr
	floor := 0.15 + 0.3*pr*pr
	tone := 0.35 + 0.65*pr
	tone = mix(tone, mix(0.03, tone, smoothstep(0.0, 0.5, pr)), faint)
	return mix(floor, 1.0, smoothstep(th-0.35, th+0.35, g)) * tone
}

func Fragment(dst vec4, pos vec2) vec4 {
	q := pos / Zoom
	a := vec2(instanceData(0), instanceData(1))
	b := vec2(instanceData(2), instanceData(3))
	r0 := instanceData(4)
	r1 := instanceData(5)
	p0 := instanceData(6)
	p1 := instanceData(7)
	world := vec2(instanceData(8), instanceData(9)) + q
	col := vec3(instanceData(10), instanceData(11), instanceData(12))
	flow := instanceData(13)
	kind := instanceData(14)
	faint := instanceData(15)

	rmax := max(r0, r1)
	rmin := max(min(r0, r1), 0.0001)
	// Edge softness, in units of the radius: about a device pixel.
	soft := clamp(1.2/(rmin*Zoom*UnitPx), 0.06, 1.0)

	g := 0.5
	if kind < 0.5 {
		g = mix(0.5, grain(world), Tooth)
	}

	ab := b - a
	L := length(ab)
	I := 0.0
	flat := 1.0
	if L < 0.0001 {
		// A dot: a single stamp, as dense as a line's middle.
		x := length(q-a) / rmin
		k := 1.0 - smoothstep(1.0-soft, 1.0, x)
		dep := 1.0
		if kind < 0.5 || kind > 1.5 {
			dep = deposit(g, p0, faint)
		}
		I = 2.0 * k * dep
	} else {
		u := ab / L
		d := q - a
		tq := dot(d, u)
		perp := abs(d.x*u.y - d.y*u.x)
		if perp >= rmax {
			discard()
		}
		h := sqrt(rmax*rmax - perp*perp)
		if kind < 0.5 || kind > 1.5 {
			// A pencil's edge: what crosses less of the line would take
			// less graphite, a soft dome; partly evened, the edge holds.
			flat = pow(rmax/max(h, 0.2*rmax), 0.7)
		}
		s0 := max(0.0, tq-h)
		s1 := min(L, tq+h)
		if s1 <= s0 {
			discard()
		}
		n := int(clamp(ceil((s1-s0)/(rmin*0.3)), 2.0, 32.0))
		ds := (s1 - s0) / float(n)
		for i := 0; i < n; i++ {
			s := s0 + (float(i)+0.5)*ds
			t := s / L
			c := a + u*s
			r := mix(r0, r1, t)
			x := length(q-c) / r
			k := 1.0 - smoothstep(1.0-soft, 1.0, x)
			dep := 1.0
			if kind < 0.5 || kind > 1.5 {
				// A pencil; without the grain, its height is the mean.
				pr := mix(p0, p1, t)
				dep = deposit(g, pr, faint)
				// Rounder pencil body: a little lighter toward its edge.
				k *= 1.0 - 0.08*x*x
			}
			I += k * dep * ds / r
		}
	}
	I *= flow * flat
	if I <= 0.0 {
		discard()
	}
	alpha := 1.0 - exp(-I)
	return vec4(col*alpha, alpha)
}
`

// paperShader draws the sheet: a warm white with the same grain, shaded
// faintly so the tooth shows where nothing is drawn yet.
// grainCode is the paper's tooth, shared by the strokes and the sheet. It
// reads the uniforms Zoom and UnitPx.
const grainCode = `func hash(p vec2) float {
	p = mod(p, 289.0)
	return fract(sin(dot(p, vec2(127.1, 311.7))) * 43758.5453)
}

func vnoise(p vec2) float {
	i := floor(p)
	f := fract(p)
	u := f * f * (3.0 - 2.0*f)
	a := hash(i)
	b := hash(i + vec2(1, 0))
	c := hash(i + vec2(0, 1))
	d := hash(i + vec2(1, 1))
	return mix(mix(a, b, u.x), mix(c, d, u.x), u.y)
}

// octave is noise of cells 'cell' world units wide, faded to its mean as
// the cells shrink below a couple of device pixels, against aliasing.
func octave(w vec2, cell float) float {
	px := cell * Zoom * UnitPx
	fade := clamp(px/1.5-0.6, 0.0, 1.0)
	return mix(0.5, vnoise(w/cell), fade)
}

// grain is the paper's height at world position w, from 0 (valley) to 1
// (peak): fine tooth over a gentle unevenness.
func grain(w vec2) float {
	g := 0.40*octave(w, 1.1) +
		0.35*octave(w+vec2(17.3, 5.1), 0.55) +
		0.25*octave(w+vec2(37.0, 11.0), 4.0)
	return clamp((g-0.5)*1.5+0.5, 0.0, 1.0)
}
`

var paperShader = shader.MustCompile(paperSrc)

const paperSrc = `package main

var Zoom float
var UnitPx float
// Offset is where world (0, 0) is, in target units from the rectangle's
// corner.
var Offset vec2
var Paper vec3

` + grainCode + `

func Fragment(dst vec4, pos vec2) vec4 {
	w := (pos - Offset) / Zoom
	g := grain(w)
	shade := 0.965 + 0.035*g
	return vec4(Paper*shade, 1)
}
`

// tileShader draws a tile of the strokes on a turned view. MyGo draws an
// image under a transform with the whole of its shader, for every kind of
// shape, which over a full iPad screen takes most of the time of several
// frames; this reads the image and no more.
var tileShader = shader.MustCompile(tileSrc)

const tileSrc = `package main

// From is the image's pixel at the rectangle's corner, and Step its pixels
// a DIP.
var From vec2
var Step vec2

func Fragment(dst vec4, pos vec2) vec4 {
	// Kept half a pixel in: past the edge it would blend with nothing, and
	// the tiles' seams show.
	return image0Sample(clamp(From+pos*Step, vec2(0.5), image0Size()-0.5))
}
`

// dimShader dims the paper off the pages while they are edited: one color,
// Dim. MyGo fills a rectangle on a turned view with the whole of its
// shader, too slow over a full iPad screen, as for tileShader.
var dimShader = shader.MustCompile(dimSrc)

const dimSrc = `package main

var Dim vec4

func Fragment(dst vec4, pos vec2) vec4 {
	return vec4(Dim.rgb*Dim.a, Dim.a)
}
`

// lineShader draws straight pieces of a line, one an instance, with round
// ends: Ink, 2·Radius DIPs wide. Data: the ends ax ay bx by, in DIPs from
// the quad's corner (line.go).
var lineShader = shader.MustCompile(lineSrc)

const lineSrc = `package main

var Ink vec4
var Radius float
var UnitPx float

func Fragment(dst vec4, pos vec2) vec4 {
	a := vec2(instanceData(0), instanceData(1))
	ab := vec2(instanceData(2), instanceData(3)) - a
	d := pos - a
	t := clamp(dot(d, ab)/max(dot(ab, ab), 0.0001), 0.0, 1.0)
	k := clamp((Radius-length(d-ab*t))*UnitPx+0.5, 0.0, 1.0) * Ink.a
	return vec4(Ink.rgb*k, k)
}
`
