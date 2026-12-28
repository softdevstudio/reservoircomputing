package reservoir_test

import (
	"math"
	"testing"

	. "github.com/softdevstudio/reservoircomputing/reservoir"
)

func TestSurprisesFindsThePlantedFault(t *testing.T) {
	r := NewRNG(1)
	d := make([][]float64, 1001)
	for i := range d {
		x := float64(i)
		d[i] = []float64{math.Sin(x/6) + 0.5*math.Sin(x/2.5) + r.Uniform(0.03)}
	}
	c := DefaultConfig(1, 1, 100)
	m, err := Train(c, d[:1000], d[1:])
	if err != nil {
		t.Fatal(err)
	}
	clean, _, err := m.Surprises(d[:1000], d[1:], 6)
	if err != nil || len(clean) != 0 {
		t.Errorf("a clean series gave %v (%v)", clean, err)
	}
	d[700][0] += 1 // inside the normal range, but out of place
	if m, err = Train(c, d[:1000], d[1:]); err != nil {
		t.Fatal(err)
	}
	got, _, _ := m.Surprises(d[:1000], d[1:], 6)
	if len(got) == 0 || got[0].Row != 699 {
		t.Errorf("the fault at row 699 was missed or something came before it: %v", got)
	}
	for _, s := range got {
		if s.Row > 720 {
			t.Errorf("false alarm at row %d", s.Row)
		}
	}
}
