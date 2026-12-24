package draw

import (
	"math"
	"slices"
)

// Mask is a picture of coverage, 0 to 1 for each pixel.
type Mask struct {
	W, H int
	A    []float32
}

// NewMask returns an empty mask.
func NewMask(w, h int) *Mask { return &Mask{w, h, make([]float32, w*h)} }

const rows = 16 // samples of a pixel from top to bottom; sideways the coverage is exact

type crossing struct {
	x   float64
	dir int
}

// Fill adds the path, filled by the nonzero rule, to the mask. Where shapes meet, the larger
// coverage wins.
func (m *Mask) Fill(p Path) {
	type edge struct {
		x0, y0, x1, y1 float64
		dir            int
	}
	var edges []edge
	for _, l := range p {
		for i, a := range l.Points {
			b := l.Points[(i+1)%len(l.Points)]
			switch {
			case a.Y < b.Y:
				edges = append(edges, edge{a.X, a.Y, b.X, b.Y, 1})
			case a.Y > b.Y:
				edges = append(edges, edge{b.X, b.Y, a.X, a.Y, -1})
			}
		}
	}
	slices.SortFunc(edges, func(a, b edge) int {
		switch {
		case a.y0 < b.y0:
			return -1
		case a.y0 > b.y0:
			return 1
		}
		return 0
	})
	var (
		active []edge
		cross  []crossing
		line   = make([]float32, m.W+1)
		next   int
	)
	for y := range m.H {
		clear(line)
		touched := false
		for s := range rows {
			sy := float64(y) + (float64(s)+0.5)/rows
			for next < len(edges) && edges[next].y0 <= sy {
				active = append(active, edges[next])
				next++
			}
			active = slices.DeleteFunc(active, func(e edge) bool { return e.y1 <= sy })
			if len(active) == 0 {
				continue
			}
			touched = true
			cross = cross[:0]
			for _, e := range active {
				cross = append(cross, crossing{e.x0 + (e.x1-e.x0)*(sy-e.y0)/(e.y1-e.y0), e.dir})
			}
			slices.SortFunc(cross, func(a, b crossing) int {
				switch {
				case a.x < b.x:
					return -1
				case a.x > b.x:
					return 1
				}
				return 0
			})
			wind := 0
			for i, c := range cross {
				if wind != 0 {
					span(line[:m.W], cross[i-1].x, c.x)
				}
				wind += c.dir
			}
		}
		if touched {
			for x := range m.W {
				at := y*m.W + x
				m.A[at] = max(m.A[at], min(1, line[x]/rows))
			}
		}
	}
}

func span(line []float32, x0, x1 float64) {
	x0, x1 = math.Max(0, x0), math.Min(float64(len(line)), x1)
	if x1 <= x0 {
		return
	}
	i, j := int(x0), int(x1)
	if i == j {
		line[i] += float32(x1 - x0)
		return
	}
	line[i] += float32(float64(i+1) - x0)
	for k := i + 1; k < j; k++ {
		line[k]++
	}
	if j < len(line) {
		line[j] += float32(x1 - float64(j))
	}
}
