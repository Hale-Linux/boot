package sky

import "math"

// hash gives a random-looking number from 0 to 1 for two integers, always the same one.
func hash(i, j int32) float64 {
	h := uint32(i)*374761393 + uint32(j)*668265263
	h = (h ^ h>>13) * 1274126177
	return float64(h^h>>16) / 4294967296
}

func quintic(f float64) float64 { return f * f * f * (f*(f*6-15) + 10) }

// noise is smooth value noise with cells of size 1.
func noise(x, y float64) float64 {
	i, j := math.Floor(x), math.Floor(y)
	f, g := quintic(x-i), quintic(y-j)
	n, m := int32(i), int32(j)
	a, b, c, d := hash(n, m), hash(n+1, m), hash(n, m+1), hash(n+1, m+1)
	return a + (b-a)*f + (c-a)*g + (a-b-c+d)*f*g
}

// fbm adds n layers of noise, each finer and weaker than the one before.
func fbm(x, y float64, n int) float64 {
	sum, weight, total := 0.0, .5, 0.0
	for range n {
		sum += weight * noise(x, y)
		total += weight
		weight *= .5
		x, y = x*2.03+17.1, y*2.03+9.7
	}
	return sum / total
}

// step rises smoothly from 0 at a to 1 at b; a may be the larger one.
func step(a, b, x float64) float64 {
	x = math.Min(1, math.Max(0, (x-a)/(b-a)))
	return x * x * (3 - 2*x)
}

func mix(a, b, t float64) float64 { return a + (b-a)*t }

// Noise is n layers of smooth noise, each finer and weaker than the one before, from 0 to 1.
func Noise(x, y float64, n int) float64 { return fbm(x, y, n) }
