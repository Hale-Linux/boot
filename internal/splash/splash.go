// Package splash makes the Plymouth theme: its pictures in four sizes and two languages, and the
// script that moves them.
package splash

import (
	_ "embed"
	"fmt"
	"image"
	"maps"
	"math"
	"slices"
	"strings"

	"github.com/Hale-Linux/boot/internal/paint"
	"github.com/Hale-Linux/boot/internal/words"
	"github.com/Hale-Linux/brand"
	"github.com/Hale-Linux/brand/draw"
	"github.com/Hale-Linux/brand/ring"
	"github.com/Hale-Linux/brand/sky"
	"github.com/Hale-Linux/brand/typeset"
)

//go:embed hale.script
var script string

const plymouth = `[Plymouth Theme]
Name=Hale
Description=A ring that closes while the computer starts
ModuleName=script

[script]
ImageDir=/usr/share/plymouth/themes/hale
ScriptFile=/usr/share/plymouth/themes/hale/hale.script
`

// Size is one set of pictures. Plymouth cannot scale well, so there is a set for every class of screen.
type Size struct {
	Dir   string
	Below int     // screens lower than this use it
	F     float64 // 1 is meant for 1920x1080
}

// Sizes from small to large.
var Sizes = []Size{{"s", 880, .8}, {"m", 1330, 1}, {"l", 1700, 1.4}, {"x", 1 << 20, 2}}

// Pairs is the number of pieces on each side of the ring.
const Pairs = 36

func (s Size) px(v float64) int { return int(math.Round(v * s.F)) }

// odd keeps the middle of the ring in the middle of a pixel, where Plymouth rotates pictures.
func (s Size) odd(v float64) int { return s.px(v)/2*2 + 1 }

// Ring is the diameter of the ring, Box the side of the pictures that hold it.
func (s Size) Ring() int { return s.odd(120) }
func (s Size) Box() int  { return s.Ring() + s.px(9)*2 }

func (s Size) stroke() float64 { return 3 * s.F }
func (s Size) line() int       { return max(2, s.px(2)) }

type files map[string][]byte

func (f files) add(name string, m image.Image) error {
	b, err := paint.PNG(m)
	f[name] = b
	return err
}

// Files returns the whole theme, by name.
func Files() (map[string][]byte, error) {
	t := brand.Load()
	night := t.Moods.Night
	f := files{"hale.plymouth": []byte(plymouth)}
	var head strings.Builder
	head.WriteString("# Written by hale-boot from tokens.json: do not edit. The part below comes from internal/splash/hale.script.\n")
	top, bottom := sky.Ends(sky.Night)
	fmt.Fprintf(&head, "Window.SetBackgroundTopColor (%s);\nWindow.SetBackgroundBottomColor (%s);\n", triple(top), triple(bottom))
	fmt.Fprintf(&head, "words_red = %.3f; words_green = %.3f; words_blue = %.3f;\n", float64(night.Text2.R)/255, float64(night.Text2.G)/255, float64(night.Text2.B)/255)
	fmt.Fprintf(&head, "pairs = %d; open_pairs = %g; turn = %g;\n", Pairs, Pairs*(1-t.Ring.OpenGap/360), t.Ring.TurnSeconds)
	fmt.Fprintf(&head, "quick = %g; normal = %g; slow = %g;\n", float64(t.Motion.Quick)/1000, float64(t.Motion.Normal)/1000, float64(t.Motion.Slow)/1000)
	head.WriteString("known_keys = \"")
	for _, k := range words.Keyboards {
		head.WriteString(" " + k.Key)
	}
	head.WriteString(" \";\n")
	for i, s := range Sizes {
		if i > 0 {
			head.WriteString("else ")
		}
		fmt.Fprintf(&head, "if (Window.GetHeight () < %d) {\n", s.Below)
		if err := s.pictures(f, night, &head); err != nil {
			return nil, err
		}
		if err := s.words(f, night); err != nil {
			return nil, err
		}
		head.WriteString("}\n")
	}
	f["hale.script"] = []byte(head.String() + script)
	return f, nil
}

func triple(c [3]float64) string { return fmt.Sprintf("%.4f, %.4f, %.4f", c[0], c[1], c[2]) }

// pictures draws everything that is not text and tells the script the sizes.
func (s Size) pictures(f files, m brand.Mood, head *strings.Builder) error {
	d, box, stroke := float64(s.Ring()), s.Box(), s.stroke()
	margin := (float64(box) - d) / 2
	fmt.Fprintf(head, "  dir = \"%s\"; f = %g; ring = %d; box = %d; line_height = %d;\n", s.Dir, s.F, s.Ring(), box, s.line())
	place := func(shapes ...ring.Shape) draw.Path { return ring.Outline(shapes...).Transform(1, margin, margin) }
	put := func(name string, w, h int, paintIt func(*paint.Picture)) error {
		p := paint.New(w, h)
		paintIt(p)
		return f.add(s.Dir+"/"+name+".png", p.Image())
	}

	// The pieces of the ring, in pairs from the point opposite the gap to the gap.
	const step = 180. / Pairs
	far := brand.Load().Ring.OpenAt + 180
	for i := range 2 * Pairs {
		from := far + step*float64(i/2)
		if i%2 == 1 {
			from = far - step*float64(i/2+1)
		}
		r := (d - stroke) / 2
		o := place(ring.Shape{D: ring.Arc(d/2, d/2, r, from, from+step), Stroke: stroke})
		lo, hi, _ := o.Bounds()
		x, y := math.Floor(lo.X), math.Floor(lo.Y)
		if err := put(fmt.Sprintf("ring%d", i), int(math.Ceil(hi.X)-x), int(math.Ceil(hi.Y)-y), func(p *paint.Picture) {
			p.Path(o.Transform(1, -x, -y), m.Ring, 1)
		}); err != nil {
			return err
		}
		fmt.Fprintf(head, "  at_x[%d] = %g; at_y[%d] = %g;\n", i, x, i, y)
	}

	lineWidth, fieldWidth, caret := s.px(460), s.px(560), s.px(24)
	fmt.Fprintf(head, "  line_width = %d; field_width = %d;\n", lineWidth, fieldWidth)
	for _, e := range []error{
		put("track", box, box, func(p *paint.Picture) { p.Path(place(ring.Idle(d, stroke)...), m.Ring, .15) }),
		put("broken", box, box, func(p *paint.Picture) { // the lower half still rests on the line
			o := place(ring.Broken(d, stroke, 1)...)
			_, low, _ := o.Bounds()
			p.Path(o.Transform(1, 0, margin+d-low.Y), m.Red, 1)
		}),
		put("heavy", box, box, func(p *paint.Picture) { p.Path(place(ring.Heavy(d, stroke, 0)), m.Ring, 1) }),
		put("line", lineWidth, s.line(), func(p *paint.Picture) {
			p.Fade(0, float64(s.line()), m.Text, func(x float64) float64 { return .92 * paint.Soft((1-math.Abs(2*x-1))/.6) })
		}),
		put("field", fieldWidth, s.line(), func(p *paint.Picture) {
			p.Fade(0, float64(s.line()), m.Text, func(x float64) float64 {
				return paint.Soft(x/.02) * paint.Soft((1-x)/.05) * (.92 + (.34-.92)*math.Min(1, x/.75))
			})
		}),
		put("dot", s.odd(9), s.odd(9), func(p *paint.Picture) {
			r := float64(s.odd(9)) / 2
			p.Path(draw.Circle(r, r, r), m.Text, 1)
		}),
		put("caret", s.line(), caret, func(p *paint.Picture) {
			p.Path(draw.Rect(0, 0, float64(s.line()), float64(caret)), m.Accent, 1)
		}),
	} {
		if e != nil {
			return e
		}
	}
	return f.add(s.Dir+"/glow.png", paint.Glow(box*2+1, d/2))
}

// words sets all lines. Lines of one look have one height, their baselines meet.
func (s Size) words(f files, m brand.Mood) error {
	looks := map[words.Look]struct {
		font  *typeset.Font
		size  float64
		color brand.Color
	}{
		words.State: {typeset.Medium(), 16, m.Text2}, words.Note: {typeset.Text(), 14, m.Text3},
		words.Label: {typeset.Medium(), 16, m.Text2}, words.Hint: {typeset.Text(), 14, m.Text3},
		words.Failed: {typeset.Medium(), 14, m.Red}, words.Notice: {typeset.Medium(), 14, m.Orange},
	}
	set := func(name string, l words.Look, text string) error {
		k := looks[l]
		img, _, err := paint.Text(typeset.Style{Font: k.font, Size: k.size * s.F, Tabular: true}, text, k.color)
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		return f.add(s.Dir+"/"+name+".png", img)
	}
	for _, t := range words.Splash {
		for _, lang := range words.Langs {
			if err := set(lang+"-"+t.Key, t.Look, t.In(lang)); err != nil {
				return err
			}
		}
	}
	for _, k := range words.Keyboards {
		if err := set("keys-"+k.Key, words.Hint, k.Name); err != nil {
			return err
		}
	}
	for _, c := range "0123456789" {
		if err := set("digit"+string(c), words.State, string(c)); err != nil {
			return err
		}
	}
	return set("percent", words.State, "%")
}

// Names lists the files in order.
func Names(f map[string][]byte) []string { return slices.Sorted(maps.Keys(f)) }
