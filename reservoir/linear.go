package reservoir

import (
	"errors"
	"fmt"
	"math"
)

// Linear is the plain model every result is compared with: ridge regression on
// the last K input rows.
type Linear struct {
	K       int
	Ridge   float64
	Readout *Readout
	In, Out Scaler
}

// TrainLinear fits the linear model.
func TrainLinear(k int, ridge float64, inputs, targets [][]float64) (*Linear, error) {
	ms, err := trainLinears(k, []float64{ridge}, inputs, targets)
	if err != nil {
		return nil, err
	}
	return ms[0], nil
}

func trainLinears(k int, ridges []float64, inputs, targets [][]float64) ([]*Linear, error) {
	if k < 1 {
		return nil, errors.New("the linear model needs at least one row of input")
	}
	if len(inputs) != len(targets) || len(inputs) < k+10 {
		return nil, fmt.Errorf("%d rows are too few for a linear model on %d of them", len(inputs), k)
	}
	if err := errors.Join(checkRows("input", inputs, len(inputs[0])), checkRows("target", targets, len(targets[0]))); err != nil {
		return nil, err
	}
	base := Linear{K: k, In: FitScaler(inputs), Out: FitScaler(targets)}
	acc := NewRidge(k*len(inputs[0]), len(targets[0]))
	r := base.NewRunner()
	y := make([]float64, len(targets[0]))
	for t := range inputs {
		r.push(inputs[t])
		if t >= k-1 {
			base.Out.to(targets[t], y)
			acc.Add(r.f, y)
		}
	}
	var out []*Linear
	var last error
	for _, l := range ridges {
		ro, err := acc.Solve(l)
		if err != nil {
			last = err
			continue
		}
		m := base
		m.Ridge, m.Readout = l, ro
		out = append(out, &m)
	}
	if len(out) == 0 {
		return nil, last
	}
	return out, nil
}

// LinearRunner runs a linear model one row at a time.
type LinearRunner struct {
	m *Linear
	f []float64 // newest row first
}

// NewRunner returns a runner whose history is all average values.
func (m *Linear) NewRunner() *LinearRunner {
	return &LinearRunner{m: m, f: make([]float64, m.K*len(m.In.Mean))}
}

func (r *LinearRunner) push(u []float64) {
	n := len(u)
	copy(r.f[n:], r.f)
	r.m.In.to(u, r.f[:n])
}

// Step takes one input row and returns the output row.
func (r *LinearRunner) Step(u []float64) []float64 {
	r.push(u)
	y := make([]float64, len(r.m.Out.Mean))
	r.m.Readout.Apply(r.f, y)
	r.m.Out.back(y, y)
	return y
}

// Run feeds all rows through the model.
func (m *Linear) Run(inputs [][]float64) [][]float64 {
	r := m.NewRunner()
	out := make([][]float64, len(inputs))
	for i, u := range inputs {
		out[i] = r.Step(u)
	}
	return out
}

// Forecast is Model.Forecast for the linear model.
func (m *Linear) Forecast(warmup [][]float64, steps int) ([][]float64, error) {
	r := m.NewRunner()
	var y []float64
	for _, u := range warmup {
		y = r.Step(u)
	}
	return freeRun(r.Step, y, steps, m.In)
}

var ridgeGrid = []float64{1e-8, 1e-6, 1e-4, 1e-2, 1}

// split keeps the last fifth back for choosing settings.
func split(n int) int { return n - n/5 }

// ChooseLinear picks the history length and the penalty on the last fifth of
// the rows, then trains on all of them.
func ChooseLinear(inputs, targets [][]float64) (*Linear, error) {
	cut := split(len(inputs))
	best, k, ridge := math.Inf(1), 0, 0.0
	var last error
	for _, kk := range []int{1, 2, 5, 10, 20, 50} {
		if kk*4 > cut || (kk > 5 && kk*len(inputs[0]) > 200) {
			break
		}
		ms, err := trainLinears(kk, ridgeGrid, inputs[:cut], targets[:cut])
		if err != nil {
			last = err
			continue
		}
		for _, m := range ms {
			if e := NRMSE(m.Run(inputs)[cut:], targets[cut:]); e < best {
				best, k, ridge = e, kk, m.Ridge
			}
		}
	}
	if k == 0 {
		if last != nil {
			return nil, last
		}
		k, ridge = 5, 1e-4 // the target stands still there, so nothing can be compared
	}
	return TrainLinear(k, ridge, inputs, targets)
}

// ChooseReservoir picks spectral radius, leak rate, input scale and penalty on
// the last fifth of the rows, then trains on all of them. The other settings
// come from c.
func ChooseReservoir(c Config, inputs, targets [][]float64) (*Model, error) {
	if err := checkTraining(c, inputs, targets); err != nil {
		return nil, err
	}
	cut := split(len(inputs))
	best, pick := math.Inf(1), c
	var last error
	for _, sr := range []float64{0.5, 0.9, 1.1} {
		for _, leak := range []float64{0.3, 1} {
			for _, in := range []float64{0.1, 0.5, 1} {
				t := c
				t.SpectralRadius, t.LeakRate, t.InputScale = sr, leak, in
				ms, err := trainMany(t, inputs[:cut], targets[:cut], ridgeGrid)
				if err != nil {
					last = err
					continue
				}
				for _, m := range ms {
					out, err := m.Run(inputs)
					if err != nil {
						return nil, err
					}
					if e := NRMSE(out[cut:], targets[cut:]); e < best {
						best, pick = e, m.Net.Config
					}
				}
			}
		}
	}
	if math.IsInf(best, 1) && last != nil {
		return nil, last
	}
	// If the target stands still in that stretch, pick is still c.
	return Train(pick, inputs, targets)
}
