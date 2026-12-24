// Package brand gives the other parts of Hale the colours, sizes and times written in tokens.json.
//
// Nothing is defined here: this package only reads the file, checks it and offers it to Go code, so
// that a colour is changed in one place.
package brand

import (
	"bytes"
	"embed"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
	"sync"
)

//go:embed tokens.json
var raw []byte

// Fonts holds the headings' typeface, Schibsted Grotesk. Fedora has no package for it, so it is
// installed from here. Inter and JetBrains Mono come from Fedora.
//
//go:embed fonts/SchibstedGrotesk-*.ttf
var Fonts embed.FS

// Raw returns the bytes of tokens.json.
func Raw() []byte { return bytes.Clone(raw) }

// Color is an sRGB colour with straight alpha.
type Color struct{ R, G, B, A uint8 }

// ParseColor reads #RRGGBB or #RRGGBBAA.
func ParseColor(s string) (Color, error) {
	if (len(s) != 7 && len(s) != 9) || s[0] != '#' {
		return Color{}, fmt.Errorf("brand: %q is not #RRGGBB or #RRGGBBAA", s)
	}
	v, err := strconv.ParseUint(s[1:], 16, 32)
	if err != nil {
		return Color{}, fmt.Errorf("brand: %q is not a colour: %w", s, err)
	}
	if len(s) == 7 {
		v = v<<8 | 0xff
	}
	return Color{uint8(v >> 24), uint8(v >> 16), uint8(v >> 8), uint8(v)}, nil
}

// UnmarshalText lets encoding/json fill colours.
func (c *Color) UnmarshalText(b []byte) error {
	v, err := ParseColor(string(b))
	if err == nil {
		*c = v
	}
	return err
}

// Hex returns the colour without its alpha: #RRGGBB.
func (c Color) Hex() string { return fmt.Sprintf("#%02X%02X%02X", c.R, c.G, c.B) }

// Alpha returns the opacity from 0 to 1.
func (c Color) Alpha() float64 { return float64(c.A) / 255 }

// Linear returns red, green and blue in linear light, 0 to 1.
func (c Color) Linear() [3]float64 {
	return [3]float64{ToLinear(float64(c.R) / 255), ToLinear(float64(c.G) / 255), ToLinear(float64(c.B) / 255)}
}

// Over returns the opaque colour that is seen when c lies on the opaque colour back.
func (c Color) Over(back Color) Color {
	a := c.Alpha()
	mix := func(f, b uint8) uint8 { return uint8(math.Round(float64(f)*a + float64(b)*(1-a))) }
	return Color{mix(c.R, back.R), mix(c.G, back.G), mix(c.B, back.B), 255}
}

// Luminance is the relative luminance of WCAG 2.
func (c Color) Luminance() float64 {
	l := c.Linear()
	return 0.2126*l[0] + 0.7152*l[1] + 0.0722*l[2]
}

// Contrast is the WCAG 2 contrast ratio of two opaque colours, from 1 to 21.
func Contrast(a, b Color) float64 {
	x, y := a.Luminance(), b.Luminance()
	if x < y {
		x, y = y, x
	}
	return (x + 0.05) / (y + 0.05)
}

// ToLinear and FromLinear convert between sRGB and linear light, both 0 to 1.
func ToLinear(v float64) float64 {
	if v <= 0.04045 {
		return v / 12.92
	}
	return math.Pow((v+0.055)/1.055, 2.4)
}

// FromLinear is the inverse of ToLinear.
func FromLinear(v float64) float64 {
	if v <= 0.0031308 {
		return v * 12.92
	}
	return 1.055*math.Pow(v, 1/2.4) - 0.055
}

// Mood is one of the three palettes.
type Mood struct {
	Sky, Base, Sheet, Panel, Raised, Hover Color
	Text, Text2, Text3                     Color
	Bronze, Accent, AccentText, OnAccent   Color
	Selection, Ring, Red, Green, Orange    Color
	Hairline, Border, Shadow               Color
	Action, OnAction                       Color
}

// Tokens is tokens.json.
type Tokens struct {
	Name  string
	Moods struct{ Night, Day, Approval Mood }
	Sky   struct {
		Day   struct{ Top, Middle, Bottom, Light, Warm Color }
		Night struct{ Haze, WarmEdge, Crest, CoolGlow Color }
	}
	Fonts struct{ Heading, Text, Mono string }
	Type  struct {
		Text, Heading   []float64
		LineHeight      struct{ Text, Heading float64 }
		HeadingTracking float64
	}
	Space  []float64
	Radius float64
	Line   struct{ Rest, Focus, Hairline float64 }
	Ring   struct {
		OpenAt, OpenGap                        float64
		WorkingArc, WorkingWeight, TurnSeconds float64
		SmallStroke, SmallSize                 float64
		BrokenAngle, BrokenSlip, BrokenApart   float64
	}
	Motion struct {
		Quick, Normal, Slow, HoldToApprove float64
		Easing                             string
	}
}

var load = sync.OnceValues(func() (*Tokens, error) {
	var t Tokens
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if err := d.Decode(&t); err != nil {
		return nil, fmt.Errorf("brand: tokens.json: %w", err)
	}
	return &t, nil
})

// Load returns the tokens. The file is part of the program, so a mistake in it is a mistake in the
// program: it stops there. The tests make sure that this cannot be shipped.
func Load() *Tokens {
	t, err := load()
	if err != nil {
		panic(err)
	}
	return t
}

// CSV joins colours as "r, g, b", the form KDE's configuration files use.
func (c Color) CSV() string {
	return strings.Join([]string{strconv.Itoa(int(c.R)), strconv.Itoa(int(c.G)), strconv.Itoa(int(c.B))}, ",")
}
