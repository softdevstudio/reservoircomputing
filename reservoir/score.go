package reservoir

import (
	"errors"
	"math"
)

// NRMSE is the root mean squared error divided by the standard deviation of the
// truth, averaged over the columns that vary. 0 is perfect; 1 is no better than
// always guessing the average.
func NRMSE(got, want [][]float64) float64 {
	if len(want) == 0 || len(got) != len(want) {
		return math.NaN()
	}
	sum, cols := 0.0, 0
	for j := range want[0] {
		mean := 0.0
		for _, r := range want {
			mean += r[j]
		}
		mean /= float64(len(want))
		se, sv := 0.0, 0.0
		for i, r := range want {
			d, v := got[i][j]-r[j], r[j]-mean
			se += float64(d * d)
			sv += float64(v * v)
		}
		if sv > 1e-24*(1+mean*mean)*float64(len(want)) {
			sum += math.Sqrt(se / sv)
			cols++
		}
	}
	if cols == 0 {
		return math.NaN()
	}
	return sum / float64(cols)
}

// ValidSteps counts the steps a free-running forecast stays close to the truth:
// until the distance, divided by the typical size of the truth around its
// average, first goes over the threshold.
func ValidSteps(got, want [][]float64, threshold float64) int {
	if len(want) == 0 {
		return 0
	}
	size := 0.0
	for j := range want[0] {
		mean := 0.0
		for _, r := range want {
			mean += r[j]
		}
		mean /= float64(len(want))
		for _, r := range want {
			size += (r[j] - mean) * (r[j] - mean)
		}
	}
	size = math.Sqrt(size / float64(len(want)))
	for i := range want {
		if i >= len(got) {
			return i
		}
		d := 0.0
		for j, v := range want[i] {
			d += (got[i][j] - v) * (got[i][j] - v)
		}
		if !(math.Sqrt(d) <= threshold*size) {
			return i
		}
	}
	return len(want)
}

// MemoryCapacity measures how much of its past input a reservoir still holds.
// It feeds in random numbers, trains one readout per delay to recall the input
// from that many steps ago, and adds up the squared correlations on rows it was
// not trained on. Theory caps the sum at the number of units.
func MemoryCapacity(c Config, maxDelay, rows int) (float64, []float64, error) {
	c.Inputs, c.Outputs = 1, maxDelay
	c.PassInput, c.Squares = false, false
	if maxDelay < 1 || rows < 10*c.Units {
		return 0, nil, errors.New("memory capacity needs at least one delay and ten rows per unit")
	}
	net, err := NewNetwork(c)
	if err != nil {
		return 0, nil, err
	}
	r := NewRNG(c.Seed + 7919)
	x, tmp := make([]float64, c.Units), make([]float64, c.Units)
	past, u, y := make([]float64, maxDelay), make([]float64, 1), make([]float64, maxDelay)
	acc := NewRidge(c.Units, maxDelay)
	step := func() {
		u[0] = r.Uniform(1)
		net.Step(x, u, tmp)
		copy(past[1:], past)
		past[0] = u[0] // delay 0 is the current input
	}
	for t := 0; t < maxDelay+200; t++ {
		step()
	}
	for t := 0; t < rows; t++ {
		step()
		acc.Add(x, past)
	}
	ro, err := acc.Solve(c.Ridge)
	if err != nil {
		return 0, nil, err
	}
	sy, sp, syy, spp, syp := make([]float64, maxDelay), make([]float64, maxDelay), make([]float64, maxDelay), make([]float64, maxDelay), make([]float64, maxDelay)
	for t := 0; t < rows; t++ {
		step()
		ro.Apply(x, y)
		for d, p := range y {
			w := past[d]
			sy[d] += w
			sp[d] += p
			syy[d] += w * w
			spp[d] += p * p
			syp[d] += w * p
		}
	}
	n, total := float64(rows), 0.0
	curve := make([]float64, maxDelay)
	for d := range curve {
		cov, vy, vp := syp[d]/n-sy[d]/n*sp[d]/n, syy[d]/n-sy[d]/n*sy[d]/n, spp[d]/n-sp[d]/n*sp[d]/n
		// Below about 10/n a correlation can't be told from chance.
		if q := cov * cov / (vy * vp); q > 10/n {
			curve[d] = q
			total += q
		}
	}
	return total, curve, nil
}

// Median returns the middle value, or the average of the middle two.
func Median[T int | float64](v []T) float64 {
	s := append([]T(nil), v...)
	for i := range s { // insertion sort: the lists are short
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
	return (float64(s[(len(s)-1)/2]) + float64(s[len(s)/2])) / 2
}
