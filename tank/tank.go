// Package tank simulates a shallow tank of water and uses it as a reservoir:
// taps make ripples, a few probes read the surface, and only the readout of the
// probes is trained.
package tank

import (
	"errors"
	"fmt"
	"math"

	"github.com/softdevstudio/reservoircomputing/reservoir"
)

const (
	// Size is the number of cells along each side of the tank.
	Size = 40
	// Probes is the number of points where the surface is read.
	Probes = 12
	// StepMS is how much real time one step stands for.
	StepMS = 15

	reach = 4   // how far from its centre a pebble pushes the water
	speed = 0.2 // squared wave speed; the scheme is stable below 0.5
	// damping is the share of the surface's motion kept at each step. Less
	// damping rings for longer but smears the rhythm: 0.985 names about 95% of
	// rhythms correctly where 0.9 names about 99%.
	damping = 0.9
)

// Tank is a square of water with reflecting walls.
type Tank struct {
	h, prev, next []float64
	probes        []int
}

// New returns a tank at rest. The seed places the probes.
func New(seed uint64) *Tank {
	t := &Tank{h: make([]float64, Size*Size), prev: make([]float64, Size*Size), next: make([]float64, Size*Size)}
	r := reservoir.NewRNG(seed)
	used := map[int]bool{}
	for len(t.probes) < Probes {
		c := (3+r.Intn(Size-6))*Size + 3 + r.Intn(Size-6)
		if !used[c] {
			used[c] = true
			t.probes = append(t.probes, c)
		}
	}
	return t
}

// Reset brings the water to rest.
func (t *Tank) Reset() {
	clear(t.h)
	clear(t.prev)
}

// Tap drops a pebble at column x, row y (cells). The pebble pushes up a smooth
// bump, since a sharp one would break up into a checkerboard. The average height
// stays zero.
func (t *Tank) Tap(x, y int) {
	x, y = min(max(x, reach), Size-1-reach), min(max(y, reach), Size-1-reach)
	sum := 0.0
	for dy := -reach; dy <= reach; dy++ {
		for dx := -reach; dx <= reach; dx++ {
			v := 2.2 * math.Exp(-float64(dx*dx+dy*dy)/3.2)
			i := (y+dy)*Size + x + dx
			t.h[i] += v
			t.prev[i] += v
			sum += v
		}
	}
	for i := range t.h {
		t.h[i] -= sum / (Size * Size)
		t.prev[i] -= sum / (Size * Size)
	}
}

// Step moves the water on by one step.
func (t *Tank) Step() {
	for y := 0; y < Size; y++ {
		up, down := max(y-1, 0)*Size, min(y+1, Size-1)*Size
		row := y * Size
		for x := 0; x < Size; x++ {
			i := row + x
			c := t.h[i]
			lap := t.h[up+x] + t.h[down+x] + t.h[row+max(x-1, 0)] + t.h[row+min(x+1, Size-1)] - float64(4*c)
			t.next[i] = c + float64(damping*(c-t.prev[i])) + float64(speed*lap)
		}
	}
	t.prev, t.h, t.next = t.h, t.next, t.prev
}

// Heights returns the surface, row by row. It is only valid until the next Step.
func (t *Tank) Heights() []float64 { return t.h }

// ProbeCells returns the cell numbers of the probes.
func (t *Tank) ProbeCells() []int { return t.probes }

// Read returns the water height at each probe.
func (t *Tank) Read() []float64 {
	out := make([]float64, len(t.probes))
	for i, c := range t.probes {
		out[i] = t.h[c]
	}
	return out
}

// Energy returns the motion plus the stretch of the surface.
func (t *Tank) Energy() float64 {
	e := 0.0
	for y := 0; y < Size; y++ {
		for x := 0; x < Size; x++ {
			i := y*Size + x
			v := t.h[i] - t.prev[i]
			e += v * v
			if x+1 < Size {
				e += speed * (t.h[i+1] - t.h[i]) * (t.prev[i+1] - t.prev[i])
			}
			if y+1 < Size {
				e += speed * (t.h[i+Size] - t.h[i]) * (t.prev[i+Size] - t.prev[i])
			}
		}
	}
	return e
}

// Limits on a tapped rhythm.
const (
	MinTaps  = 2
	MaxTaps  = 12
	MaxGapMS = 1500
	MinGapMS = 60
	readGap  = 12 // steps between the last tap and the reading
)

// DropX and DropY are where every pebble lands, so that only timing matters.
const (
	DropX = 10
	DropY = 15
)

// Rhythm is a list of gaps between taps, in milliseconds.
type Rhythm []float64

// Check reports why a rhythm can't be used, or nil.
func (r Rhythm) Check() error {
	if len(r)+1 < MinTaps || len(r)+1 > MaxTaps {
		return fmt.Errorf("a rhythm needs %d to %d taps, this one has %d", MinTaps, MaxTaps, len(r)+1)
	}
	for _, g := range r {
		if !(g >= MinGapMS && g <= MaxGapMS) {
			return fmt.Errorf("the gaps between taps must be %d to %d milliseconds", MinGapMS, MaxGapMS)
		}
	}
	return nil
}

// respond plays a rhythm into still water and reads the probes shortly after
// the last tap.
func (t *Tank) respond(r Rhythm) []float64 {
	t.Reset()
	at, now := 0.0, 0
	t.Tap(DropX, DropY)
	for _, g := range r {
		at += g / StepMS
		for ; now < int(math.Round(at)); now++ {
			t.Step()
		}
		t.Tap(DropX, DropY)
	}
	for i := 0; i < readGap; i++ {
		t.Step()
	}
	return t.Read()
}

// Listener tells two rhythms apart from the ripples they leave.
type Listener struct {
	tank    *Tank
	scale   reservoir.Scaler
	readout *reservoir.Readout
	// Accuracy is the share of fresh variations named correctly. JustLastTap is
	// the same for a linear model that sees only the latest tap, and GapList for
	// one that is handed the whole list of gaps.
	Accuracy, JustLastTap, GapList float64
	// Trained and Tested count the variations used.
	Trained, Tested int
}

func gauss(r *reservoir.RNG) float64 {
	return math.Sqrt(-2*math.Log(1-r.Float64())) * math.Cos(2*math.Pi*r.Float64())
}

// vary returns a slightly different performance of a rhythm: another tempo (up
// to 10% either way) and uneven gaps (6% typical).
func vary(in Rhythm, r *reservoir.RNG) Rhythm {
	tempo := 1 + r.Uniform(0.10)
	out := make(Rhythm, len(in))
	for i, g := range in {
		out[i] = math.Min(math.Max(g*tempo*(1+0.06*gauss(r)), MinGapMS), 2*MaxGapMS)
	}
	return out
}

func classify(train, test [][]float64) (*reservoir.Readout, reservoir.Scaler, float64, error) {
	s := reservoir.FitScaler(train)
	norm := func(f []float64) []float64 {
		out := make([]float64, len(f))
		for i, v := range f {
			out[i] = (v - s.Mean[i]) / s.Scale[i]
		}
		return out
	}
	acc := reservoir.NewRidge(len(train[0]), 1)
	for i, f := range train {
		acc.Add(norm(f), []float64{float64(1 - 2*(i%2))})
	}
	ro, err := acc.Solve(0.3)
	if err != nil {
		return nil, s, 0, err
	}
	right, y := 0.0, []float64{0}
	for i, f := range test {
		ro.Apply(norm(f), y)
		switch {
		case math.Abs(y[0]) < 1e-9:
			right += 0.5 // no opinion: a coin toss
		case (y[0] > 0) == (i%2 == 0):
			right++
		}
	}
	return ro, s, right / float64(len(test)), nil
}

// Learn trains a listener on performances of rhythm A and of rhythm B. It makes
// variations of them for training and fresh ones for the score.
func Learn(a, b []Rhythm, seed uint64) (*Listener, error) {
	if len(a) == 0 || len(b) == 0 {
		return nil, errors.New("both rhythms need at least one example")
	}
	for _, r := range append(append([]Rhythm{}, a...), b...) {
		if err := r.Check(); err != nil {
			return nil, err
		}
	}
	const train, test = 240, 400
	l := &Listener{tank: New(seed), Trained: train, Tested: test}
	r := reservoir.NewRNG(seed + 1)
	var probes, last, gaps [][]float64
	for i := 0; i < train+test; i++ {
		src := a
		if i%2 == 1 {
			src = b
		}
		v := vary(src[(i/2)%len(src)], r)
		probes = append(probes, l.tank.respond(v))
		last = append(last, []float64{1}) // a tap happened; that is all it knows
		g := make([]float64, MaxTaps-1)   // newest gap first
		for j := range v {
			g[j] = v[len(v)-1-j]
		}
		gaps = append(gaps, g)
	}
	var err error
	if l.readout, l.scale, l.Accuracy, err = classify(probes[:train], probes[train:]); err != nil {
		return nil, err
	}
	if _, _, l.JustLastTap, err = classify(last[:train], last[train:]); err != nil {
		return nil, err
	}
	if _, _, l.GapList, err = classify(gaps[:train], gaps[train:]); err != nil {
		return nil, err
	}
	return l, nil
}

// Name says which rhythm this sounds like: above zero for A, below for B. Near
// zero (within about 0.3) it can't tell.
func (l *Listener) Name(r Rhythm) (float64, error) {
	if err := r.Check(); err != nil {
		return 0, err
	}
	f, y := l.tank.respond(r), []float64{0}
	for i := range f {
		f[i] = (f[i] - l.scale.Mean[i]) / l.scale.Scale[i]
	}
	l.readout.Apply(f, y)
	return y[0], nil
}
