// Package sky paints the two skies of Hale: the night with its ring of moonlight behind thin cloud,
// and the pale morning with the bronze ring around the sun.
//
// The pictures follow the physics of a 22° halo: a sharp and warm inner edge, a glow that fades slowly
// outward, a slightly darker sky inside. Lengths are given for a screen 1080 units high and scaled to
// the picture, so every size shows the same sky.
package sky

import (
	"image"
	"math"
	"runtime"
	"sync"

	"github.com/Hale-Linux/brand"
)

// Mood selects the sky.
type Mood int

const (
	Night Mood = iota
	Day
)

// Where the ring stands in the reference picture of 1920x1080. The clouds are fixed to it.
const (
	refX, refY, refR = 1180.0, 700.0, 600.0
	refH             = 1080.0
)

// Scene is a sky of a certain size.
type Scene struct {
	W, H int
	Mood Mood
	Ring bool // without: the plain sky, for screens that draw their own ring
	Look Look // another picture instead of the sky of the desktop
}

// view is the position of a scene: the ring in pixels, and pixels per unit.
type view struct{ cx, cy, unit float64 }

// view fits the ring to the shape of the screen. It stands right of the middle and goes below the
// lower edge, like a moon that has just risen; on upright screens it is as wide as the screen.
func (s Scene) view() view {
	w, h := float64(s.W), float64(s.H)
	if h > w {
		unit := .47 * w / refR
		return view{.54 * w, h - .74*refR*unit, unit}
	}
	return view{w * refX / 1920, h * refY / refH, h / refH}
}

// Circle returns the centre and radius of the ring in pixels.
func (s Scene) Circle() (x, y, r float64) {
	v := s.view()
	return v.cx, v.cy, refR * v.unit
}

// Paint draws the picture with 8 bits for each colour.
func (s Scene) Paint() *image.RGBA {
	out := image.NewRGBA(image.Rect(0, 0, s.W, s.H))
	s.each(func(x, y int, c [3]float64) {
		p := out.Pix[y*out.Stride+4*x:]
		for i := range 3 {
			p[i] = Quantize(c[i], x, y)
		}
		p[3] = 255
	})
	return out
}

// PaintDeep draws the picture with 16 bits for each colour, for encoders that keep them.
func (s Scene) PaintDeep() *image.RGBA64 {
	out := image.NewRGBA64(image.Rect(0, 0, s.W, s.H))
	s.each(func(x, y int, c [3]float64) {
		p := out.Pix[y*out.Stride+8*x:]
		for i := range 3 {
			v := uint16(math.Round(math.Min(255, math.Max(0, c[i])) * 257))
			p[2*i], p[2*i+1] = uint8(v>>8), uint8(v)
		}
		p[6], p[7] = 255, 255
	})
	return out
}

// colors returns the function that gives the colour of every point, 0 to 255.
func (s Scene) colors() func(x, y float64) [3]float64 {
	if s.Look != "" {
		return s.look()
	}
	if s.Mood == Day {
		return s.day(s.view())
	}
	return s.night(s.view())
}

// Ends returns the average colours of the plain sky at its upper and lower edge, 0 to 1, for screens
// that can only draw an even gradient.
func Ends(m Mood) (top, bottom [3]float64) {
	s := Scene{W: 96, H: 54, Mood: m}
	color := s.colors()
	for x := range s.W {
		a, b := color(float64(x)+.5, .5), color(float64(x)+.5, float64(s.H)-.5)
		for i := range 3 {
			top[i] += a[i] / 255 / float64(s.W)
			bottom[i] += b[i] / 255 / float64(s.W)
		}
	}
	return top, bottom
}

// each calculates every pixel, 0 to 255, and hands it to put.
func (s Scene) each(put func(x, y int, c [3]float64)) {
	color := s.colors()
	var wg sync.WaitGroup
	rows := make(chan int)
	for range runtime.NumCPU() {
		wg.Go(func() {
			for y := range rows {
				for x := range s.W {
					put(x, y, color(float64(x)+.5, float64(y)+.5))
				}
			}
		})
	}
	for y := range s.H {
		rows <- y
	}
	close(rows)
	wg.Wait()
}

// tint is a colour as light, with its strongest part at 1.
func tint(c brand.Color) [3]float64 {
	l := c.Linear()
	m := math.Max(l[0], math.Max(l[1], l[2]))
	return [3]float64{l[0] / m, l[1] / m, l[2] / m}
}

func srgb(l [3]float64) [3]float64 {
	for i, v := range l {
		l[i] = 255 * brand.FromLinear(math.Min(1, math.Max(0, v)))
	}
	return l
}

// Samples returns the colour at 8 by 6 points and at 8 points on the ring, rounded. They show whether
// a stored picture was made by this version.
func (s Scene) Samples() []float64 {
	v, color := s.view(), s.colors()
	var out []float64
	add := func(x, y float64) {
		for _, c := range color(x, y) {
			out = append(out, math.Round(c*1000)/1000)
		}
	}
	for j := range 6 {
		for i := range 8 {
			add((float64(i)+.5)*float64(s.W)/8, (float64(j)+.5)*float64(s.H)/6)
		}
	}
	for i := range 8 {
		sin, cos := math.Sincos(float64(i) * math.Pi / 4)
		add(v.cx+refR*v.unit*cos, v.cy+refR*v.unit*sin)
	}
	return out
}
