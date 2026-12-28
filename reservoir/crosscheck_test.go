package reservoir_test

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"testing"

	. "github.com/softdevstudio/reservoircomputing/reservoir"
)

// The fixture holds a model, its inputs, and the states and predictions that
// ReservoirPy produced from the same weights (test/crosscheck/crosscheck.py).
func TestAgreesWithReservoirPy(t *testing.T) {
	data, err := os.ReadFile("testdata/reservoirpy.json")
	if err != nil {
		t.Fatal(err)
	}
	var f struct {
		Model               json.RawMessage
		Inputs              [][]float64
		Rows                []int
		States, Predictions [][]float64
	}
	if err := json.Unmarshal(data, &f); err != nil {
		t.Fatal(err)
	}
	m, err := Load(bytes.NewReader(f.Model))
	if err != nil {
		t.Fatal(err)
	}
	r, k := m.NewRunner(), 0
	for i, u := range f.Inputs {
		y := r.Step(u)
		if k == len(f.Rows) || f.Rows[k] != i {
			continue
		}
		for j, s := range r.State() {
			if math.Abs(s-f.States[k][j]) > 1e-9 {
				t.Fatalf("row %d, unit %d: state %g, ReservoirPy has %g", i, j, s, f.States[k][j])
			}
		}
		for j, v := range y {
			if i >= 100 && math.Abs(v-f.Predictions[k][j]) > 1e-6 {
				t.Errorf("row %d: predicted %g, ReservoirPy %g", i, v, f.Predictions[k][j])
			}
		}
		k++
	}
	if k != len(f.Rows) {
		t.Fatalf("compared %d rows of %d", k, len(f.Rows))
	}
}
