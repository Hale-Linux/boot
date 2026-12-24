// Package paint makes the small transparent pictures the splash and the boot menu are put together from.
package paint

import (
	"bytes"
	"image"
	"image/png"
	"math"

	"github.com/Hale-Linux/brand"
	"github.com/Hale-Linux/brand/draw"
	"github.com/Hale-Linux/brand/sky"
	"github.com/Hale-Linux/brand/typeset"
)

// Picture is transparent where nothing was painted.
type Picture struct{ c *draw.Canvas }

// New returns an empty picture.
func New(w, h int) *Picture { return &Picture{draw.NewCanvas(w, h)} }

// Path paints an area.
func (p *Picture) Path(o draw.Path, c brand.Color, opacity float64) {
	m := draw.NewMask(p.c.W, p.c.H)
	m.Fill(o)
	p.c.Paint(m, c, opacity)
}

// Fade paints a level bar whose opacity follows a function of 0 (left) to 1 (right).
func (p *Picture) Fade(y, h float64, c brand.Color, opacity func(float64) float64) {
	l := c.Linear()
	for j := range p.c.H {
		cover := math.Min(float64(j+1), y+h) - math.Max(float64(j), y)
		if cover <= 0 {
			continue
		}
		for i := range p.c.W {
			p.c.Over(j*p.c.W+i, l, cover*c.Alpha()*opacity((float64(i)+.5)/float64(p.c.W)))
		}
	}
}

// Image returns the result.
func (p *Picture) Image() *image.NRGBA { return p.c.Image() }

// Text sets a line in a picture that fits it. The baseline is at the returned height, and all lines
// of one style have the same height, so that they can replace each other.
func Text(s typeset.Style, words string, c brand.Color) (img *image.NRGBA, baseline int, err error) {
	o, width, err := s.Line(words)
	if err != nil {
		return nil, 0, err
	}
	up, down := int(math.Ceil(s.Size)), int(math.Ceil(s.Size*.3))
	p := New(int(math.Ceil(width))+2, up+down)
	p.Path(o.Transform(1, 1, float64(up)), c, 1)
	return p.Image(), up, nil
}

// Soft goes from 0 to 1 without a corner at either end.
func Soft(x float64) float64 { x = min(1, max(0, x)); return x * x * (3 - 2*x) }

// Glow is the light around a ring of radius r, as in the wallpaper: strongest above, on the left. It
// is so weak that it has to be dithered.
func Glow(side int, r float64) *image.NRGBA {
	t := brand.Load()
	out := image.NewNRGBA(image.Rect(0, 0, side, side))
	warm, cool := t.Sky.Night.WarmEdge, t.Sky.Night.CoolGlow
	mid := float64(side) / 2
	for y := range side {
		for x := range side {
			dx, dy := float64(x)+.5-mid, float64(y)+.5-mid
			dist, edge := math.Hypot(dx, dy)-r, mid-r
			if dist <= -r*.25 || dist >= edge {
				continue
			}
			lit := .5 + .5*math.Cos(math.Atan2(dy, dx)-(-125*math.Pi/180))
			a := .16 * (.3 + .7*lit) * math.Exp(-math.Abs(dist)/(r*.2)) * Soft((edge-dist)/(edge*.6))
			if dist < 0 {
				a *= math.Exp(dist / (r * .05))
			}
			k := math.Exp(-math.Max(0, dist) / (r * .12))
			mix := func(p, q uint8) uint8 { return uint8(float64(q) + (float64(p)-float64(q))*k) }
			i := out.PixOffset(x, y)
			out.Pix[i], out.Pix[i+1], out.Pix[i+2] = mix(warm.R, cool.R), mix(warm.G, cool.G), mix(warm.B, cool.B)
			out.Pix[i+3] = sky.Quantize(a*255, x, y)
		}
	}
	return out
}

// PNG packs a picture.
func PNG(m image.Image) ([]byte, error) {
	var b bytes.Buffer
	err := (&png.Encoder{CompressionLevel: png.BestCompression}).Encode(&b, m)
	return b.Bytes(), err
}
