package reservoir

import (
	"fmt"
	"math"
	"slices"
)

// Task is a table to learn from: predict Outputs, Horizon rows ahead, from
// Inputs.
type Task struct {
	Inputs, Outputs         [][]float64
	InputNames, OutputNames []string
	Horizon, Units          int
	Seed                    uint64
	Quick                   bool // skip the search for settings
}

// Report compares the reservoir with simpler models on rows none of them saw.
type Report struct {
	Rows, TestRows            int
	Reservoir, Linear, Repeat float64 // NRMSE; Repeat is NaN unless the inputs hold the targets
	LinearRows                int     // history the linear model reads
	Verdict                   string
	Model                     *Model // trained again on all rows
	LinearModel               *Linear
}

// TrainAndCompare holds back the last fifth of the rows, trains a reservoir and
// a linear model on the rest, scores both, then trains the reservoir again on
// everything.
func TrainAndCompare(t Task) (*Report, error) {
	n := len(t.Inputs) - t.Horizon
	if len(t.Inputs) != len(t.Outputs) || t.Horizon < 0 {
		return nil, fmt.Errorf("inputs and outputs must have the same number of rows")
	}
	if n < 60 {
		return nil, fmt.Errorf("%d usable rows are too few; at least 60 are needed", max(n, 0))
	}
	x, y := t.Inputs[:n], t.Outputs[t.Horizon:]
	c := DefaultConfig(len(x[0]), len(y[0]), t.Units)
	c.Seed, c.Washout = t.Seed, min(100, n/10)
	cut := split(n)
	// Rows whose answer lies in the held-back part would leak it.
	fit := cut - t.Horizon
	if fit < c.Washout+20 {
		return nil, fmt.Errorf("a horizon of %d rows leaves too few rows to train on", t.Horizon)
	}
	var m *Model
	var err error
	if t.Quick {
		m, err = Train(c, x[:fit], y[:fit])
	} else {
		m, err = ChooseReservoir(c, x[:fit], y[:fit])
	}
	if err != nil {
		return nil, err
	}
	l, err := ChooseLinear(x[:fit], y[:fit])
	if err != nil {
		return nil, err
	}
	out, err := m.Run(x)
	if err != nil {
		return nil, err
	}
	r := &Report{Rows: len(t.Inputs), TestRows: n - cut, LinearRows: l.K, LinearModel: l,
		Reservoir: NRMSE(out[cut:], y[cut:]), Linear: NRMSE(l.Run(x)[cut:], y[cut:]),
		Repeat: math.NaN()}
	if t.Horizon > 0 && covers(t.InputNames, t.OutputNames) {
		r.Repeat = NRMSE(t.Outputs[cut:n], y[cut:])
	}
	best := math.Min(r.Reservoir, r.Linear)
	switch {
	case math.IsNaN(r.Reservoir):
		r.Verdict = "The target doesn't change in the held-back rows, so there is nothing to score."
	case r.Repeat <= best:
		r.Verdict = "Repeating the last value beat both models. This series may not be predictable from its own past."
	case best > 0.95:
		r.Verdict = "Neither model did better than guessing the average. There may be nothing here to predict."
	case r.Reservoir < 0.95*r.Linear:
		r.Verdict = "The reservoir did better than the linear model."
	case r.Linear < 0.95*r.Reservoir:
		r.Verdict = "The linear model did better. For this series, use that instead."
	default:
		r.Verdict = "It's a draw. The linear model is simpler, so prefer that."
	}
	if r.Model, err = Train(m.Net.Config, x, y); err != nil {
		return nil, err
	}
	r.Model.InputNames, r.Model.OutputNames, r.Model.Horizon = t.InputNames, t.OutputNames, t.Horizon
	return r, nil
}

// covers reports whether every output is also an input.
func covers(in, out []string) bool {
	for _, o := range out {
		if !slices.Contains(in, o) {
			return false
		}
	}
	return true
}
