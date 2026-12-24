// Package draw holds the little vector graphics the generators need: paths in SVG notation, strokes
// turned into outlines, and a rasteriser with exact horizontal and 16-fold vertical coverage.
package draw

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Point is a position; y grows downwards as in SVG.
type Point struct{ X, Y float64 }

func (p Point) add(q Point) Point      { return Point{p.X + q.X, p.Y + q.Y} }
func (p Point) sub(q Point) Point      { return Point{p.X - q.X, p.Y - q.Y} }
func (p Point) mul(f float64) Point    { return Point{p.X * f, p.Y * f} }
func (p Point) length() float64        { return math.Hypot(p.X, p.Y) }
func lerp(a, b Point, t float64) Point { return a.add(b.sub(a).mul(t)) }

// Line is a run of straight pieces.
type Line struct {
	Points []Point
	Closed bool
}

// Path is a set of lines and curves, already cut into straight pieces.
type Path []Line

// tolerance is the largest distance between a curve and the pieces that replace it, in units of the path.
const tolerance = 0.004

// MustParse is Parse for path data written in the program itself.
func MustParse(d string) Path {
	p, err := Parse(d)
	if err != nil {
		panic(err)
	}
	return p
}

// Parse reads the d attribute of an SVG path.
func Parse(d string) (Path, error) {
	s := scanner{s: d}
	var (
		out        Path
		cur, start Point
		ctrl       Point // last control point, for S and T
		prev       byte
		cmd        byte
	)
	add := func(p Point) {
		if len(out) == 0 || out[len(out)-1].Closed {
			out = append(out, Line{Points: []Point{cur}})
		}
		l := &out[len(out)-1]
		if p != l.Points[len(l.Points)-1] {
			l.Points = append(l.Points, p)
		}
		cur = p
	}
	for {
		if c, ok := s.command(); ok {
			cmd = c
		} else if s.end() {
			break
		} else if cmd == 0 || cmd == 'Z' || cmd == 'z' {
			return nil, fmt.Errorf("draw: unexpected %q in path", s.rest())
		}
		base := Point{}
		if cmd >= 'a' {
			base = cur
		}
		pt := func() Point { return Point{s.number(), s.number()}.add(base) }
		switch cmd {
		case 'M', 'm':
			cur = pt()
			start = cur
			out = append(out, Line{Points: []Point{cur}})
			cmd-- // further pairs are lines: M becomes L, m becomes l
		case 'L', 'l':
			add(pt())
		case 'H':
			add(Point{s.number(), cur.Y})
		case 'h':
			add(Point{cur.X + s.number(), cur.Y})
		case 'V':
			add(Point{cur.X, s.number()})
		case 'v':
			add(Point{cur.X, cur.Y + s.number()})
		case 'C', 'c', 'S', 's':
			c1 := cur
			if cmd == 'C' || cmd == 'c' {
				c1 = pt()
			} else if strings.IndexByte("CcSs", prev) >= 0 {
				c1 = cur.mul(2).sub(ctrl)
			}
			c2, to := pt(), pt()
			ctrl = c2
			cubic(cur, c1, c2, to, add)
		case 'Q', 'q', 'T', 't':
			c := cur
			if cmd == 'Q' || cmd == 'q' {
				c = pt()
			} else if strings.IndexByte("QqTt", prev) >= 0 {
				c = cur.mul(2).sub(ctrl)
			}
			to := pt()
			ctrl = c
			from := cur
			cubic(from, lerp(from, c, 2.0/3), lerp(to, c, 2.0/3), to, add)
		case 'A', 'a':
			rx, ry, rot := s.number(), s.number(), s.number()
			large, sweep := s.flag(), s.flag()
			arc(cur, rx, ry, rot, large, sweep, pt(), add)
		case 'Z', 'z':
			if len(out) > 0 {
				l := &out[len(out)-1]
				if n := len(l.Points); n > 1 && l.Points[n-1] == l.Points[0] {
					l.Points = l.Points[:n-1]
				}
				l.Closed = true
			}
			cur = start
		default:
			return nil, fmt.Errorf("draw: unknown path command %q", cmd)
		}
		if s.err != nil {
			return nil, s.err
		}
		prev = cmd
	}
	return out, nil
}

func cubic(a, b, c, d Point, add func(Point)) {
	// the second difference bounds how far a chord can be from the curve
	dd := math.Max(a.sub(b.mul(2)).add(c).length(), b.sub(c.mul(2)).add(d).length())
	n := int(math.Ceil(math.Sqrt(dd * 0.75 / tolerance)))
	n = max(1, min(n, 400))
	for i := 1; i <= n; i++ {
		t := float64(i) / float64(n)
		p, q, r := lerp(a, b, t), lerp(b, c, t), lerp(c, d, t)
		add(lerp(lerp(p, q, t), lerp(q, r, t), t))
	}
}

// arc follows the endpoint notation of SVG 1.1, appendix F.6.
func arc(from Point, rx, ry, rot float64, large, sweep bool, to Point, add func(Point)) {
	rx, ry = math.Abs(rx), math.Abs(ry)
	if rx == 0 || ry == 0 || from == to {
		add(to)
		return
	}
	sin, cos := math.Sincos(rot * math.Pi / 180)
	h := from.sub(to).mul(0.5)
	x1, y1 := cos*h.X+sin*h.Y, -sin*h.X+cos*h.Y
	if l := x1*x1/(rx*rx) + y1*y1/(ry*ry); l > 1 {
		rx, ry = rx*math.Sqrt(l), ry*math.Sqrt(l)
	}
	k := (rx*rx*ry*ry - rx*rx*y1*y1 - ry*ry*x1*x1) / (rx*rx*y1*y1 + ry*ry*x1*x1)
	k = math.Sqrt(math.Max(0, k))
	if large == sweep {
		k = -k
	}
	cx1, cy1 := k*rx*y1/ry, -k*ry*x1/rx
	m := lerp(from, to, 0.5)
	c := Point{cos*cx1 - sin*cy1 + m.X, sin*cx1 + cos*cy1 + m.Y}
	a0 := math.Atan2((y1-cy1)/ry, (x1-cx1)/rx)
	a1 := math.Atan2((-y1-cy1)/ry, (-x1-cx1)/rx)
	da := a1 - a0
	if sweep && da < 0 {
		da += 2 * math.Pi
	} else if !sweep && da > 0 {
		da -= 2 * math.Pi
	}
	r := math.Max(rx, ry)
	step := 2 * math.Acos(math.Max(0.5, 1-tolerance/r))
	n := max(1, int(math.Ceil(math.Abs(da)/step)))
	for i := 1; i < n; i++ {
		s, co := math.Sincos(a0 + da*float64(i)/float64(n))
		add(Point{c.X + cos*rx*co - sin*ry*s, c.Y + sin*rx*co + cos*ry*s})
	}
	add(to)
}

type scanner struct {
	s   string
	i   int
	err error
}

func (s *scanner) skip() {
	for s.i < len(s.s) && strings.IndexByte(" ,\t\r\n", s.s[s.i]) >= 0 {
		s.i++
	}
}

func (s *scanner) end() bool    { s.skip(); return s.i >= len(s.s) }
func (s *scanner) rest() string { return s.s[s.i:min(len(s.s), s.i+12)] }

func (s *scanner) command() (byte, bool) {
	s.skip()
	if s.i < len(s.s) {
		if c := s.s[s.i]; c != 'e' && c != 'E' && (c|0x20 >= 'a' && c|0x20 <= 'z') {
			s.i++
			return c, true
		}
	}
	return 0, false
}

func (s *scanner) flag() bool {
	s.skip()
	if s.i < len(s.s) && (s.s[s.i] == '0' || s.s[s.i] == '1') {
		s.i++
		return s.s[s.i-1] == '1'
	}
	s.fail("a flag")
	return false
}

func (s *scanner) number() float64 {
	s.skip()
	j, dot := s.i, false
	if j < len(s.s) && (s.s[j] == '-' || s.s[j] == '+') {
		j++
	}
	for ; j < len(s.s); j++ {
		c := s.s[j]
		if c == '.' && !dot {
			dot = true
		} else if c < '0' || c > '9' {
			break
		}
	}
	v, err := strconv.ParseFloat(s.s[s.i:j], 64)
	if err != nil {
		s.fail("a number")
		return 0
	}
	s.i = j
	return v
}

func (s *scanner) fail(want string) {
	if s.err == nil {
		s.err = fmt.Errorf("draw: expected %s at %q", want, s.rest())
	}
}

// Transform returns the path scaled by f and then moved by (x, y).
func (p Path) Transform(f, x, y float64) Path {
	out := make(Path, len(p))
	for i, l := range p {
		pts := make([]Point, len(l.Points))
		for j, q := range l.Points {
			pts[j] = Point{q.X*f + x, q.Y*f + y}
		}
		out[i] = Line{pts, l.Closed}
	}
	return out
}

// Bounds returns the smallest box around the path; ok is false for an empty path.
func (p Path) Bounds() (lo, hi Point, ok bool) {
	lo, hi = Point{math.Inf(1), math.Inf(1)}, Point{math.Inf(-1), math.Inf(-1)}
	for _, l := range p {
		for _, q := range l.Points {
			lo = Point{math.Min(lo.X, q.X), math.Min(lo.Y, q.Y)}
			hi = Point{math.Max(hi.X, q.X), math.Max(hi.Y, q.Y)}
			ok = true
		}
	}
	return lo, hi, ok
}

// Curve is a point of a TrueType contour: on the curve, or a control point beside it.
type Curve struct {
	At Point
	On bool
}

// Contour closes a run of quadratic curves into a line.
func Contour(pts []Curve) Line {
	if len(pts) == 0 {
		return Line{Closed: true}
	}
	out := Line{Closed: true}
	add := func(p Point) {
		if k := len(out.Points); k == 0 || p != out.Points[k-1] {
			out.Points = append(out.Points, p)
		}
	}
	walk(pts, add, add, func(from, c, to Point) {
		steps := max(2, min(32, int(math.Ceil(math.Sqrt(from.sub(c.mul(2)).add(to).length()/(8*tolerance)*2)))))
		for i := 1; i <= steps; i++ {
			t := float64(i) / float64(steps)
			add(lerp(lerp(from, c, t), lerp(c, to, t), t))
		}
	})
	if k := len(out.Points); k > 1 && out.Points[k-1] == out.Points[0] {
		out.Points = out.Points[:k-1]
	}
	return out
}

// ContourData writes the same as SVG path data, with number as the form of a coordinate.
func ContourData(pts []Curve, number func(float64) string) string {
	var b strings.Builder
	at := func(p Point) string { return number(p.X) + " " + number(p.Y) }
	if len(pts) == 0 {
		return ""
	}
	walk(pts, func(p Point) { b.WriteString("M" + at(p)) }, func(p Point) { b.WriteString("L" + at(p)) },
		func(_, c, to Point) { b.WriteString("Q" + at(c) + " " + at(to)) })
	return b.String() + "Z"
}

// walk goes along a contour. Between two control points lies a point on the curve that the font does
// not write down.
func walk(pts []Curve, move, line func(Point), quad func(from, c, to Point)) {
	n := len(pts)
	first := pts[0].At
	if !pts[0].On {
		if first = pts[n-1].At; !pts[n-1].On {
			first = lerp(pts[0].At, pts[n-1].At, .5)
		}
	}
	cur := first
	move(first)
	var ctrl *Point
	for i := range n + 1 {
		p := pts[i%n]
		switch {
		case i == 0 && p.On:
		case i == n && !pts[0].On:
			if ctrl != nil {
				quad(cur, *ctrl, first)
			}
		case p.On && ctrl != nil:
			quad(cur, *ctrl, p.At)
			cur, ctrl = p.At, nil
		case p.On:
			if i < n {
				line(p.At)
			}
			cur = p.At
		default:
			if ctrl != nil {
				mid := lerp(*ctrl, p.At, .5)
				quad(cur, *ctrl, mid)
				cur = mid
			}
			q := p.At
			ctrl = &q
		}
	}
}
