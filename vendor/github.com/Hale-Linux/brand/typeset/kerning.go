package typeset

import "sort"

// pairTable is one subtable of pair positioning.
type pairTable struct {
	t       table
	format2 bool
}

// readKerning collects the pair adjustments of the feature "kern". Scripts and languages are not
// told apart: the fonts of Hale use the same pairs for all of Latin.
func (f *Font) readKerning() {
	g := f.tables["GPOS"]
	if g == nil {
		return
	}
	features, lookups := g.from(g.u16(6)), g.from(g.u16(8))
	seen := map[int]bool{}
	for i := range features.u16(0) {
		if string(features.from(2 + 6*i)[:4]) != "kern" {
			continue
		}
		feature := features.from(features.u16(6 + 6*i))
		for k := range feature.u16(2) {
			seen[feature.u16(4+2*k)] = true
		}
	}
	order := make([]int, 0, len(seen))
	for i := range seen {
		order = append(order, i)
	}
	sort.Ints(order)
	for _, i := range order {
		l := lookups.from(lookups.u16(2 + 2*i))
		for k := range l.u16(4) {
			kind, s := l.u16(0), l.from(l.u16(6+2*k))
			if kind == 9 { // the same thing, further away
				kind, s = s.u16(2), s.from(s.u32(4))
			}
			if kind == 2 {
				f.pairs = append(f.pairs, pairTable{s, s.u16(0) == 2})
			}
		}
	}
}

func bits(v int) (n int) {
	for ; v != 0; v &= v - 1 {
		n++
	}
	return n
}

// covered returns the index of a glyph in a coverage table, or -1.
func covered(t table, g int) int {
	for i := range t.u16(2) {
		if t.u16(0) == 1 {
			if t.u16(4+2*i) == g {
				return i
			}
		} else if a, b := t.u16(4+6*i), t.u16(6+6*i); g >= a && g <= b {
			return t.u16(8+6*i) + g - a
		}
	}
	return -1
}

func class(t table, g int) int {
	if t.u16(0) == 1 {
		if i := g - t.u16(2); i >= 0 && i < t.u16(4) {
			return t.u16(6 + 2*i)
		}
		return 0
	}
	for i := range t.u16(2) {
		if a, b := t.u16(4+6*i), t.u16(6+6*i); g >= a && g <= b {
			return t.u16(8 + 6*i)
		}
	}
	return 0
}

// kern returns the change of the distance between two glyphs, in parts of the em.
func (f *Font) kern(a, b uint16) float64 {
	for _, p := range f.pairs {
		t := p.t
		i := covered(t.from(t.u16(2)), int(a))
		if i < 0 {
			continue
		}
		v1, v2 := t.u16(4), t.u16(6)
		size := 2 * (bits(v1) + bits(v2))
		advance := 2 * bits(v1&3) // the horizontal advance comes after the two placements
		if !p.format2 {
			set := t.from(t.u16(10 + 2*i))
			for k := range set.u16(0) {
				r := set.from(2 + k*(2+size))
				if r.u16(0) == int(b) {
					if v1&4 == 0 {
						return 0
					}
					return float64(r.i16(2+advance)) / f.em
				}
			}
			continue
		}
		c1, c2 := class(t.from(t.u16(8)), int(a)), class(t.from(t.u16(10)), int(b))
		if v1&4 == 0 {
			return 0
		}
		return float64(t.i16(16+(c1*t.u16(14)+c2)*size+advance)) / f.em
	}
	return 0
}
