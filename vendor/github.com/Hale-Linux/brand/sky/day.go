package sky

import (
	"math"

	"github.com/Hale-Linux/brand"
)

// veil is the thin, level cloud of the morning: about 0 on average, 1 is one standard deviation.
func veil(x, y float64) float64 {
	sum, weight, square := 0.0, 1.0, 0.0
	w, h := 640.0, 120.0
	for o := range 5 {
		sum += weight * (noise(x/w+31.7*float64(o+1), y/h+11.3*float64(o+1)) - .5)
		square += weight * weight
		weight, w, h = weight*.55, w/2, h/2
	}
	return sum / math.Sqrt(square*.0362) // the variance of one layer
}

func (s Scene) day(v view) func(x, y float64) [3]float64 {
	t := brand.Load()
	rgb := func(c brand.Color) [3]float64 { return [3]float64{float64(c.R), float64(c.G), float64(c.B)} }
	top, middle, bottom := rgb(t.Sky.Day.Top), rgb(t.Sky.Day.Middle), rgb(t.Sky.Day.Bottom)
	light, warm, ring := rgb(t.Sky.Day.Light), rgb(t.Sky.Day.Warm), rgb(t.Moods.Day.Ring)
	return func(x, y float64) [3]float64 {
		dx, dy := (x-v.cx)/v.unit, (y-v.cy)/v.unit
		h := y / float64(s.H)
		t1, t2 := step(0, .58, h), step(.58, 1, h)
		fade := math.Min(1, math.Max(.15, 1.15-math.Abs(mix(-.55, 1.1, h))))
		n := veil(refX+dx, refY+dy) * fade * 1.75
		var c [3]float64
		for i := range c {
			c[i] = mix(mix(top[i], middle[i], t1), bottom[i], t2) + n*[3]float64{1, .98, .93}[i]
		}
		if !s.Ring {
			return c
		}
		d := math.Hypot(dx, dy)
		out := d - refR
		edge := math.Min(1, math.Max(0, out*v.unit+.5))
		far := math.Max(0, out)
		glow := .62 * edge * (.72*math.Exp(-far/48) + .28*math.Exp(-far/230))
		warmth := .34 * edge * math.Exp(-far/18)
		inside := 3.9 * (1 - edge) * (.55 + .45*(d/refR)*(d/refR))
		sun := 13 * math.Exp(-math.Pow(d/52, 1.15))
		disc := step(8.5, 5, d)
		line := math.Min(1, math.Max(0, (1.3-math.Abs(out+1.3))*v.unit+.5)) // the ring, 2.6 wide, its outer edge on the circle
		for i := range c {
			c[i] = mix(mix(c[i], light[i], glow), warm[i], warmth)
			c[i] += sun - inside*[3]float64{1.05, 1, .86}[i]
			c[i] = mix(mix(c[i], 255, disc), ring[i], line)
		}
		return c
	}
}
