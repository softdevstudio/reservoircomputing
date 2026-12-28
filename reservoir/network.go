// Package reservoir is a small reservoir computing engine: a fixed random
// network (the reservoir) and a linear readout, which is the only part that is
// trained.
package reservoir

import (
	"errors"
	"fmt"
	"math"
)

// MaxUnits is the largest reservoir the engine accepts.
const MaxUnits = 2000

// MaxSeed is the largest seed. It fits a JavaScript number exactly, so the
// browser and the command-line tool can share seeds.
const MaxSeed = 1<<53 - 1

// Config describes a reservoir and how its readout is trained.
type Config struct {
	Inputs         int     `json:"inputs"`
	Outputs        int     `json:"outputs"`
	Units          int     `json:"units"`
	SpectralRadius float64 `json:"spectralRadius"`
	LeakRate       float64 `json:"leakRate"`
	InputScale     float64 `json:"inputScale"`
	Density        float64 `json:"density"`
	Bias           float64 `json:"bias"`
	Seed           uint64  `json:"seed"`
	Ridge          float64 `json:"ridge"`
	Washout        int     `json:"washout"`
	PassInput      bool    `json:"passInput"`
	Squares        bool    `json:"squares"`
}

// DefaultConfig returns settings that are a fair start for most series.
func DefaultConfig(inputs, outputs, units int) Config {
	d := 1.0
	if units > 10 {
		d = 10 / float64(units)
	}
	return Config{Inputs: inputs, Outputs: outputs, Units: units,
		SpectralRadius: 0.9, LeakRate: 1, InputScale: 0.5, Density: d, Bias: 0.2,
		Seed: 1, Ridge: 1e-6, Washout: 100, PassInput: true}
}

func between(name string, v, lo, hi float64) error {
	if !(v >= lo && v <= hi) { // also catches NaN
		return fmt.Errorf("%s must be between %g and %g, got %g", name, lo, hi, v)
	}
	return nil
}

// Validate reports the first setting that is out of range.
func (c Config) Validate() error {
	switch {
	case c.Inputs < 1 || c.Inputs > 1000:
		return fmt.Errorf("inputs must be between 1 and 1000, got %d", c.Inputs)
	case c.Outputs < 1 || c.Outputs > 1000:
		return fmt.Errorf("outputs must be between 1 and 1000, got %d", c.Outputs)
	case c.Units < 1 || c.Units > MaxUnits:
		return fmt.Errorf("units must be between 1 and %d, got %d", MaxUnits, c.Units)
	case c.Washout < 0:
		return fmt.Errorf("washout can't be negative, got %d", c.Washout)
	case c.Seed > MaxSeed:
		return fmt.Errorf("seed must be at most %d", uint64(MaxSeed))
	case !(c.LeakRate > 0 && c.LeakRate <= 1):
		return fmt.Errorf("leak rate must be above 0 and at most 1, got %g", c.LeakRate)
	case !(c.Density > 0 && c.Density <= 1):
		return fmt.Errorf("density must be above 0 and at most 1, got %g", c.Density)
	}
	return errors.Join(
		between("spectral radius", c.SpectralRadius, 0, 5),
		between("input scale", c.InputScale, 0, 1000),
		between("bias", c.Bias, 0, 1000),
		between("ridge", c.Ridge, 0, 1e12))
}

// Sparse is a square matrix stored row by row: the entries of row i are
// Values[RowStart[i]:RowStart[i+1]], in columns Columns[...].
type Sparse struct {
	RowStart []int     `json:"rowStart"`
	Columns  []int     `json:"columns"`
	Values   []float64 `json:"values"`
}

func (s *Sparse) mul(v, out []float64) {
	for i := range out {
		sum := 0.0
		for k := s.RowStart[i]; k < s.RowStart[i+1]; k++ {
			sum += float64(s.Values[k] * v[s.Columns[k]])
		}
		out[i] = sum
	}
}

// ErrNoCycles means the recurrent weights have no lasting feedback, so there is
// no spectral radius to scale.
var ErrNoCycles = errors.New("the random network has no feedback loops; raise the density or the number of units")

// SpectralRadius estimates the size of the largest eigenvalue of an n by n
// matrix. Random matrices usually have a complex pair on top, which makes plain
// power iteration swing for ever, so this takes the average growth rate of
// W^k v over many late steps, where the swings cancel out.
func (s *Sparse) SpectralRadius() (float64, error) {
	const skip, steps = 1000, 6000
	n := len(s.RowStart) - 1
	r := NewRNG(12345)
	v, w := make([]float64, n), make([]float64, n)
	for i := range v {
		v[i] = r.Uniform(1)
	}
	logSum := 0.0
	for t := 0; t < skip+steps; t++ {
		s.mul(v, w)
		norm := 0.0
		for _, x := range w {
			norm += float64(x * x)
		}
		norm = math.Sqrt(norm)
		if norm < 1e-200 {
			return 0, ErrNoCycles
		}
		for i := range w {
			w[i] /= norm
		}
		if t >= skip {
			logSum += math.Log(norm)
		}
		v, w = w, v
	}
	return math.Exp(logSum / steps), nil
}

// Network is a fixed random reservoir. Nothing in it is ever trained.
type Network struct {
	Config
	W   Sparse    // Units by Units
	Win []float64 // Units by Inputs, row by row
	B   []float64 // Units
}

// NewNetwork draws the reservoir for the config. The same config always gives
// the same network.
func NewNetwork(c Config) (*Network, error) {
	if err := c.Validate(); err != nil {
		return nil, err
	}
	r := NewRNG(c.Seed)
	n := &Network{Config: c}
	n.Win = make([]float64, c.Units*c.Inputs)
	for i := range n.Win {
		n.Win[i] = r.Uniform(1) * c.InputScale
	}
	n.B = make([]float64, c.Units)
	for i := range n.B {
		n.B[i] = r.Uniform(1) * c.Bias
	}
	n.W.RowStart = make([]int, 1, c.Units+1)
	n.W.Columns, n.W.Values = []int{}, []float64{}
	for i := 0; i < c.Units; i++ {
		for j := 0; j < c.Units; j++ {
			if r.Float64() < c.Density {
				n.W.Columns = append(n.W.Columns, j)
				n.W.Values = append(n.W.Values, r.Uniform(1))
			}
		}
		n.W.RowStart = append(n.W.RowStart, len(n.W.Columns))
	}
	scale := 0.0
	if c.SpectralRadius > 0 {
		rad, err := n.W.SpectralRadius()
		if err != nil {
			return nil, err
		}
		scale = c.SpectralRadius / rad
	}
	for i := range n.W.Values {
		n.W.Values[i] *= scale
	}
	return n, nil
}

// Step advances the state x by one input u, using tmp as scratch space. All
// slices must have the right length. The products are rounded one by one
// (float64(a*b)) because Go may otherwise fuse them on some processors and
// give slightly different answers there.
func (n *Network) Step(x, u, tmp []float64) {
	a := n.LeakRate
	for i := range tmp {
		s := n.B[i]
		for j, v := range u {
			s += float64(n.Win[i*n.Inputs+j] * v)
		}
		for k := n.W.RowStart[i]; k < n.W.RowStart[i+1]; k++ {
			s += float64(n.W.Values[k] * x[n.W.Columns[k]])
		}
		tmp[i] = float64((1-a)*x[i]) + float64(a*math.Tanh(s))
	}
	copy(x, tmp)
}

// Features returns how many numbers the readout sees at each step.
func (n *Network) Features() int {
	f := n.Units
	if n.Squares {
		f += n.Units
	}
	if n.PassInput {
		f += n.Inputs
	}
	return f
}

func (n *Network) features(x, u, out []float64) {
	k := copy(out, x)
	if n.Squares {
		for i, v := range x {
			out[k+i] = v * v
		}
		k += len(x)
	}
	if n.PassInput {
		copy(out[k:], u)
	}
}
