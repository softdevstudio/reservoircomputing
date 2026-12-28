// Command results runs the recorded benchmarks and prints them as a table
// or, with -json, as data. -from file.json prints the table of an earlier run. Every number on the site comes from its output.
package main

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/softdevstudio/reservoircomputing/reservoir"
	"github.com/softdevstudio/reservoircomputing/signals"
	"github.com/softdevstudio/reservoircomputing/tank"
)

const seeds = 20

type row struct {
	Task      string  `json:"task"`
	Unit      string  `json:"unit"`
	Model     string  `json:"model"`
	Median    float64 `json:"median"`
	Lowest    float64 `json:"lowest"`
	Highest   float64 `json:"highest"`
	HigherWin bool    `json:"higherIsBetter"`
}

var rows []row

func add(task, unit, model string, higher bool, v []float64) {
	r := row{task, unit, model, reservoir.Median(v), v[0], v[0], higher}
	for _, x := range v {
		r.Lowest, r.Highest = min(r.Lowest, x), max(r.Highest, x)
	}
	rows = append(rows, r)
	fmt.Fprintf(os.Stderr, "%-34s %-24s %8.4g  (%.4g to %.4g) %s\n", task, model, r.Median, r.Lowest, r.Highest, unit)
}

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

// ahead scores one-shot prediction on rows after the training part.
func ahead(task string, units int, data func(seed uint64) (x, y [][]float64), train int) {
	var res, lin []float64
	for s := uint64(1); s <= seeds; s++ {
		x, y := data(s)
		c := reservoir.DefaultConfig(1, 1, units)
		c.Seed = s
		m := must(reservoir.ChooseReservoir(c, x[:train], y[:train]))
		l := must(reservoir.ChooseLinear(x[:train], y[:train]))
		res = append(res, reservoir.NRMSE(must(m.Run(x))[train:], y[train:]))
		lin = append(lin, reservoir.NRMSE(l.Run(x)[train:], y[train:]))
	}
	add(task, "error", fmt.Sprintf("reservoir, %d units", units), false, res)
	add(task, "error", "linear model", false, lin)
}

type results struct {
	Seeds   int   `json:"seeds"`
	Redraws int   `json:"narmaRedraws"`
	Rows    []row `json:"rows"`
}

func main() {
	if len(os.Args) > 2 && os.Args[1] == "-from" {
		var r results
		if err := json.Unmarshal(must(os.ReadFile(os.Args[2])), &r); err != nil {
			panic(err)
		}
		table(r)
		return
	}
	mg := func(h int) func(uint64) ([][]float64, [][]float64) {
		return func(s uint64) ([][]float64, [][]float64) {
			d := signals.MackeyGlass(3000+h, s)
			return d[:3000], d[h:]
		}
	}
	ahead("Mackey-Glass, 1 step ahead", 300, mg(1), 2000)
	ahead("Mackey-Glass, 20 steps ahead", 300, mg(20), 1980)
	redraws := 0
	ahead("NARMA10", 300, func(s uint64) ([][]float64, [][]float64) {
		u, y, n := signals.NARMA10(3000, s)
		redraws += n
		return u, y
	}, 2000)

	const toTimes = signals.LorenzStep * signals.LorenzExponent
	for _, units := range []int{100, 300} {
		var res, lin []float64
		for s := uint64(1); s <= seeds; s++ {
			d := signals.Lorenz(7000, s)
			c := reservoir.DefaultConfig(3, 3, units)
			c.InputScale, c.Squares, c.PassInput, c.Seed = 0.1, true, false, s
			m := must(reservoir.Train(c, d[:4999], d[1:5000]))
			m.OutputNames, m.Horizon = m.InputNames, 1
			f, _ := m.Forecast(d[:5000], 2000)
			res = append(res, float64(reservoir.ValidSteps(f, d[5000:], 0.4))*toTimes)
			l := must(reservoir.ChooseLinear(d[:4999], d[1:5000]))
			f, _ = l.Forecast(d[:5000], 2000)
			lin = append(lin, float64(reservoir.ValidSteps(f, d[5000:], 0.4))*toTimes)
		}
		add("Lorenz, running alone", "Lyapunov times", fmt.Sprintf("reservoir, %d units", units), true, res)
		if units == 300 {
			add("Lorenz, running alone", "Lyapunov times", "linear model", true, lin)
		}
	}

	for _, sr := range []float64{0.3, 0.9, 1.5} {
		var v []float64
		for s := uint64(1); s <= seeds; s++ {
			c := reservoir.DefaultConfig(1, 1, 100)
			c.SpectralRadius, c.InputScale, c.Ridge, c.Seed = sr, 0.1, 1e-9, s
			mc, _, err := reservoir.MemoryCapacity(c, 150, 5000)
			if err != nil {
				panic(err)
			}
			v = append(v, mc)
		}
		add(fmt.Sprintf("Memory, spectral radius %.1f", sr), "steps", "reservoir, 100 units", true, v)
	}

	a, b := tank.Rhythm{300, 600, 300}, tank.Rhythm{600, 300, 300}
	var w, last, gaps []float64
	for s := uint64(1); s <= seeds; s++ {
		l := must(tank.Learn([]tank.Rhythm{a}, []tank.Rhythm{b}, s))
		w, last, gaps = append(w, 100*l.Accuracy), append(last, 100*l.LastGap), append(gaps, 100*l.GapList)
	}
	add("Bucket, two rhythms", "% right", "water, 12 probes", true, w)
	add("Bucket, two rhythms", "% right", "linear, last gap only", true, last)
	add("Bucket, two rhythms", "% right", "linear, given every gap", true, gaps)

	out := results{seeds, redraws, rows}
	if len(os.Args) > 1 && os.Args[1] == "-json" {
		e := json.NewEncoder(os.Stdout)
		e.SetIndent("", " ")
		e.Encode(out)
		return
	}
	table(out)
}

func table(r results) {
	fmt.Printf("# Recorded results\n\nMedian of %d seeds, with the lowest and highest. Each seed draws a new reservoir\nand a new stretch of data. Error 0 is perfect and 1 is no better than guessing the\naverage. The Mackey-Glass and NARMA10 rows search for settings on the training\nrows, for both models. For Lorenz only the linear model's settings are searched and\nthe reservoir's are fixed beforehand. Memory has no linear row: a plain list of the\nlast k values recalls exactly k. NARMA10 inputs redrawn because the system ran away: %d.\n\n", r.Seeds, r.Redraws)
	fmt.Println("| Task | Model | Median | Lowest | Highest | Unit |\n|---|---|---|---|---|---|")
	for _, r := range r.Rows {
		fmt.Printf("| %s | %s | %.3g | %.3g | %.3g | %s |\n", r.Task, r.Model, r.Median, r.Lowest, r.Highest, r.Unit)
	}
}
