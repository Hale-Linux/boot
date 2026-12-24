package sky

import "math"

// Look names a further picture. Each one shows the ring in another place where it can be seen, by
// night and by day.
type Look string

const (
	Eclipse Look = "eclipse" // the crown around a covered sun
	Sea     Look = "sea"     // the ring rises from the sea and lies broken on the water
	Ridges  Look = "ridges"  // behind mountains in the mist
	Trails  Look = "trails"  // the stars turn around the pole for a whole night
	Frost   Look = "frost"   // ice crystals in the air: the ring with its side suns and arcs
)

// light is linear light, 0 to 1 for each colour.
type light [3]float64

var (
	ivory  = light{1, .92, .78}
	bronze = light{1, .60, .26}
	cool   = light{.60, .77, 1}
)

func (l light) plus(c light, k float64) light {
	for i := range l {
		l[i] += k * c[i]
	}
	return l
}

func blend(a, b light, t float64) light {
	for i := range a {
		a[i] = mix(a[i], b[i], t)
	}
	return a
}

// look returns the colours of the chosen picture. Points are given in units: 1080 from the upper to
// the lower edge, x from the middle of the picture. px is the size of a pixel.
func (s Scene) look() func(x, y float64) [3]float64 {
	unit, middle := float64(s.H)/refH, float64(s.W)/2
	if s.H > s.W {
		middle -= 205 * unit // on upright screens the ring stands in the middle
	}
	draw := map[Look]func(x, y, px float64, day bool) light{
		Eclipse: eclipse, Sea: sea, Ridges: ridges, Trails: trails, Frost: frost,
	}[s.Look]
	return func(x, y float64) [3]float64 {
		return srgb(draw((x-middle)/unit, y/unit, 1/unit, s.Mood == Day))
	}
}

// air is the empty sky; h goes from 0 at the top to 1 at the horizon.
func air(h float64, day bool) light {
	if day {
		return blend(light{.655, .705, .735}, light{.900, .815, .690}, step(.10, 1.05, h))
	}
	return blend(light{.0072, .0086, .0112}, light{.0250, .0232, .0225}, step(.15, 1.1, h))
}

// stars returns the light of small stars, few and uneven.
func stars(x, y, px float64) float64 {
	sum := 0.0
	for k, cell := range [2]float64{34, 71} {
		i, j := int32(math.Floor(x/cell)), int32(math.Floor(y/cell))
		seed := int32(1000 * (k + 1))
		b := hash(i+seed, j)
		if b < .62 {
			continue
		}
		b = math.Pow((b-.62)/.38, 5)
		sx, sy := (float64(i)+.15+.7*hash(i, j+seed))*cell, (float64(j)+.15+.7*hash(i+seed, j+seed))*cell
		r := math.Max(.62+.5*b, .6*px)
		sum += (.05 + .75*b) * math.Exp(-((x-sx)*(x-sx)+(y-sy)*(y-sy))/(r*r))
	}
	return sum
}

// around is noise on a circle: it has no seam where the angle starts again.
func around(angle, radius, detail, seed float64, n int) float64 {
	sin, cos := math.Sincos(angle)
	return fbm(cos*detail+seed, sin*detail+radius+seed*.7, n)
}

func eclipse(x, y, px float64, day bool) light {
	const cx, cy, r = 210, 455, 205
	dx, dy := x-cx, y-cy
	d := math.Hypot(dx, dy)
	angle, out := math.Atan2(dy, dx), d-r
	edge := step(-px, px, out)
	// Long streamers follow the equator of the sun, short brushes stand on its poles.
	axis := angle + .42
	equator := .5 + .5*math.Cos(2*axis)
	reach := 40 + 210*equator*equator*(.45+1.1*around(angle, 0, 2.6, 4.1, 3))
	far := math.Max(0, out)
	fine := around(angle, far/900, 34, 9.3, 3)
	broad := around(angle, far/700, 7, 2.2, 3)
	thread := .30 + 1.5*step(.30, .78, .5*fine+.5*broad)
	crown := math.Exp(-far/reach)*thread*.34 + math.Exp(-far/(reach*2.6))*.055*(.4+1.2*broad)
	inner := math.Exp(-far/11) * (.75 + .5*broad)
	// The last bead of sunlight in a valley of the moon.
	const at = -.72
	bx, by := cx+r*math.Cos(at), cy+r*math.Sin(at)
	b := math.Hypot(x-bx, y-by)
	bead := 1.6*math.Exp(-b*b/75) + .30*math.Exp(-b/16) + .045*math.Exp(-b/85)
	if day {
		sky := air(.25+.6*y/refH, true)
		ink := light{.33, .185, .062}
		line := crown*1.5 + .85*inner
		sky = blend(sky, light{.97, .93, .86}, .55*math.Exp(-far/260))
		sky = blend(sky, ink, math.Min(.88, line)*edge)
		disc := blend(light{.80, .815, .815}, light{.93, .895, .83}, step(cy-r, cy+r, y))
		sky = blend(disc, sky, edge)
		return blend(sky, light{1, .985, .95}, math.Min(1, 1.1*math.Exp(-b*b/90)+.5*math.Exp(-b/24)))
	}
	l := air(.2+.35*y/refH, false).plus(ivory, .8*stars(x, y, px)*(1-math.Min(1, 4*crown)))
	warm := blend(ivory, cool, step(20, 520, far)*.75)
	l = l.plus(warm, crown).plus(blend(ivory, bronze, .35), .75*inner)
	moon := light{.0052, .0056, .0066}.plus(cool, .0035*fbm(x/70, y/70, 4))
	l = blend(moon, l, edge)
	return l.plus(ivory, bead*(.25+.75*step(-60, 12, out)))
}

// ring is the halo itself: sharp and warm inside, slowly fading outward.
func ring(out, px, soft float64) (line, glow float64) {
	if out < 0 {
		return math.Exp(-out * out / (1.2 + px*px)), .10 * math.Exp(out/10)
	}
	return .85*math.Exp(-out/(2.2+soft)) + .15*math.Exp(-out/11), .16*math.Exp(-out/26) + .07*math.Exp(-out/110) + .028*math.Exp(-out/360)
}

func sea(x, y, px float64, day bool) light {
	const cx, level, r = 200, 742, 452
	scene := func(x, y, blur float64) light {
		d := math.Hypot(x-cx, y-(level+36))
		out := d - r
		veil := fbm(x/520+3, y/95+8, 4)
		l := air(y/level, day)
		line, glow := ring(out, px+blur, 1.2+blur)
		k := .45 + .9*veil
		if day {
			l = blend(l, light{.99, .92, .80}, .62*math.Exp(-math.Max(0, math.Hypot((x-cx)*.62, y-level))/330))
			l = blend(l, light{1, .96, .88}, math.Min(.8, 2.3*glow))
			return blend(l, light{.36, .205, .070}, math.Min(.93, line*(.55+.6*veil)))
		}
		if blur == 0 {
			l = l.plus(ivory, .7*stars(x, y, px)*step(level, level-420, y)*step(.62, .40, veil))
		}
		l = l.plus(bronze, .055*math.Exp(-math.Abs(y-level)/90)*math.Exp(-math.Abs(x-cx)/900))
		if out < 0 {
			l = blend(l, light{.0155, .0150, .0160}, .5)
		}
		return l.plus(blend(ivory, bronze, .22), .62*line*k).plus(blend(ivory, cool, .3), .38*glow*k)
	}
	if y < level {
		return scene(x, y, 0)
	}
	// Water: every wave shows another height of the sky; near waves are larger.
	deep := y - level
	near := deep / (refH - level)
	size := 1.6 + 10*near
	wave := fbm(x/(size*15)+40, 26*math.Log(1+deep/14), 3) - .5
	small := fbm(x/(size*5)+11, 62*math.Log(1+deep/14), 2) - .5
	tilt := (wave*120 + small*60) * (.10 + .80*near)
	l := scene(x+tilt*.60, level-deep*1.12-math.Abs(tilt)*.7, 2+7*near)
	if day {
		l = blend(l, light{.50, .545, .560}, .16+.30*near+.30*math.Max(0, small))
	} else {
		l = blend(l, light{.0060, .0074, .0092}, .20+.42*near)
	}
	// The path of light under the ring.
	width := 60 + 330*near
	path := math.Exp(-(x - cx) * (x - cx) / (width * width))
	glint := step(.10, .30, small+.5*wave) * path * (1 - .55*near)
	if day {
		l = blend(l, light{1, .97, .90}, .50*glint)
	} else {
		l = l.plus(blend(ivory, bronze, .30), .085*glint+.006*path)
	}
	return blend(l, blend(l, light{.7, .66, .6}, map[bool]float64{true: .35}[day]), math.Exp(-deep/(1.2+px)))
}

// crest is the outline of a chain of mountains; a finer one lies nearer.
func crest(x float64, k int) float64 {
	f := float64(k)
	scale := 560 - 58*f
	h := fbm(x/scale+13.7*f+2.9, 4.4*f, 6)
	sharp := 1 - math.Abs(2*fbm(x/(scale*.62)+7.1*f, 9.3+f, 5)-1)
	return 610 + 76*f - (230-14*f)*(.62*h+.50*sharp*sharp-.36)
}

func ridges(x, y, px float64, day bool) light {
	const cx, cy, r = 225, 430, 255
	const chains = 6
	d := math.Hypot(x-cx, y-cy)
	veil := fbm(x/480+9, y/120+1, 4)
	line, glow := ring(d-r, px, 1.4)
	h := y / 800
	l := air(h, day)
	if day {
		l = blend(l, light{1, .955, .87}, math.Min(.85, .32*math.Exp(-d/420)+2*glow))
		l = blend(l, light{.38, .215, .072}, math.Min(.92, line*(.55+.6*veil)))
	} else {
		l = l.plus(ivory, .75*stars(x, y, px)*step(620, 240, y))
		l = l.plus(blend(ivory, bronze, .15), .70*line*(.4+veil)).plus(blend(ivory, cool, .35), .36*glow*(.4+veil))
	}
	for k := range chains {
		top := crest(x, k)
		if y < top-px {
			continue
		}
		f := (float64(k) + 1) / chains
		below := y - top
		var rock, mist light
		if day {
			mist = blend(light{.80, .775, .735}, light{.60, .610, .600}, f)
			rock = blend(light{.660, .655, .640}, light{.075, .080, .082}, math.Pow(f, 1.15))
		} else {
			mist = blend(light{.0400, .0385, .0385}, light{.0125, .0130, .0145}, f)
			rock = blend(light{.0250, .0250, .0262}, light{.0016, .0018, .0022}, math.Pow(f, .8))
		}
		// Slopes that look to the ring are a little lighter; mist lies in the valleys.
		surface := func(x float64) float64 { return fbm((x+.6*below)/75+9*f, (below-.35*x)/62+4*f, 5) }
		facing := (surface(x+4) - surface(x-4)) * math.Tanh((x-cx)/120)
		rock = blend(rock, mist, math.Max(0, math.Min(.5, .10+2.6*facing))*(1-.55*f)*step(0, 26, below))
		fog := step(10, 210-60*f, below+90*(fbm(x/260+5*f, y/90, 3)-.5)) * (1 - .55*f)
		c := blend(rock, mist, fog)
		if !day {
			rim := math.Exp(-below/(1.3+px)) * math.Exp(-math.Abs(x-cx)/420) * (1 - f)
			c = c.plus(ivory, .060*rim)
		}
		l = blend(l, c, step(-px, px, below))
	}
	return l
}

func trails(x, y, px float64, day bool) light {
	const cx, cy = 215, 395
	d, angle := math.Hypot(x-cx, y-cy), math.Atan2(y-cy, x-cx)
	h := y / 960
	l := air(h, day)
	if day {
		l = blend(l, light{1, .96, .885}, .55*math.Exp(-d/300))
	} else {
		l = l.plus(bronze, .030*step(480, 1010, y)).plus(cool, .0035*fbm(x/340, y/340, 4))
	}
	// Every star is an arc of the same length; its place, brightness and colour are its own.
	const gap = 6.6
	ground := crest(x*.8+900, 3)*.42 + 598
	for lane := math.Floor(d/gap) - 1; lane <= math.Floor(d/gap)+1; lane++ {
		n := int32(lane)
		if lane < 1 {
			continue
		}
		for k := range int32(2) {
			b := hash(n*2+k, 311)
			if b < .30 {
				continue
			}
			radius := (lane + .12 + .76*hash(n, 57+k)) * gap
			start := 2 * math.Pi * hash(n, 91+k)
			long := .62 + .38*hash(n, 17+k)
			if n == 39 && k == 0 { // one of them has gone all the way round: the ring
				long, b = 7, 1
			}
			part := math.Mod(angle-start+4*math.Pi, 2*math.Pi)
			if part > long {
				continue
			}
			end := math.Min(1, math.Min(part, long-part)*radius/7)
			if long > 6 {
				end = .55 + .45*math.Cos(angle+2)
				end = .35 + .65*end
			}
			b = math.Pow((b-.30)/.70, 3.2)
			w := .42 + .75*b
			line := end * math.Exp(-(d-radius)*(d-radius)/(w*w+px*px*.35))
			if day {
				l = blend(l, light{.40, .235, .085}, line*(.13+.77*b))
				continue
			}
			c := ivory
			switch t := hash(n, 5+k); {
			case t < .24:
				c = blend(ivory, bronze, .75)
			case t > .74:
				c = blend(ivory, cool, .85)
			}
			l = l.plus(c, line*(.030+.55*b))
			if long > 6 {
				l = l.plus(ivory, end*.05*math.Exp(-math.Abs(d-radius)/14))
			}
		}
	}
	land := light{.0022, .0024, .0029}
	if day {
		land = blend(light{.120, .122, .118}, light{.225, .215, .200}, step(ground, 1080, y))
	}
	return blend(l, land, step(-px, px, y-ground))
}

func frost(x, y, px float64, day bool) light {
	const cx, cy, r = 190, 520, 300
	dx, dy := x-cx, y-cy
	d, angle := math.Hypot(dx, dy), math.Atan2(dy, dx)
	veil := .35 + 1.15*step(.26, .74, fbm((x+.35*y)/420+6, (y-.2*x)/170+3, 5))
	l := air(.12+.80*y/refH, day)
	if day {
		l = blend(light{.335, .435, .520}, light{.760, .735, .690}, step(0, 1.05, y/refH))
	}
	// spectrum splits the inner edge: red inside, blue outside.
	spectrum := func(out, width float64) light {
		at := func(o float64) float64 {
			if o < 0 {
				return math.Exp(-o * o / (width * width * .10))
			}
			return math.Exp(-o / width)
		}
		return light{at(out), .93 * at(out-width*.34), .90 * at(out-width*.72)}
	}
	sum := light{}
	add := func(c light, k float64) { sum = sum.plus(c, k) }
	add(spectrum(d-r, 15), .50*veil*(.55+.45*math.Pow(math.Sin(angle), 2)))
	add(spectrum(d-r*2.09, 30), .085*veil)
	// Side suns, with tails that point away from the sun, on the circle through it.
	for _, side := range [2]float64{-1, 1} {
		o := side*dx - r*1.045
		tail := math.Exp(-math.Max(0, o)/95) * step(-9, 3, o)
		c := spectrum(o, 26)
		c = blend(c, light{tail, tail, tail}, .45)
		add(c, .95*math.Exp(-dy*dy/(190+math.Max(0, o)*7))*step(-16, 0, o))
	}
	add(ivory, .100*math.Exp(-dy*dy/9)*step(20, 120, math.Abs(dx))*(.35+.65*veil)*math.Exp(-math.Abs(dx)/900))
	add(ivory, .085*math.Exp(-dx*dx/16)*math.Exp(-math.Abs(dy)/230))
	// The arc that touches the ring from above, like a gull.
	gull := (cy - r - 5) - (.0011*dx*dx - .0000000042*dx*dx*dx*dx) - y
	add(spectrum(gull, 15), .62*math.Exp(-dx*dx/36000)*veil)
	// The sun or the moon itself.
	disc := step(17+px, 17-px, d)
	aura := .42*math.Exp(-d/24) + .13*math.Exp(-d/80) + .040*math.Exp(-d/260)
	// Floating crystals catch the light.
	glitter := stars(x*1.7+500, y*1.7, px*1.7) * step(700, 150, d)
	if day {
		l = blend(l, light{.300, .385, .455}, .32*step(r-4, r-60, d)*step(20, 220, d))
		for i := range l {
			l[i] = 1 - (1-l[i])*math.Exp(-1.55*sum[i]-1.7*aura-.8*glitter)
		}
		return blend(l, light{1, .985, .94}, disc)
	}
	if d < r {
		l = blend(l, light{.0050, .0058, .0074}, .45*step(r, r-60, d))
	}
	l = l.plus(ivory, .45*stars(x, y, px)*step(1.2, .5, veil))
	for i := range l {
		l[i] += .46*sum[i] + ivory[i]*(.52*aura+.25*glitter)
	}
	return blend(l, light{.98, .92, .80}, disc)
}
