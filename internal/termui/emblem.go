package termui

import (
	"fmt"
	"image/color"
	"math"
	"strconv"
	"strings"
	"sync"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/lucasb-eyer/go-colorful"
)

// The emblem is drawn from the same outline as brand/emblem/emblem-small.svg,
// the drawing for small sizes. The dot is drawn separately, because it shows
// a state. Coordinates are those of the SVG: a square of 52 units from (6, 6).
const (
	emblemPath = "M6 6H32C33.57 6 35.11 6.14 36.6 6.41C33.77 9.05 32 12.82 32 17C32 21.89 34.42 26.22 38.14 28.85Q35.55 30.45 30.16 32.34Q25.39 34.02 22.75 35.47V18C22.75 16.21 21.29 14.75 19.5 14.75C17.71 14.75 16.25 16.21 16.25 18V46C16.25 47.79 17.71 49.25 19.5 49.25C21.29 49.25 22.75 47.79 22.75 46Q22.75 43.34 24.99 41.72Q26.78 40.42 32.32 38.48Q40.08 35.75 43.32 33.13Q44.31 32.33 45.13 31.44C45.58 31.48 46.04 31.5 46.5 31.5C50.86 31.5 54.77 29.58 57.42 26.53C57.8 28.3 58 30.13 58 32C58 46.36 46.36 58 32 58H6Z"
	emblemFrom = 6.0
	emblemSize = 52.0
	dotX, dotY = 46.5, 17.0
	dotRadius  = 9.5
)

// Emblem is Deployer's D with a preview as its dot.
type Emblem struct {
	// Rows is the height in lines. The emblem is twice as many columns wide,
	// which makes it square.
	Rows int
	// Logo draws the emblem as it is in the logo. Otherwise its dot shows the
	// state Dot.
	Logo bool
	Dot  Dot
	// Life is the share of the lifetime that is left. The running dot drains
	// clockwise as it goes down.
	Life float64
	// Drawn is how much of the D is there, from 0 to 1, for an entrance. It
	// appears from the top.
	Drawn float64
	// Pop is how much of the dot is there, from 0 to 1.
	Pop float64
}

// Text is the emblem in three lines of ordinary characters, for places where
// the drawn one is too large or colors can't be mixed.
func (s Style) Text(d Dot, now time.Time) []string {
	return []string{s.Bold("●") + "  " + s.Dot(d, now), s.Bold("├──╯"), s.Bold("●")}
}

// Lines draws the emblem with two square pixels per character, each in its
// own color, so its curves are smooth. It returns nil if the theme can't mix
// colors.
func (e Emblem) Lines(s Style, now time.Time) []string {
	if !s.Enabled || !s.Theme.Mixes() || e.Rows <= 0 {
		return nil
	}
	size := e.Rows * 2
	body, unit := emblemMask(size), emblemSize/float64(size)
	_, role := e.Dot.look(now)
	if e.Logo {
		e.Dot, e.Life, role = Running, 1, Signal
	}
	ink, dot := s.Theme.solid(Ink), s.Theme.solid(role)
	pixel := func(px, py int) colorful.Color {
		x, y := emblemFrom+(float64(px)+0.5)*unit, emblemFrom+(float64(py)+0.5)*unit
		// The edge of the drawing is soft, so it moves smoothly.
		shown := clamp((e.Drawn*(emblemSize+16) - (y - emblemFrom)) / 16)
		c := s.Theme.bg.BlendRgb(ink, body[py*size+px]*shown)
		c = c.BlendRgb(dot, e.dotAt(x-dotX, y-dotY, unit, now))
		return c.BlendRgb(s.Theme.bg, s.hidden)
	}
	lines := make([]string, e.Rows)
	for row := range lines {
		var b strings.Builder
		for px := range size {
			top, bottom := pixel(px, row*2), pixel(px, row*2+1)
			b.WriteString(halves(top, bottom, s.Theme.bg))
		}
		lines[row] = b.String()
	}
	return lines
}

// halves is one character whose upper and lower half have their own color.
// Halves in the background color are left out, so the emblem also sits well
// on transparent backgrounds.
func halves(top, bottom, bg colorful.Color) string {
	noTop, noBottom := same(top, bg), same(bottom, bg)
	style := lipgloss.NewStyle()
	switch {
	case noTop && noBottom:
		return " "
	case same(top, bottom):
		return style.Foreground(top).Render("█")
	case noTop:
		return style.Foreground(bottom).Render("▄")
	case noBottom:
		return style.Foreground(top).Render("▀")
	default:
		return style.Foreground(top).Background(color.Color(bottom)).Render("▀")
	}
}

func same(a, b colorful.Color) bool { return a.DistanceRgb(b) < 0.012 }

// dotAt returns how much the dot covers a pixel at (x, y) from its center.
// unit is the size of a pixel, over which edges are softened.
func (e Emblem) dotAt(x, y, unit float64, now time.Time) float64 {
	pop := clamp(e.Pop)
	if pop == 0 {
		return 0
	}
	soft := func(distance float64) float64 { return clamp(0.5 - distance/unit) }
	r := math.Hypot(x, y)
	radius := dotRadius * pop
	ring := func() float64 { return soft(math.Abs(r-(radius-2.2)) - 2.2) }
	// The angle clockwise from twelve o'clock, as a share of a full turn.
	turn := math.Mod(math.Atan2(x, -y)/(2*math.Pi)+1, 1)
	// arc softens both ends of the part of the turn from 0 to length.
	arc := func(at, length float64) float64 {
		if length >= 1 {
			return 1
		}
		around := 2 * math.Pi * max(r, unit)
		return clamp(0.5+min(at, length-at)*around/unit) + clamp(0.5+(at-1)*around/unit)
	}
	switch e.Dot {
	case Busy:
		const perTurn = 1400
		at := math.Mod(turn-float64(now.UnixMilli()%perTurn)/perTurn+1, 1)
		return ring() * clamp(arc(at, 0.72))
	case Running, Ending, Done:
		if e.Life > 0.99 {
			return soft(r - radius)
		}
		// A thin rim keeps the full circle visible around what is left.
		rim := soft(math.Abs(r-(radius-0.9)) - 0.9)
		life := clamp(e.Life)
		return max(rim, soft(r-radius)*clamp(arc(math.Mod(turn+life, 1), life)))
	case Failed:
		u, v := math.Abs(x+y)/math.Sqrt2, math.Abs(x-y)/math.Sqrt2
		return max(soft(max(u-2.4, v-radius)), soft(max(v-2.4, u-radius)))
	case Expired:
		at := math.Mod(turn*4, 1)
		return ring() * clamp(arc(at/4, 0.5/4))
	default:
		return ring()
	}
}

var emblemMasks sync.Map // Pixel size → []float64

// emblemMask returns how much the D covers each pixel of a square.
func emblemMask(size int) []float64 {
	if m, ok := emblemMasks.Load(size); ok {
		return m.([]float64)
	}
	const samples = 6
	outline := flatten(emblemPath)
	mask := make([]float64, size*size)
	step := emblemSize / float64(size*samples)
	for sy := range size * samples {
		y := emblemFrom + (float64(sy)+0.5)*step
		for sx := range size * samples {
			if inside(outline, emblemFrom+(float64(sx)+0.5)*step, y) {
				mask[sy/samples*size+sx/samples] += 1.0 / (samples * samples)
			}
		}
	}
	emblemMasks.Store(size, mask)
	return mask
}

type point struct{ x, y float64 }

// inside reports whether (x, y) lies within a closed outline.
func inside(outline []point, x, y float64) bool {
	in := false
	for i, a := range outline {
		b := outline[(i+1)%len(outline)]
		if (a.y > y) != (b.y > y) && x < (b.x-a.x)*(y-a.y)/(b.y-a.y)+a.x {
			in = !in
		}
	}
	return in
}

// flatten turns an SVG path of one closed shape into short straight lines. It
// knows the absolute commands the emblem uses: M, H, V, C, Q, and Z.
func flatten(path string) []point {
	var out []point
	var at point
	curve := func(p ...point) {
		const steps = 12
		for n := 1; n <= steps; n++ {
			t := float64(n) / steps
			q := append([]point{at}, p...)
			for len(q) > 1 { // De Casteljau: works for both kinds of curves.
				for i := range len(q) - 1 {
					q[i] = point{q[i].x + (q[i+1].x-q[i].x)*t, q[i].y + (q[i+1].y-q[i].y)*t}
				}
				q = q[:len(q)-1]
			}
			out = append(out, q[0])
		}
		at = p[len(p)-1]
	}
	for len(path) > 0 {
		command := path[0]
		end := strings.IndexAny(path[1:], "MHVCQZ") + 1
		if end == 0 {
			end = len(path)
		}
		var n []float64
		for _, f := range strings.Fields(path[1:end]) {
			v, err := strconv.ParseFloat(f, 64)
			if err != nil {
				panic(fmt.Sprintf("termui: emblem path: %v", err))
			}
			n = append(n, v)
		}
		path = path[end:]
		switch command {
		case 'M':
			at = point{n[0], n[1]}
			out = append(out, at)
		case 'H':
			at.x = n[0]
			out = append(out, at)
		case 'V':
			at.y = n[0]
			out = append(out, at)
		case 'Q':
			curve(point{n[0], n[1]}, point{n[2], n[3]})
		case 'C':
			curve(point{n[0], n[1]}, point{n[2], n[3]}, point{n[4], n[5]})
		}
	}
	return out
}
