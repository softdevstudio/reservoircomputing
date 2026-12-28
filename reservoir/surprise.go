package reservoir

import (
	"errors"
	"math"
	"sort"
)

// Surprise is a row the model didn't see coming.
type Surprise struct {
	Row  int     `json:"row"`  // position in the targets, from 0
	Size float64 `json:"size"` // error, in multiples of the typical error
}

// Surprises runs the model over the inputs and returns the rows whose error is
// more than limit times the typical one, along with the predictions. The first
// washout rows are skipped, as the reservoir is still filling up. The typical
// error is taken from the median, so the odd rows themselves barely shift it.
func (m *Model) Surprises(inputs, targets [][]float64, limit float64) ([]Surprise, [][]float64, error) {
	if len(inputs) != len(targets) || len(inputs) <= m.Net.Washout {
		return nil, nil, errors.New("not enough rows to look for surprises")
	}
	if err := checkRows("target", targets, m.Net.Outputs); err != nil {
		return nil, nil, err
	}
	out, err := m.Run(inputs)
	if err != nil {
		return nil, nil, err
	}
	size := make([]float64, len(out))
	for i, y := range out {
		s := 0.0
		for j, v := range y {
			d := (v - targets[i][j]) / m.Out.Scale[j]
			s += d * d
		}
		size[i] = math.Sqrt(s / float64(m.Net.Outputs))
	}
	sorted := append([]float64(nil), size[m.Net.Washout:]...)
	sort.Float64s(sorted)
	// The median error of a bell curve is 0.6745 standard deviations. The floor
	// keeps rounding noise on a perfectly predictable series from counting.
	typical := math.Max(sorted[len(sorted)/2]/0.6745, 1e-4)
	var found []Surprise
	for i := m.Net.Washout; i < len(size); i++ {
		if q := size[i] / typical; q > limit {
			found = append(found, Surprise{i, q})
		}
	}
	return found, out, nil
}
