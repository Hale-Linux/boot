package sky

import (
	"math"
	"sync"
)

const tile = 64

// threshold is a tile of blue noise: every value from 0 to 1 occurs once and equal values are spread
// as evenly as possible. Rounding against it hides the steps of 8-bit colour without visible grain.
// It is made with Ulichney's void-and-cluster method.
var threshold = sync.OnceValue(func() *[tile * tile]float64 {
	const n = tile * tile
	const sigma = 1.5
	var near [n]float64
	for y := range tile {
		for x := range tile {
			dx, dy := min(x, tile-x), min(y, tile-y)
			near[y*tile+x] = math.Exp(-float64(dx*dx+dy*dy) / (2 * sigma * sigma))
		}
	}
	set := [n]bool{}
	energy := [n]float64{}
	flip := func(at int, on bool) {
		set[at] = on
		sign := 1.0
		if !on {
			sign = -1
		}
		ax, ay := at%tile, at/tile
		for i := range n {
			energy[i] += sign * near[((i/tile-ay+tile)%tile)*tile+(i%tile-ax+tile)%tile]
		}
	}
	// find returns the most crowded chosen point, or the loneliest free one
	find := func(on bool) int {
		best := -1
		for i := range n {
			if set[i] == on && (best < 0 || on && energy[i] > energy[best] || !on && energy[i] < energy[best]) {
				best = i
			}
		}
		return best
	}
	start := 0
	for i := range int32(n) {
		if hash(i, 77) < .1 {
			flip(int(i), true)
			start++
		}
	}
	for {
		from := find(true)
		flip(from, false)
		to := find(false)
		flip(to, true)
		if from == to {
			break
		}
	}
	rank := [n]int{}
	first, firstEnergy := set, energy
	for r := start - 1; r >= 0; r-- {
		at := find(true)
		flip(at, false)
		rank[at] = r
	}
	set, energy = first, firstEnergy
	for r := start; r < n; r++ {
		at := find(false)
		flip(at, true)
		rank[at] = r
	}
	out := new([n]float64)
	for i, r := range rank {
		out[i] = (float64(r) + .5) / n
	}
	return out
})

// Quantize rounds a value from 0 to 255 for the pixel (x, y) so that the average stays right.
func Quantize(v float64, x, y int) uint8 {
	v = math.Floor(v + threshold()[(y%tile)*tile+x%tile])
	return uint8(math.Min(255, math.Max(0, v)))
}
