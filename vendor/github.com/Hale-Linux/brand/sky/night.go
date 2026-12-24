package sky

import (
	"math"

	"github.com/Hale-Linux/brand"
)

// cloud is the thin veil that makes ring, glow and sky uneven together, 0 to 1.
func cloud(x, y float64) float64 {
	sin, cos := math.Sincos(-.34)
	wx, wy := fbm(x/620+3.1, y/620+7.7, 2)-.5, fbm(x/540+21.4, y/540+2.2, 2)-.5
	u, v := x*cos+y*sin+wx*340, -x*sin+y*cos+wy*190
	return step(.33, .68, .66*fbm(u/980+5.3, v/230+1.9, 4)+.34*fbm(u/520+40.2, v/74+13.3, 3))
}

func (s Scene) night(v view) func(x, y float64) [3]float64 {
	t := brand.Load()
	haze, warm := tint(t.Sky.Night.Haze), tint(t.Sky.Night.WarmEdge)
	crest, cool := tint(t.Sky.Night.Crest), tint(t.Sky.Night.CoolGlow)
	return func(x, y float64) [3]float64 {
		dx, dy := (x-v.cx)/v.unit, (y-v.cy)/v.unit
		c := cloud(refX+dx, refY+dy)
		horizon := y / float64(s.H)
		base := .0118 + .0036*horizon*horizon + .0046*c*(.55+.45*horizon)
		if !s.Ring {
			return srgb([3]float64{base * haze[0], base * haze[1], base * haze[2]})
		}
		d := math.Hypot(dx, dy)
		out := d - refR // distance from the ring, positive outside
		if out < 0 {
			base *= 1 - .19*math.Exp(out/230)*(1-step(-2, 2, out))
			base += .0043 * math.Exp(-(d*d)/96000) * (.35 + .9*c) // the moon itself, hidden by cloud
		}
		// brightest near the top, dimmer in the haze above the horizon, broken up by cloud
		facing := .5 + .5*math.Cos(math.Atan2(dy, dx)+2)
		light := ((.070+.31*facing*facing)*(.42+.98*c) + .05*c) * (.15 + .85*step(1.03, .60, horizon))
		var line, glow float64
		if out < 0 {
			line = math.Exp(-(out * out) / (1.05 * 1.05))
			glow = .017*math.Exp(out/9) + .0022*math.Exp(out/130)
		} else {
			crisp := .75 + .9*(1-c) // thin cloud, crisp edge
			line = .80*math.Exp(-math.Pow(out/(1.5*(2-crisp*.7)), 1.25)) + .20*math.Exp(-out/9)
			glow = .024*math.Exp(-out/22) + .0085*math.Exp(-out/90) + .0032*math.Exp(-out/320)
		}
		line, glow = light*line, light*glow*(.45+1.1*c)
		k, m := step(-1.6, 2.6, out), step(4, 90, out)
		var l [3]float64
		for i := range l {
			l[i] = base*haze[i] + line*mix(warm[i], crest[i], k) + glow*mix(crest[i], cool[i], m)
		}
		return srgb(l)
	}
}
