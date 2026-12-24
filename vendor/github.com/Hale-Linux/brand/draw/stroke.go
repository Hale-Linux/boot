package draw

import "math"

// Stroke returns the outline of the path drawn with a round pen of the given width. The pieces may
// overlap; they all turn the same way, so the nonzero rule fills them as one shape.
func (p Path) Stroke(width float64) Path {
	r := width / 2
	var out Path
	for _, l := range p {
		pts := l.Points
		if len(pts) == 1 {
			out = append(out, disc(pts[0], r))
			continue
		}
		n := len(pts)
		if !l.Closed {
			n--
		}
		for i := range n {
			a, b := pts[i], pts[(i+1)%len(pts)]
			d := b.sub(a)
			if d.length() == 0 {
				continue
			}
			nrm := Point{-d.Y, d.X}.mul(r / d.length())
			out = append(out, Line{[]Point{a.sub(nrm), b.sub(nrm), b.add(nrm), a.add(nrm)}, true})
		}
		for i, q := range pts {
			if !l.Closed && (i == 0 || i == len(pts)-1) || turns(pts, i, l.Closed) {
				out = append(out, disc(q, r))
			}
		}
	}
	return out
}

// turns tells whether the line bends enough at point i to leave a gap between its pieces.
func turns(pts []Point, i int, closed bool) bool {
	n := len(pts)
	if !closed && (i == 0 || i == n-1) {
		return true
	}
	a, b := pts[i].sub(pts[(i+n-1)%n]), pts[(i+1)%n].sub(pts[i])
	la, lb := a.length(), b.length()
	return la > 0 && lb > 0 && math.Abs(a.X*b.Y-a.Y*b.X) > 1e-6*la*lb
}

func disc(c Point, r float64) Line {
	n := max(12, int(math.Ceil(math.Pi/math.Acos(math.Max(0.5, 1-tolerance/math.Max(r, tolerance*2))))))
	pts := make([]Point, n)
	for i := range pts {
		s, co := math.Sincos(2 * math.Pi * float64(i) / float64(n))
		pts[i] = Point{c.X + r*co, c.Y + r*s}
	}
	return Line{pts, true}
}

// Circle is a closed circle.
func Circle(x, y, r float64) Path { return Path{disc(Point{x, y}, r)} }

// Rect is a closed box.
func Rect(x, y, w, h float64) Path {
	return Path{{[]Point{{x, y}, {x + w, y}, {x + w, y + h}, {x, y + h}}, true}}
}
