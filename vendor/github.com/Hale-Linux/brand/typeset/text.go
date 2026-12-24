package typeset

import (
	"embed"
	"fmt"
	"sync"

	"github.com/Hale-Linux/brand"
	"github.com/Hale-Linux/brand/draw"
)

//go:embed fonts/Inter-Regular.ttf fonts/Inter-Medium.ttf fonts/Inter-SemiBold.ttf
var inter embed.FS

func open(name string, read func(string) ([]byte, error)) func() *Font {
	return sync.OnceValue(func() *Font {
		b, err := read(name)
		if err == nil {
			var f *Font
			if f, err = Open(b); err == nil {
				return f
			}
		}
		panic(fmt.Errorf("%s: %w", name, err)) // the file is part of this program
	})
}

// The faces of Hale. Heading is Schibsted Grotesk 600, Display the same at 500 for large sizes.
var (
	Text     = open("fonts/Inter-Regular.ttf", inter.ReadFile)
	Medium   = open("fonts/Inter-Medium.ttf", inter.ReadFile)
	SemiBold = open("fonts/Inter-SemiBold.ttf", inter.ReadFile)
	Heading  = open("fonts/SchibstedGrotesk-SemiBold.ttf", brand.Fonts.ReadFile)
	Display  = open("fonts/SchibstedGrotesk-Medium.ttf", brand.Fonts.ReadFile)
)

// Style says how a line is set.
type Style struct {
	Font     *Font
	Size     float64
	Tracking float64 // extra distance between letters, in em
	Tabular  bool    // figures all as wide as 0, so that numbers do not jump
}

// Line sets one line. The outline starts at x = 0 on the baseline y = 0. A character the font does
// not have is an error: a word with a hole in it must not get onto a boot screen.
func (s Style) Line(text string) (p draw.Path, width float64, err error) {
	c, width, err := s.Curves(text)
	for _, pts := range c {
		p = append(p, draw.Contour(pts))
	}
	return p, width, err
}

// Curves is Line with the curves of the font, for files that keep them.
func (s Style) Curves(text string) (c [][]draw.Curve, width float64, err error) {
	defer recovered(&err)
	f := s.Font
	x, prev := 0.0, uint16(0)
	for _, r := range text {
		g := f.runes[r]
		if g == 0 {
			return nil, 0, fmt.Errorf("typeset: the font has no %q", r)
		}
		if prev != 0 {
			x += f.kern(prev, g) + s.Tracking
		}
		adv, dx := f.advance(g), 0.0
		if s.Tabular && r >= '0' && r <= '9' {
			wide := f.advance(f.runes['0'])
			adv, dx = wide, (wide-adv)/2
		}
		c = append(c, move(f.contours(g, 0), s.Size, (x+dx)*s.Size, 0)...)
		x += adv
		prev = g
	}
	return c, x * s.Size, nil
}
