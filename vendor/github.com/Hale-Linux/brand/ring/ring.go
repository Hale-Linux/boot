// Package ring draws the ring of Hale, in its four states and in between.
//
// A ring lives in a square box of side D and touches its edges. Angles are in degrees, 0 points to
// the right and they grow clockwise, as in SVG.
package ring

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/Hale-Linux/brand"
	"github.com/Hale-Linux/brand/draw"
)

// Shape is one part of a drawing: a path that is stroked with a round pen, or filled when Stroke is 0.
type Shape struct {
	D      string
	Stroke float64
}

// Outline returns the area the shapes cover, for the rasteriser.
func Outline(shapes ...Shape) (out draw.Path) {
	for _, s := range shapes {
		p := draw.MustParse(s.D)
		if s.Stroke > 0 {
			p = p.Stroke(s.Stroke)
		}
		out = append(out, p...)
	}
	return out
}

func at(cx, cy, r, deg float64) draw.Point {
	s, c := math.Sincos(deg * math.Pi / 180)
	return draw.Point{X: cx + r*c, Y: cy + r*s}
}

// Num writes a coordinate with at most three decimals.
func Num(v float64) string {
	s := strconv.FormatFloat(math.Round(v*1000)/1000, 'f', -1, 64)
	if s == "-0" {
		return "0"
	}
	return s
}

func pt(p draw.Point) string { return Num(p.X) + " " + Num(p.Y) }

// Arc is a part of a circle, from one angle clockwise to a larger one, less than a full turn.
func Arc(cx, cy, r, from, to float64) string {
	large := 0
	if to-from > 180 {
		large = 1
	}
	return fmt.Sprintf("M%sA%s %s 0 %d 1 %s", pt(at(cx, cy, r, from)), Num(r), Num(r), large, pt(at(cx, cy, r, to)))
}

// Circle is a full circle as path data.
func Circle(cx, cy, r float64) string {
	return fmt.Sprintf("M%s %sa%s %s 0 1 1 %s 0a%s %s 0 1 1 %s 0z",
		Num(cx-r), Num(cy), Num(r), Num(r), Num(2*r), Num(r), Num(r), Num(-2*r))
}

// Idle is the closed ring: nothing is going on.
func Idle(d, stroke float64) []Shape {
	return []Shape{{Circle(d/2, d/2, (d-stroke)/2), stroke}}
}

// Open is the ring with one clean gap: it waits for the person. gap is its width in degrees, the
// brand's own is OpenGap.
func Open(d, stroke, gap float64) []Shape {
	if gap <= 0 {
		return Idle(d, stroke)
	}
	a := brand.Load().Ring.OpenAt
	return []Shape{{Arc(d/2, d/2, (d-stroke)/2, a+gap/2, a+360-gap/2), stroke}}
}

// OpenGap is how far the waiting ring is open.
func OpenGap() float64 { return brand.Load().Ring.OpenGap }

// Heavy is the part of the working ring that travels. Its outer edge follows the circle, its weight
// grows inward from a thin tail to a round head at the angle head.
func Heavy(d, stroke, head float64) Shape {
	t := brand.Load().Ring
	c := d / 2
	full := stroke * t.WorkingWeight
	const steps = 40
	weight := func(t float64) float64 { return stroke*.9 + (full-stroke*.9)*math.Pow(t, 1.15) }
	half := weight(1) / 2
	end := head - half/(c-half)*180/math.Pi // so that the round head stops at the angle
	var outer, inner []string
	for i := range steps + 1 {
		f := float64(i) / steps
		a := end - t.WorkingArc*(1-f)
		outer = append(outer, pt(at(c, c, c, a)))
		inner = append(inner, pt(at(c, c, c-weight(f), a)))
	}
	var b strings.Builder
	b.WriteString("M" + strings.Join(outer, "L"))
	fmt.Fprintf(&b, "A%s %s 0 0 1 %s", Num(half), Num(half), inner[steps])
	for i := steps - 1; i >= 0; i-- {
		b.WriteString("L" + inner[i])
	}
	b.WriteString("Z")
	return Shape{D: b.String()}
}

// Working is the thin ring together with its heavy part.
func Working(d, stroke, head float64) []Shape {
	return append(Idle(d, stroke), Heavy(d, stroke, head))
}

// Overhang is how far the broken ring reaches beyond its box on the left and right, in parts of D.
const Overhang = 0.049

// Broken is the ring cut in two halves that slipped past each other: it did not work. apart goes
// from 0, a whole ring, to 1.
func Broken(d, stroke, apart float64) []Shape {
	if apart <= 0 {
		return Idle(d, stroke)
	}
	t := brand.Load().Ring
	c := d / 2
	r := (d-stroke)/2 - .075*d*apart
	slip := at(0, 0, t.BrokenSlip*d*apart, t.BrokenAngle)
	gap := at(0, 0, t.BrokenApart*d*apart, t.BrokenAngle+90)
	x, y := slip.X+gap.X, slip.Y+gap.Y
	return []Shape{
		{Arc(c+x, c+y, r, t.BrokenAngle, t.BrokenAngle+180), stroke},
		{Arc(c-x, c-y, r, t.BrokenAngle+180, t.BrokenAngle+360), stroke},
	}
}
