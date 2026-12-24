package draw

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"

	"github.com/Hale-Linux/brand"
)

// Canvas is a picture in linear light with premultiplied alpha.
type Canvas struct {
	W, H int
	Pix  [][4]float32
}

// NewCanvas returns a transparent picture.
func NewCanvas(w, h int) *Canvas { return &Canvas{w, h, make([][4]float32, w*h)} }

// Paint lays a colour over the picture where the mask is, with an extra opacity.
func (c *Canvas) Paint(m *Mask, col brand.Color, opacity float64) {
	l := col.Linear()
	a := col.Alpha() * opacity
	for i, v := range m.A {
		if v != 0 {
			c.Over(i, l, float64(v)*a)
		}
	}
}

// Over lays one linear colour with straight alpha a over pixel i.
func (c *Canvas) Over(i int, l [3]float64, a float64) {
	p := &c.Pix[i]
	k := float32(1 - a)
	for j := range 3 {
		p[j] = p[j]*k + float32(l[j]*a)
	}
	p[3] = p[3]*k + float32(a)
}

// Add adds light to pixel i without covering what is there.
func (c *Canvas) Add(i int, l [3]float64) {
	for j := range 3 {
		c.Pix[i][j] += float32(l[j])
	}
}

// Image converts to 8-bit sRGB with straight alpha.
func (c *Canvas) Image() *image.NRGBA {
	out := image.NewNRGBA(image.Rect(0, 0, c.W, c.H))
	for i, p := range c.Pix {
		a := float64(p[3])
		if a <= 0 {
			continue
		}
		v := func(x float32) uint8 {
			return uint8(math.Round(255 * brand.FromLinear(math.Min(1, math.Max(0, float64(x)/a)))))
		}
		out.SetNRGBA(i%c.W, i/c.W, color.NRGBA{v(p[0]), v(p[1]), v(p[2]), uint8(math.Round(255 * math.Min(1, a)))})
	}
	return out
}

// PNG encodes a picture as small as the standard library can.
func PNG(m image.Image) ([]byte, error) {
	var b bytes.Buffer
	e := png.Encoder{CompressionLevel: png.BestCompression}
	err := e.Encode(&b, m)
	return b.Bytes(), err
}
