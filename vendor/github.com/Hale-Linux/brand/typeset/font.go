// Package typeset turns words into outlines, for pictures that have to be drawn before the system
// can draw text itself: the logo, the boot screen and the contact sheets.
//
// It reads TrueType outlines, the Unicode mapping and pair kerning. That is all these pictures need;
// it is not a text engine.
package typeset

import (
	"encoding/binary"
	"errors"
	"fmt"

	"github.com/Hale-Linux/brand/draw"
)

// Font is an opened TrueType file.
type Font struct {
	data             []byte
	tables           map[string]table
	em               float64
	longLoca         bool
	glyphs, hMetrics int
	runes            map[rune]uint16
	pairs            []pairTable

	// Heights above the baseline, as parts of the em.
	Ascent, Descent, CapHeight, XHeight float64
}

type table []byte

var errShort = errors.New("typeset: the font file is damaged")

func (t table) u16(at int) int {
	if at < 0 || at+2 > len(t) {
		panic(errShort)
	}
	return int(binary.BigEndian.Uint16(t[at:]))
}

func (t table) i16(at int) int { return int(int16(t.u16(at))) }

func (t table) u32(at int) int {
	if at < 0 || at+4 > len(t) {
		panic(errShort)
	}
	return int(binary.BigEndian.Uint32(t[at:]))
}

func (t table) from(at int) table {
	if at < 0 || at > len(t) {
		panic(errShort)
	}
	return t[at:]
}

// recovered turns the panic of a damaged file into an error.
func recovered(err *error) {
	if r := recover(); r != nil {
		if e, ok := r.(error); ok && errors.Is(e, errShort) {
			*err = e
			return
		}
		panic(r)
	}
}

// Open reads a font.
func Open(data []byte) (f *Font, err error) {
	defer recovered(&err)
	f = &Font{data: data, tables: map[string]table{}, runes: map[rune]uint16{}}
	d := table(data)
	if d.u32(0) != 0x00010000 {
		return nil, errors.New("typeset: not a TrueType font")
	}
	for i := range d.u16(4) {
		r := d.from(12 + 16*i)
		off, n := r.u32(8), r.u32(12)
		if off+n > len(d) {
			return nil, errShort
		}
		f.tables[string(r[:4])] = d[off : off+n]
	}
	for _, need := range []string{"head", "hhea", "hmtx", "maxp", "cmap", "loca", "glyf", "OS/2"} {
		if f.tables[need] == nil {
			return nil, fmt.Errorf("typeset: the font has no %s table", need)
		}
	}
	head, hhea, os2 := f.tables["head"], f.tables["hhea"], f.tables["OS/2"]
	f.em = float64(head.u16(18))
	f.longLoca = head.u16(50) != 0
	f.glyphs = f.tables["maxp"].u16(4)
	f.hMetrics = hhea.u16(34)
	f.Ascent, f.Descent = float64(hhea.i16(4))/f.em, float64(-hhea.i16(6))/f.em
	f.XHeight, f.CapHeight = float64(os2.i16(86))/f.em, float64(os2.i16(88))/f.em
	f.readRunes()
	f.readKerning()
	return f, nil
}

func (f *Font) readRunes() {
	c := f.tables["cmap"]
	for i := range c.u16(2) {
		s := c.from(c.u32(8 + 8*i))
		switch s.u16(0) {
		case 4:
			n := s.u16(6)
			end, start := s.from(14), s.from(16+n)
			delta, offset := s.from(16+2*n), s.from(16+3*n)
			for k := 0; k < n; k += 2 {
				for r := start.u16(k); r <= end.u16(k) && r != 0xffff; r++ {
					g := r
					if o := offset.u16(k); o != 0 {
						if g = offset.u16(k + o + 2*(r-start.u16(k))); g == 0 {
							continue
						}
					}
					f.runes[rune(r)] = uint16(g + delta.u16(k))
				}
			}
		case 12:
			for k := range s.u32(12) {
				g := s.from(16 + 12*k)
				for r := g.u32(0); r <= g.u32(4); r++ {
					f.runes[rune(r)] = uint16(g.u32(8) + r - g.u32(0))
				}
			}
		}
	}
}

// Has tells whether the font can draw a character.
func (f *Font) Has(r rune) bool { return f.runes[r] != 0 }

func (f *Font) advance(g uint16) float64 {
	return float64(f.tables["hmtx"].u16(4*min(int(g), f.hMetrics-1))) / f.em
}

func (f *Font) glyph(g uint16) table {
	loca, glyf := f.tables["loca"], f.tables["glyf"]
	var a, b int
	if f.longLoca {
		a, b = loca.u32(4*int(g)), loca.u32(4*int(g)+4)
	} else {
		a, b = 2*loca.u16(2*int(g)), 2*loca.u16(2*int(g)+2)
	}
	if a > b || b > len(glyf) {
		panic(errShort)
	}
	return glyf[a:b]
}

// contours returns a glyph in em units with y downwards; the baseline is y = 0.
func (f *Font) contours(g uint16, depth int) [][]draw.Curve {
	t := f.glyph(g)
	if len(t) == 0 {
		return nil
	}
	if depth > 5 {
		panic(errShort)
	}
	n := t.i16(0)
	if n < 0 {
		return f.composite(t.from(10), depth)
	}
	ends := make([]int, n)
	for i := range ends {
		ends[i] = t.u16(10 + 2*i)
	}
	if n == 0 {
		return nil
	}
	count := ends[n-1] + 1
	p := 10 + 2*n
	p += 2 + t.u16(p) // skip the hinting program
	flags := make([]byte, 0, count)
	for len(flags) < count {
		fl := t.from(p)[0]
		p++
		flags = append(flags, fl)
		if fl&8 != 0 {
			for range t.from(p)[0] {
				flags = append(flags, fl)
			}
			p++
		}
	}
	flags = flags[:count]
	read := func(short, same byte) []float64 {
		out, v := make([]float64, count), 0
		for i, fl := range flags {
			switch {
			case fl&short != 0:
				d := int(t.from(p)[0])
				p++
				if fl&same == 0 {
					d = -d
				}
				v += d
			case fl&same == 0:
				v += t.i16(p)
				p += 2
			}
			out[i] = float64(v) / f.em
		}
		return out
	}
	xs, ys := read(2, 16), read(4, 32)
	var out [][]draw.Curve
	from := 0
	for _, end := range ends {
		pts := make([]draw.Curve, 0, end-from+1)
		for i := from; i <= end; i++ {
			pts = append(pts, draw.Curve{At: draw.Point{X: xs[i], Y: -ys[i]}, On: flags[i]&1 != 0})
		}
		out = append(out, pts)
		from = end + 1
	}
	return out
}

func (f *Font) composite(t table, depth int) (out [][]draw.Curve) {
	for p := 0; ; {
		flags, g := t.u16(p), uint16(t.u16(p+2))
		p += 4
		var dx, dy int
		if flags&1 != 0 {
			dx, dy = t.i16(p), t.i16(p+2)
			p += 4
		} else {
			dx, dy = int(int8(t.from(p)[0])), int(int8(t.from(p)[1]))
			p += 2
		}
		scale := 1.0
		switch {
		case flags&8 != 0:
			scale = float64(t.i16(p)) / 16384
		case flags&(0x40|0x80) != 0:
			panic(fmt.Errorf("%w: stretched accents are not supported", errShort))
		}
		if flags&2 == 0 {
			panic(fmt.Errorf("%w: accents placed by points are not supported", errShort))
		}
		out = append(out, move(f.contours(g, depth+1), scale, float64(dx)/f.em, -float64(dy)/f.em)...)
		if flags&0x20 == 0 {
			return out
		}
		if flags&8 != 0 {
			p += 2
		}
	}
}

func move(in [][]draw.Curve, scale, x, y float64) [][]draw.Curve {
	out := make([][]draw.Curve, len(in))
	for i, pts := range in {
		out[i] = make([]draw.Curve, len(pts))
		for j, p := range pts {
			out[i][j] = draw.Curve{At: draw.Point{X: p.At.X*scale + x, Y: p.At.Y*scale + y}, On: p.On}
		}
	}
	return out
}
