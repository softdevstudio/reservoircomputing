package reservoir

import (
	"errors"
	"fmt"
	"math"
)

// Readout is a linear map: y = Weights*f + Intercept.
type Readout struct {
	Weights   [][]float64 `json:"weights"` // outputs by features
	Intercept []float64   `json:"intercept"`
}

// Apply writes the readout of the features f into y.
func (r *Readout) Apply(f, y []float64) {
	for o, w := range r.Weights {
		s := r.Intercept[o]
		for i, v := range f {
			s += float64(w[i] * v)
		}
		y[o] = s
	}
}

// Ridge collects feature and target pairs one at a time and solves the ridge
// regression for them, so the pairs themselves needn't be kept.
type Ridge struct {
	nf, no int
	n      float64
	mf, my []float64
	xx     []float64 // nf by nf, lower half
	xy     []float64 // nf by no
	dx, dy []float64
}

// NewRidge returns an empty regression with the given numbers of features and
// outputs.
func NewRidge(features, outputs int) *Ridge {
	return &Ridge{nf: features, no: outputs,
		mf: make([]float64, features), my: make([]float64, outputs),
		xx: make([]float64, features*features), xy: make([]float64, features*outputs),
		dx: make([]float64, features), dy: make([]float64, outputs)}
}

// Add takes one pair. The sums are kept centred on the running mean.
func (r *Ridge) Add(f, y []float64) {
	r.n++
	for i, v := range f {
		r.dx[i] = v - r.mf[i]
		r.mf[i] += r.dx[i] / r.n
	}
	for o, v := range y {
		r.dy[o] = v - r.my[o]
		r.my[o] += r.dy[o] / r.n
	}
	c := (r.n - 1) / r.n
	for i, d := range r.dx {
		a := d * c
		row := r.xx[i*r.nf : i*r.nf+i+1]
		for j := range row {
			row[j] += float64(a * r.dx[j])
		}
		for o, e := range r.dy {
			r.xy[i*r.no+o] += float64(a * e)
		}
	}
}

// Solve returns the readout for the penalty lambda. The intercept is not
// penalised. Solve can be called again with another penalty.
func (r *Ridge) Solve(lambda float64) (*Readout, error) {
	if r.n < 2 {
		return nil, errors.New("not enough rows to train on")
	}
	n := r.nf
	l := make([]float64, len(r.xx))
	copy(l, r.xx)
	big := 0.0
	for i := 0; i < n; i++ {
		l[i*n+i] += lambda
		big = math.Max(big, l[i*n+i])
	}
	for i := 0; i < n; i++ {
		li := l[i*n : i*n+i+1]
		for j := 0; j <= i; j++ {
			lj := l[j*n : j*n+j+1]
			s := li[j]
			for k := 0; k < j; k++ {
				s -= float64(li[k] * lj[k])
			}
			if i != j {
				li[j] = s / lj[j]
				continue
			}
			if !(s > big*1e-15) {
				return nil, fmt.Errorf("the training equations have no single solution; raise the ridge penalty (now %g)", lambda)
			}
			li[i] = math.Sqrt(s)
		}
	}
	out := &Readout{Weights: make([][]float64, r.no), Intercept: make([]float64, r.no)}
	for o := range out.Weights {
		w := make([]float64, n)
		for i := 0; i < n; i++ {
			s := r.xy[i*r.no+o]
			for k := 0; k < i; k++ {
				s -= float64(l[i*n+k] * w[k])
			}
			w[i] = s / l[i*n+i]
		}
		for i := n - 1; i >= 0; i-- {
			s := w[i]
			for k := i + 1; k < n; k++ {
				s -= float64(l[k*n+i] * w[k])
			}
			w[i] = s / l[i*n+i]
		}
		b := r.my[o]
		for i, v := range w {
			b -= float64(v * r.mf[i])
		}
		out.Weights[o], out.Intercept[o] = w, b
	}
	return out, nil
}

// Scaler shifts and scales columns to mean 0 and standard deviation 1.
type Scaler struct {
	Mean  []float64 `json:"mean"`
	Scale []float64 `json:"scale"`
}

// FitScaler measures the columns of rows. A constant column gets scale 1.
func FitScaler(rows [][]float64) Scaler {
	n := len(rows[0])
	s := Scaler{Mean: make([]float64, n), Scale: make([]float64, n)}
	for j := 0; j < n; j++ {
		m, q := 0.0, 0.0
		for i, r := range rows {
			d := r[j] - m
			m += d / float64(i+1)
			q += float64(d * (r[j] - m))
		}
		sd := math.Sqrt(q / float64(len(rows)))
		if !(sd > 1e-12*math.Max(1, math.Abs(m))) || math.IsInf(sd, 0) {
			sd = 1
		}
		s.Mean[j], s.Scale[j] = m, sd
	}
	return s
}

func (s Scaler) to(in, out []float64) {
	for i, v := range in {
		out[i] = (v - s.Mean[i]) / s.Scale[i]
	}
}

func (s Scaler) back(in, out []float64) {
	for i, v := range in {
		out[i] = float64(v*s.Scale[i]) + s.Mean[i]
	}
}

func checkRows(name string, rows [][]float64, width int) error {
	for i, r := range rows {
		if len(r) != width {
			return fmt.Errorf("%s row %d has %d values, expected %d", name, i+1, len(r), width)
		}
		for j, v := range r {
			if math.IsNaN(v) || math.Abs(v) > 1e150 {
				return fmt.Errorf("%s row %d, column %d is not a usable number", name, i+1, j+1)
			}
		}
	}
	return nil
}
