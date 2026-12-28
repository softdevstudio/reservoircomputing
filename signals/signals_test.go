package signals

import (
	"math"
	"testing"
)

func TestLorenzStaysOnTheAttractor(t *testing.T) {
	d := Lorenz(5000, 1)
	mz := 0.0
	for _, r := range d {
		if math.Abs(r[0]) > 25 || math.Abs(r[1]) > 35 || r[2] < 0 || r[2] > 55 {
			t.Fatalf("off the attractor: %v", r)
		}
		mz += r[2] / 5000
	}
	if math.Abs(mz-23.5) > 1 {
		t.Errorf("average z %.2f, expected about 23.5", mz)
	}
}

func TestMackeyGlassRange(t *testing.T) {
	d := MackeyGlass(5000, 1)
	lo, hi := 9.0, 0.0
	for _, r := range d {
		lo, hi = math.Min(lo, r[0]), math.Max(hi, r[0])
	}
	if lo < 0.2 || lo > 0.6 || hi < 1.2 || hi > 1.45 {
		t.Errorf("range %.2f to %.2f, expected about 0.4 to 1.3", lo, hi)
	}
}

func TestNARMA10(t *testing.T) {
	redrawn := 0
	for s := uint64(0); s < 40; s++ {
		u, y, n := NARMA10(3000, s)
		redrawn += n
		if len(u) != 3000 || len(y) != 3000 {
			t.Fatal("wrong length")
		}
		// The rule itself: y(t+1) from the last ten outputs and inputs.
		for t0 := 20; t0 < 60; t0++ {
			sum := 0.0
			for i := 1; i <= 10; i++ {
				sum += y[t0-i][0]
			}
			w := 0.3*y[t0-1][0] + 0.05*y[t0-1][0]*sum + 1.5*u[t0-9][0]*u[t0][0] + 0.1
			if math.Abs(w-y[t0][0]) > 1e-12 {
				t.Fatalf("seed %d row %d: %g, rule gives %g", s, t0, y[t0][0], w)
			}
		}
	}
	t.Logf("%d redraws in 40 seeds", redrawn)
}
