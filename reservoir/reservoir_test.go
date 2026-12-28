package reservoir_test

import (
	"bytes"
	"errors"
	"math"
	"strings"
	"testing"

	. "github.com/softdevstudio/reservoircomputing/reservoir"
	"github.com/softdevstudio/reservoircomputing/signals"
)

func near(a, b, tol float64) bool { return math.Abs(a-b) <= tol }

func dense(rows [][]float64) *Sparse {
	s := &Sparse{RowStart: []int{0}}
	for _, r := range rows {
		for j, v := range r {
			if v != 0 {
				s.Columns = append(s.Columns, j)
				s.Values = append(s.Values, v)
			}
		}
		s.RowStart = append(s.RowStart, len(s.Values))
	}
	return s
}

func TestGeneratorIsPinned(t *testing.T) {
	// Published xoshiro256** and splitmix64 definitions, seed 0.
	r := NewRNG(0)
	want := []uint64{11091344671253066420, 13793997310169335082, 1900383378846508768}
	for i, w := range want {
		if g := r.Uint64(); g != w {
			t.Errorf("draw %d = %d, want %d", i, g, w)
		}
	}
}

func TestSpectralRadius(t *testing.T) {
	c, s := 0.8*math.Cos(1), 0.8*math.Sin(1)
	for name, tc := range map[string]struct {
		m    [][]float64
		want float64
	}{
		"diagonal":        {[][]float64{{0.5, 0}, {0, -1.5}}, 1.5},
		"rotation":        {[][]float64{{c, -s}, {s, c}}, 0.8},
		"skewed rotation": {[][]float64{{0, 20}, {-0.05, 0}}, 1},
		"cycle":           {[][]float64{{0, 2, 0}, {0, 0, 4}, {1, 0, 0}}, 2},
		"with a zero row": {[][]float64{{0.7, 5}, {0, 0}}, 0.7},
	} {
		got, err := dense(tc.m).SpectralRadius()
		if err != nil || math.Abs(got/tc.want-1) > 0.005 {
			t.Errorf("%s: got %g (%v), want %g", name, got, err, tc.want)
		}
	}
	if _, err := dense([][]float64{{0, 1}, {0, 0}}).SpectralRadius(); !errors.Is(err, ErrNoCycles) {
		t.Errorf("a network without loops should be refused, got %v", err)
	}
}

func TestSameSeedSameNetwork(t *testing.T) {
	c := DefaultConfig(2, 1, 60)
	a, err := NewNetwork(c)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := NewNetwork(c)
	for i := range a.W.Values {
		if a.W.Values[i] != b.W.Values[i] {
			t.Fatal("same seed, different weights")
		}
	}
	// Pinned values: these must never change, or saved seeds lose their meaning.
	got := []float64{a.Win[0], a.B[0], a.W.Values[0], a.W.Values[len(a.W.Values)-1]}
	for i, w := range golden {
		if !near(got[i], w, 1e-12) {
			t.Errorf("golden value %d = %.17g, want %.17g", i, got[i], w)
		}
	}
	c.Seed = 2
	d, _ := NewNetwork(c)
	if d.Win[0] == a.Win[0] {
		t.Error("another seed gave the same weights")
	}
}

// Two copies of one reservoir get the same input from different starts.
func twinDistance(t *testing.T, radius float64) float64 {
	c := DefaultConfig(1, 1, 100)
	c.SpectralRadius, c.InputScale = radius, 0.05
	n, err := NewNetwork(c)
	if err != nil {
		t.Fatal(err)
	}
	r := NewRNG(5)
	x, y, tmp := make([]float64, 100), make([]float64, 100), make([]float64, 100)
	for i := range y {
		y[i] = r.Uniform(1)
	}
	for s := 0; s < 2000; s++ {
		u := []float64{r.Uniform(1)}
		n.Step(x, u, tmp)
		n.Step(y, u, tmp)
	}
	d := 0.0
	for i := range x {
		d += (x[i] - y[i]) * (x[i] - y[i])
	}
	return math.Sqrt(d)
}

func TestForgetsItsStartOnlyWhenStable(t *testing.T) {
	if d := twinDistance(t, 0.9); d > 1e-9 {
		t.Errorf("radius 0.9: copies should meet, distance %g", d)
	}
	if d := twinDistance(t, 3); d < 0.1 {
		t.Errorf("radius 3: copies should stay apart, distance %g", d)
	}
}

func TestRidgeByHand(t *testing.T) {
	// Points (0,1) (1,3) (2,5): slope 2, intercept 1. Centred sum of squares is
	// 2 and centred product is 4, so with penalty 2 the slope is 4/(2+2) = 1 and
	// the intercept 3 - 1*1 = 2.
	r := NewRidge(1, 1)
	for i := 0.0; i < 3; i++ {
		r.Add([]float64{i}, []float64{1 + 2*i})
	}
	for _, tc := range []struct{ lambda, slope, icpt float64 }{{0, 2, 1}, {2, 1, 2}} {
		ro, err := r.Solve(tc.lambda)
		if err != nil {
			t.Fatal(err)
		}
		if !near(ro.Weights[0][0], tc.slope, 1e-12) || !near(ro.Intercept[0], tc.icpt, 1e-12) {
			t.Errorf("penalty %g: slope %g intercept %g", tc.lambda, ro.Weights[0][0], ro.Intercept[0])
		}
	}
	// Two identical features have no single solution without a penalty.
	r = NewRidge(2, 1)
	for i := 0.0; i < 5; i++ {
		r.Add([]float64{i, i}, []float64{i})
	}
	if _, err := r.Solve(0); err == nil {
		t.Error("singular equations were solved")
	}
	if ro, err := r.Solve(1e-6); err != nil || !near(ro.Weights[0][0], 0.5, 1e-5) {
		t.Errorf("a small penalty should share the weight: %v %v", ro, err)
	}
}

func lorenzModel(t *testing.T, units, rows int) (*Model, [][]float64) {
	d := signals.Lorenz(rows+501, 4)
	c := DefaultConfig(3, 3, units)
	c.InputScale, c.Squares, c.PassInput = 0.1, true, false
	m, err := Train(c, d[:rows], d[1:rows+1])
	if err != nil {
		t.Fatal(err)
	}
	m.OutputNames = m.InputNames
	m.Horizon = 1
	return m, d
}

func TestSavedModelGivesIdenticalAnswers(t *testing.T) {
	m, d := lorenzModel(t, 80, 1500)
	var buf bytes.Buffer
	if err := m.Save(&buf); err != nil {
		t.Fatal(err)
	}
	l, err := Load(&buf)
	if err != nil {
		t.Fatal(err)
	}
	a, _ := m.Run(d[1500:])
	b, _ := l.Run(d[1500:])
	fa, ea := m.Forecast(d[:1500], 400)
	fb, eb := l.Forecast(d[:1500], 400)
	if ea != nil || eb != nil {
		t.Fatal(ea, eb)
	}
	for i := range a {
		for j := range a[i] {
			if a[i][j] != b[i][j] {
				t.Fatalf("run row %d differs", i)
			}
		}
	}
	for i := range fa {
		for j := range fa[i] {
			if fa[i][j] != fb[i][j] {
				t.Fatalf("forecast row %d differs", i)
			}
		}
	}
}

func TestDamagedModelFiles(t *testing.T) {
	m, _ := lorenzModel(t, 20, 300)
	var buf bytes.Buffer
	if err := m.Save(&buf); err != nil {
		t.Fatal(err)
	}
	good := buf.String()
	for name, bad := range map[string]string{
		"empty":            "",
		"not json":         "hello",
		"cut short":        good[:len(good)/2],
		"other format":     strings.Replace(good, "reservoir-model/1", "reservoir-model/9", 1),
		"wrong size":       strings.Replace(good, `"units":20`, `"units":21`, 1),
		"huge size":        strings.Replace(good, `"units":20`, `"units":2000000000`, 1),
		"bad index":        strings.Replace(good, `"columns":[`, `"columns":[999,`, 1),
		"negative index":   strings.Replace(good, `"columns":[`, `"columns":[-1,`, 1),
		"huge number":      strings.Replace(good, `"leakRate":1`, `"leakRate":1e999`, 1),
		"no readout":       strings.Replace(good, `"readout"`, `"nothing"`, 1),
		"backwards rows":   strings.Replace(good, `"rowStart":[0,`, `"rowStart":[0,99999,`, 1),
		"zero scale":       strings.Replace(good, `"scale":[`, `"scale":[0,`, 1),
		"a null weight":    strings.Replace(good, `"win":[`, `"win":[null,`, 1),
		"no horizon":       strings.Replace(good, `"horizon"`, `"horizonn"`, 1),
		"no squares":       strings.Replace(good, `"squares"`, `"square"`, 1),
		"trailing garbage": good + "x",
	} {
		if bad == good {
			t.Fatalf("%s: the test didn't change the file", name)
		}
		if _, err := Load(strings.NewReader(bad)); err == nil {
			t.Errorf("%s: loaded without an error", name)
		} else if len(err.Error()) < 10 {
			t.Errorf("%s: unhelpful error %q", name, err)
		}
	}
	// Right number of columns, but one points outside the network.
	i := strings.Index(good, `"columns":[`) + len(`"columns":[`)
	j := i + strings.IndexAny(good[i:], ",]")
	if _, err := Load(strings.NewReader(good[:i] + "20" + good[j:])); err == nil {
		t.Error("an index one past the end was loaded")
	}
}

func TestBadTrainingData(t *testing.T) {
	rows := func(n int, v float64) [][]float64 {
		out := make([][]float64, n)
		for i := range out {
			out[i] = []float64{v + float64(i%7)}
		}
		return out
	}
	c := DefaultConfig(1, 1, 20)
	good := rows(300, 0)
	nan := rows(300, 0)
	nan[150][0] = math.NaN()
	inf := rows(300, 0)
	inf[3][0] = math.Inf(1)
	ragged := rows(300, 0)
	ragged[9] = []float64{1, 2}
	for name, in := range map[string][][]float64{"nan": nan, "inf": inf, "ragged": ragged, "short": rows(50, 0), "none": nil} {
		if _, err := Train(c, in, good[:len(in)]); err == nil {
			t.Errorf("%s inputs were accepted", name)
		}
		if _, err := TrainLinear(100, 1, in, good[:len(in)]); err == nil {
			t.Errorf("linear: %s inputs were accepted", name)
		}
	}
	if _, err := Train(c, good, nan); err == nil {
		t.Error("nan targets were accepted")
	}
	flat := make([][]float64, 300)
	for i := range flat {
		flat[i] = []float64{7}
	}
	m, err := Train(c, flat, flat)
	if err != nil {
		t.Fatalf("a constant column should train: %v", err)
	}
	if out, _ := m.Run(flat); !near(out[299][0], 7, 1e-6) {
		t.Errorf("a constant column should come back as itself, got %v", out[299])
	}
	c.Washout = 0
	if _, err := Train(c, good, good); err != nil {
		t.Errorf("zero washout should work: %v", err)
	}
}

func TestBadSettings(t *testing.T) {
	for name, f := range map[string]func(*Config){
		"units 0": func(c *Config) { c.Units = 0 }, "units huge": func(c *Config) { c.Units = 1 << 40 },
		"leak 0": func(c *Config) { c.LeakRate = 0 }, "leak nan": func(c *Config) { c.LeakRate = math.NaN() },
		"radius": func(c *Config) { c.SpectralRadius = -1 }, "density": func(c *Config) { c.Density = 0 },
		"ridge": func(c *Config) { c.Ridge = math.Inf(1) }, "washout": func(c *Config) { c.Washout = -1 },
		"inputs": func(c *Config) { c.Inputs = 0 }, "seed": func(c *Config) { c.Seed = 1 << 60 },
	} {
		c := DefaultConfig(1, 1, 20)
		f(&c)
		if _, err := NewNetwork(c); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

func TestMemoryCapacityStaysUnderTheLimit(t *testing.T) {
	for _, units := range []int{10, 30} {
		c := DefaultConfig(1, 1, units)
		c.InputScale, c.Bias, c.Ridge = 0.01, 0, 1e-12
		mc, curve, err := MemoryCapacity(c, 3*units, 3000)
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("%d units remember %.1f", units, mc)
		if mc > float64(units)*1.001 {
			t.Errorf("%d units can't remember %.2f steps", units, mc)
		}
		if mc < float64(units)/3 || curve[0] < 0.99 {
			t.Errorf("%d units should do better than %.2f", units, mc)
		}
	}
}

func TestLorenzFreeRun(t *testing.T) {
	var got, lin []int
	for s := uint64(1); s <= 12; s++ {
		d := signals.Lorenz(6000, s)
		c := DefaultConfig(3, 3, 300)
		c.InputScale, c.Squares, c.PassInput, c.Seed = 0.1, true, false, s
		m, err := Train(c, d[:4999], d[1:5000])
		if err != nil {
			t.Fatal(err)
		}
		m.OutputNames, m.Horizon = m.InputNames, 1
		f, _ := m.Forecast(d[:5000], 1000)
		got = append(got, ValidSteps(f, d[5000:], 0.4))
		l, err := TrainLinear(10, 1e-6, d[:4999], d[1:5000])
		if err != nil {
			t.Fatal(err)
		}
		f, _ = l.Forecast(d[:5000], 1000)
		lin = append(lin, ValidSteps(f, d[5000:], 0.4))
		if testing.Short() {
			break
		}
	}
	toTimes := func(n float64) float64 { return n * signals.LorenzStep * signals.LorenzExponent }
	m := toTimes(Median(got))
	t.Logf("reservoir %v median %.2f Lyapunov times, linear %v median %.2f", got, m, lin, toTimes(Median(lin)))
	if m < 4 && !testing.Short() {
		t.Errorf("median %.2f Lyapunov times, want at least 4", m)
	}
}

func TestScores(t *testing.T) {
	want := [][]float64{{1}, {2}, {3}, {4}}
	if e := NRMSE(want, want); e != 0 {
		t.Errorf("perfect score = %g", e)
	}
	mean := [][]float64{{2.5}, {2.5}, {2.5}, {2.5}}
	if e := NRMSE(mean, want); !near(e, 1, 1e-12) {
		t.Errorf("guessing the average = %g, want 1", e)
	}
	if n := ValidSteps(want[:2], want, 0.1); n != 2 {
		t.Errorf("a short forecast is valid as far as it goes: %d", n)
	}
	if n := ValidSteps([][]float64{{1}, {math.NaN()}, {3}, {4}}, want, 0.4); n != 1 {
		t.Errorf("NaN ends a forecast: %d", n)
	}
}

func TestRunawayForecastStops(t *testing.T) {
	m, d := lorenzModel(t, 20, 300)
	for o := range m.Readout.Weights {
		for i := range m.Readout.Weights[o] {
			m.Readout.Weights[o][i] *= 1e6
		}
	}
	f, err := m.Forecast(d[:300], 500)
	if !errors.Is(err, ErrBlewUp) || len(f) > 400 {
		t.Errorf("got %d rows and %v", len(f), err)
	}
	m.Horizon = 3
	if _, err := m.Forecast(d[:300], 5); err == nil || errors.Is(err, ErrBlewUp) {
		t.Errorf("a model trained 3 ahead can't free-run: %v", err)
	}
}

func TestChoosingSettingsNeverSeesTheTestRows(t *testing.T) {
	d := signals.MackeyGlass(900, 1)
	c := DefaultConfig(1, 1, 50)
	m, err := ChooseReservoir(c, d[:799], d[1:800])
	if err != nil {
		t.Fatal(err)
	}
	out, _ := m.Run(d[:899])
	if e := NRMSE(out[800:], d[801:900]); e > 0.05 {
		t.Errorf("Mackey-Glass one step ahead: error %g", e)
	}
	l, err := ChooseLinear(d[:799], d[1:800])
	if err != nil {
		t.Fatal(err)
	}
	if e := NRMSE(l.Run(d[:899])[800:], d[801:900]); e > 0.1 {
		t.Errorf("linear model: error %g", e)
	}
}
