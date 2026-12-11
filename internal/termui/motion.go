package termui

import (
	"math"
	"time"
)

// Motion explains a change and then ends. Terminals draw whole characters, so
// smooth motion comes from three things: enough frames, positions finer than
// a character (see [Bar]), and colors that blend instead of switching.
const (
	// Frame is how often a moving view is drawn.
	Frame = time.Second / 30
	// SpinFrame is how often a spinner turns. Slower than Frame, so that
	// waiting costs next to nothing, and calm enough to look at for minutes.
	SpinFrame = 90 * time.Millisecond

	// Quick is for what answers a key press.
	Quick = 120 * time.Millisecond
	// Settle is for what arrives, grows, or fills.
	Settle = 420 * time.Millisecond
)

// Ease is a curve from 0 to 1 that starts fast and lands softly. All timed
// motion uses it.
func Ease(t float64) float64 { return 1 - math.Pow(1-clamp(t), 3) }

// Progress returns how far motion that began at start and takes d has come at
// now, eased. It is 1 once finished, and 0 before it began.
func Progress(start, now time.Time, d time.Duration) float64 {
	if start.IsZero() || d <= 0 {
		return 1
	}
	return Ease(float64(now.Sub(start)) / float64(d))
}

// Glide is a value that follows its target. Changing the target while it is
// moving bends its path instead of restarting it, so it can be steered by
// held-down keys. It never overshoots: in characters, an overshoot reads as a
// mistake.
type Glide struct {
	at, speed, target float64
	last              time.Time
}

// NewGlide returns a Glide resting at v.
func NewGlide(v float64) Glide { return Glide{at: v, target: v} }

// stiffness is how fast a Glide follows; about 150 ms to arrive.
const stiffness = 34.0

// To sets the target.
func (g *Glide) To(v float64) { g.target = v }

// Jump moves to v at once, for changes that are not motion, such as the first
// frame or reduced motion.
func (g *Glide) Jump(v float64) { *g = Glide{at: v, target: v, last: g.last} }

// Step advances to now and returns the value.
func (g *Glide) Step(now time.Time) float64 {
	dt := now.Sub(g.last).Seconds()
	if g.last.IsZero() || dt > 0.1 {
		dt = Frame.Seconds() // After a rest, start with an ordinary frame.
	}
	g.last = now
	if dt <= 0 {
		return g.at
	}
	// The exact solution of a critically damped spring, stable at any dt.
	distance := g.at - g.target
	decay := math.Exp(-stiffness * dt)
	carry := (g.speed + stiffness*distance) * dt
	g.at = g.target + (distance+carry)*decay
	g.speed = (g.speed - stiffness*carry) * decay
	if g.Resting() {
		g.at, g.speed = g.target, 0
	}
	return g.at
}

// At returns the value without advancing it.
func (g Glide) At() float64 { return g.at }

// Target returns where it is going.
func (g Glide) Target() float64 { return g.target }

// Resting reports whether it has arrived.
func (g Glide) Resting() bool {
	return math.Abs(g.at-g.target) < 0.004 && math.Abs(g.speed) < 0.05
}
