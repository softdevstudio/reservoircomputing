package reservoir_test

import (
	"math"
	"strings"
	"testing"

	. "github.com/softdevstudio/reservoircomputing/reservoir"
)

func verdict(t *testing.T, x, y [][]float64, in, out string) *Report {
	t.Helper()
	r, err := TrainAndCompare(Task{Inputs: x, Outputs: y, InputNames: []string{in}, OutputNames: []string{out}, Horizon: 1, Units: 40, Seed: 1})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestVerdicts(t *testing.T) {
	r := NewRNG(4)
	noise, walk, stuck, drive := make([][]float64, 600), make([][]float64, 600), make([][]float64, 600), make([][]float64, 600)
	level := 0.0
	for i := range noise {
		noise[i] = []float64{r.Uniform(1)}
		level += r.Uniform(1)
		walk[i] = []float64{level}
		drive[i] = []float64{r.Uniform(1)}
		stuck[i] = []float64{math.Sin(float64(i) / 5)}
		if i > 300 {
			stuck[i][0] = 0.5
		}
	}
	if v := verdict(t, noise, noise, "a", "a"); !strings.HasPrefix(v.Verdict, "Neither") {
		t.Errorf("noise: %q (%.3f, %.3f)", v.Verdict, v.Reservoir, v.Linear)
	}
	if v := verdict(t, stuck, stuck, "a", "a"); !strings.Contains(v.Verdict, "nothing to score") {
		t.Errorf("a stuck sensor: %q", v.Verdict)
	}
	// The walk isn't among the inputs, so its own last value is out of bounds.
	if v := verdict(t, drive, walk, "drive", "walk"); !math.IsNaN(v.Repeat) || strings.Contains(v.Verdict, "Repeating") {
		t.Errorf("a target that isn't an input: %q, repeat %g", v.Verdict, v.Repeat)
	}
}

func TestReadCSV(t *testing.T) {
	bom := "\ufeff"
	for name, tc := range map[string]struct{ in, col, err string }{
		"bom and quotes":    {bom + "\"a\",b\r\n1,2\r\n3,4\r\n", "a", ""},
		"unused blank name": {"a,b,,\n1,2,,\n", "b", ""},
		"blank at the end":  {"a\n1\n2\n\n\n", "a", ""},
		"blank inside":      {"a\n1\n\n2\n", "a", "line 3 is blank"},
		"line numbers":      {"a,b\n\"x\ny\",1\nz,oops\n", "b", "line 4"},
		"asked for twice":   {"a,a\n1,2\n", "a", "two columns"},
	} {
		tb, err := ReadCSV(strings.NewReader(tc.in))
		if err == nil {
			_, err = tb.Numbers([]string{tc.col})
		}
		if (tc.err == "") != (err == nil) || err != nil && !strings.Contains(err.Error(), tc.err) {
			t.Errorf("%s: %v, want %q", name, err, tc.err)
		}
	}
	tb, err := ReadCSV(strings.NewReader("2026-01-01,5\n2026-01-02,6\n"))
	if err != nil || tb.Note == "" {
		t.Error("a first line that looks like data should bring a note")
	}
}
