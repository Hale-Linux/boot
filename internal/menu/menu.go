// Package menu makes the look of the boot menu, a theme for GRUB. The ring rests on its line where the
// boot screen will draw it, and the choices are under it.
//
// With Secure Boot, GRUB takes no font from the disk, only the plain one inside itself. Everything
// that is known beforehand is therefore a picture.
package menu

import (
	"embed"
	"fmt"
	"image"
	"math"
	"strings"

	"github.com/Hale-Linux/boot/internal/paint"
	"github.com/Hale-Linux/boot/internal/splash"
	"github.com/Hale-Linux/boot/internal/words"
	"github.com/Hale-Linux/brand"
	"github.com/Hale-Linux/brand/draw"
	"github.com/Hale-Linux/brand/ring"
	"github.com/Hale-Linux/brand/sky"
	"github.com/Hale-Linux/brand/typeset"
)

//go:embed look.cfg
var look []byte

// Fonts are made by grub-mkfont, see the Makefile.
//
//go:embed fonts/*.pf2
var fonts embed.FS

// The names GRUB knows the fonts by.
const (
	TextFont = "Inter Medium Regular 18"
	MonoFont = "JetBrains Mono Regular 16"
)

const (
	width  = 460 // of the line and the rows
	corner = 5   // of the selected row, as in brand's radius
	tall   = 54  // rows of the medium, with two languages
	low    = 36  // rows of the installed system, which can have more of them
	inner  = 16  // from the edge of a row to its text

	barHeight = 28
)

// Theme is one look: which ring, which words, which kind of rows.
type Theme struct {
	Name    string
	Title   string // names of pictures
	Note    string
	Keys    string
	Broken  bool
	Picture bool // the entries are pictures, chosen by their class
}

// Themes are all looks. The first fits any menu; hale-boot-menu tells GRUB the language.
var Themes = []Theme{
	{Name: "theme", Keys: "keys"},
	{Name: "medium", Keys: "keys", Picture: true},
	{Name: "choose-en", Title: "choose-en", Keys: "keys-en"},
	{Name: "choose-tr", Title: "choose-tr", Keys: "keys-tr"},
	{Name: "failed-en", Title: "failed-en", Note: "failed-note-en", Keys: "keys-en", Broken: true},
	{Name: "failed-tr", Title: "failed-tr", Note: "failed-note-tr", Keys: "keys-tr", Broken: true},
	{Name: "alone-en", Title: "failed-en", Keys: "keys-en", Broken: true}, // the same without an older version
	{Name: "alone-tr", Title: "failed-tr", Keys: "keys-tr", Broken: true},
}

type picture struct {
	image image.Image
	w, h  int
}

// Files returns everything GRUB reads, by name.
func Files() (map[string][]byte, error) {
	night := brand.Load().Moods.Night
	pictures, err := draws(night)
	if err != nil {
		return nil, err
	}
	out := map[string][]byte{"look.cfg": look}
	for name, p := range pictures {
		if out[name+".png"], err = paint.PNG(p.image); err != nil {
			return nil, err
		}
	}
	back := sky.Scene{W: 1920, H: 1080, Mood: sky.Night}.Paint()
	if out["background.png"], err = paint.PNG(back); err != nil {
		return nil, err
	}
	for from, to := range map[string]string{"text.pf2": "hale.pf2", "mono.pf2": "mono.pf2"} {
		if out[to], err = fonts.ReadFile("fonts/" + from); err != nil {
			return nil, err
		}
	}
	for _, t := range Themes {
		out[t.Name+".txt"] = []byte(t.text(night, pictures))
	}
	return out, nil
}

func draws(m brand.Mood) (map[string]picture, error) {
	size := splash.Sizes[1]
	d, box := float64(size.Ring()), size.Box()
	margin := (float64(box) - d) / 2
	out := map[string]picture{}
	put := func(name string, w, h int, paintIt func(*paint.Picture)) {
		p := paint.New(w, h)
		paintIt(p)
		out[name] = picture{p.Image(), w, h}
	}
	around := func(shapes []ring.Shape) draw.Path { return ring.Outline(shapes...).Transform(1, margin, margin) }
	put("ring", box, box, func(p *paint.Picture) { p.Path(around(ring.Idle(d, 3)), m.Ring, 1) })
	put("broken", box, box, func(p *paint.Picture) {
		o := around(ring.Broken(d, 3, 1))
		_, hi, _ := o.Bounds()
		p.Path(o.Transform(1, 0, margin+d-hi.Y), m.Red, 1)
	})
	light := box*2 + 1
	out["glow"] = picture{paint.Glow(light, d/2), light, light}
	put("line", width, 2, func(p *paint.Picture) {
		p.Fade(0, 2, m.Text, func(x float64) float64 { return .92 * paint.Soft((1-math.Abs(2*x-1))/.6) })
	})

	// The time that is left: the accent grows along the line. GRUB puts the bar together from pieces and
	// makes it at least this high, so the pieces are transparent below the line.
	bar := func(name string, w int, opacity func(float64) float64) {
		put(name, w, barHeight, func(p *paint.Picture) { p.Fade(0, 2, m.Accent, opacity) })
	}
	bar("rest_c", 1, func(float64) float64 { return 0 })
	bar("time_w", width/4, paint.Soft)
	bar("time_c", 1, func(float64) float64 { return 1 })
	bar("time_e", 12, func(x float64) float64 { return paint.Soft(1 - x) })

	pieces(put, "plain", corner, brand.Color{}) // as large as the selected row, so that nothing moves
	pieces(put, "row", corner, m.Hover)
	pieces(put, "track", 2, m.Hover)
	pieces(put, "thumb", 2, m.Text3)
	return out, texts(out, m)
}

// pieces cuts a rounded box into the nine parts GRUB asks for.
func pieces(put func(string, int, int, func(*paint.Picture)), name string, r int, c brand.Color) {
	f := float64(r)
	for i, part := range []string{"nw", "n", "ne", "w", "c", "e", "sw", "s", "se"} {
		col, row := i%3, i/3
		side := func(k int) int {
			if k == 1 {
				return 1
			}
			return r
		}
		put(name+"_"+part, side(col), side(row), func(p *paint.Picture) {
			if col == 1 || row == 1 {
				p.Path(draw.Rect(0, 0, float64(side(col)), float64(side(row))), c, 1)
				return
			}
			p.Path(draw.Circle(f*float64(1-col/2), f*float64(1-row/2), f), c, 1)
		})
	}
}

// texts sets the words and, for the medium, whole rows in both languages.
func texts(out map[string]picture, m brand.Mood) error {
	line := func(text string, look words.Look) (*image.NRGBA, error) {
		s, c := typeset.Style{Font: typeset.Medium(), Size: 16}, m.Text2
		if look == words.Note {
			s, c = typeset.Style{Font: typeset.Text(), Size: 14}, m.Text3
		}
		img, _, err := paint.Text(s, text, c)
		return img, err
	}
	add := func(name, text string, look words.Look) error {
		img, err := line(text, look)
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		out[name] = picture{img, img.Rect.Dx(), img.Rect.Dy()}
		return nil
	}
	for _, t := range words.Menu {
		for _, lang := range words.Langs {
			if err := add(t.Key+"-"+lang, t.In(lang), t.Look); err != nil {
				return err
			}
		}
		if t.Key == "keys" {
			if err := add(t.Key, t.Tr+"     "+t.En, t.Look); err != nil {
				return err
			}
		}
	}
	for _, t := range words.Medium {
		p := paint.New(entryWidth, tall-2*corner)
		for _, l := range []struct {
			text     string
			font     *typeset.Font
			size     float64
			color    brand.Color
			baseline float64
		}{{t.Tr, typeset.Medium(), 18, m.Text, 20}, {t.En, typeset.Text(), 14, m.Text3, 38}} {
			o, w, err := typeset.Style{Font: l.font, Size: l.size}.Line(l.text)
			if err != nil {
				return err
			}
			if w > entryWidth-inner {
				return fmt.Errorf("the entry %q is too long", l.text)
			}
			p.Path(o.Transform(1, inner-corner, l.baseline), l.color, 1)
		}
		out["icons/"+t.Key] = picture{p.Image(), entryWidth, tall - 2*corner}
	}
	return nil
}

// entryWidth is the width of an entry that is a picture. GRUB always writes the title beside it and
// wants room for "Typical OS", so the title gets the colour of what is behind it.
const entryWidth = width - 2*corner - 100

// text writes the file GRUB reads. All heights count from the height of the ring: 47 % of the screen, as
// on the boot screen, or higher when there can be many entries. The smallest screens have 600 lines.
func (t Theme) text(m brand.Mood, pictures map[string]picture) string {
	size := splash.Sizes[1]
	ground := size.Ring()/2 + 1
	base := 47
	if t.Title != "" {
		base = 36
	}
	var b strings.Builder
	p := func(format string, a ...any) { fmt.Fprintf(&b, format+"\n", a...) }
	place := func(name string, left, top int) {
		i := pictures[name]
		p("+ image {\n  file = %q\n  left = 50%%%+d\n  top = %d%%%+d\n  width = %d\n  height = %d\n}", name+".png", left, base, top, i.w, i.h)
	}
	p("# Written by hale-boot from tokens.json: do not edit.")
	p("title-text: \"\"\ndesktop-image: \"background.png\"\ndesktop-image-scale-method: \"crop\"\ndesktop-color: %q", m.Sky.Hex())
	p("message-font: %q\nmessage-color: %q\nmessage-bg-color: %q", TextFont, m.Text.Hex(), m.Sky.Hex())
	// GRUB clears the window for messages to black as soon as a choice is made, and wants it to be large.
	// Over the whole screen it is the same black the kernel begins with.
	p("terminal-font: %q\nterminal-border: \"0\"\nterminal-left: \"0\"\nterminal-top: \"0\"", MonoFont)
	p("terminal-width: \"100%%\"\nterminal-height: \"100%%\"")

	// GRUB paints from the last to the first: what comes later lies below.
	shape, box := "ring", size.Box()
	if t.Broken {
		shape = "broken"
	}
	place(shape, -box/2, ground-(box-size.Ring())/2-size.Ring())
	if !t.Broken {
		place("glow", -pictures["glow"].w/2, -pictures["glow"].h/2)
	}
	p("+ progress_bar {\n  id = \"__timeout__\"\n  text = \"\"\n  bar_style = \"rest_*.png\"\n  highlight_style = \"time_*.png\"")
	p("  left = 50%%-%d\n  top = %d%%%+d\n  width = %d\n  height = %d\n}", width/2, base, ground, width, barHeight)

	place("line", -width/2, ground)

	top, row, gap := ground+28, low, 2
	centre := func(name string, at int) { place(name, -pictures[name].w/2, at) }
	if t.Title != "" {
		centre(t.Title, top)
		top += 36
	}
	if t.Note != "" {
		centre(t.Note, top-9)
		top += 22
	}
	icon, space, plain, selected := 0, inner-corner, m.Text2, m.Text
	if t.Title == "" {
		row, gap = tall, 4
	}
	if t.Picture {
		icon, space, plain, selected = entryWidth, 0, behind(ground), m.Hover
	}
	// GRUB keeps 2 pixels free for the scroll bar, even when there is none. The rows end where the line ends.
	p("+ boot_menu {\n  left = 50%%-%d\n  top = %d%%%+d\n  width = %d\n  height = %d%%-%d", width/2, base, top, width+2, 100-base, top+52)
	p("  item_font = %q\n  item_color = %q\n  selected_item_color = %q", TextFont, plain.Hex(), selected.Hex())
	p("  icon_width = %d\n  icon_height = %d\n  item_icon_space = %d", icon, row-2*corner, space)
	p("  item_height = %d\n  item_padding = 0\n  item_spacing = %d\n  item_pixmap_style = \"plain_*.png\"\n  selected_item_pixmap_style = \"row_*.png\"", row-2*corner, gap+2*corner)
	p("  scrollbar = true\n  scrollbar_width = 4\n  scrollbar_frame = \"track_*.png\"\n  scrollbar_thumb = \"thumb_*.png\"\n}")
	i := pictures[t.Keys]
	p("+ image {\n  file = %q\n  left = 50%%-%d\n  top = 100%%-48\n  width = %d\n  height = %d\n}", t.Keys+".png", i.w/2, i.w, i.h)
	return b.String()
}

// behind is the colour of the sky under the first rows.
func behind(ground int) brand.Color {
	top, bottom := sky.Ends(sky.Night)
	at := .47 + float64(ground+28+tall)/1080
	mix := func(i int) uint8 { return uint8(math.Round(255 * (top[i] + (bottom[i]-top[i])*at))) }
	return brand.Color{R: mix(0), G: mix(1), B: mix(2), A: 255}
}
