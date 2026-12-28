// Command experiments runs the tests behind the posts on reservoircomputing.com:
// sweeps over the settings, tasks a reservoir fails at, and scores on real data
// (see README.md in this folder). It prints median, lowest and highest over the
// seeds, separated by commas.
package main

import (
	"encoding/csv"
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"
	"sync"

	r "github.com/softdevstudio/reservoircomputing/reservoir"
	"github.com/softdevstudio/reservoircomputing/signals"
)

func must[T any](v T, e error) T {
	if e != nil {
		panic(e)
	}
	return v
}
func atoi(s string) int { return must(strconv.Atoi(s)) }

// par runs f for seeds 1..n on two cores and returns the values in order.
func par(n int, f func(seed uint64) float64) []float64 {
	out := make([]float64, n)
	var wg sync.WaitGroup
	sem := make(chan int, 2)
	for i := range out {
		wg.Add(1)
		sem <- 1
		go func() { defer wg.Done(); out[i] = f(uint64(i + 1)); <-sem }()
	}
	wg.Wait()
	return out
}
func show(name string, v []float64) {
	lo, hi := v[0], v[0]
	for _, x := range v {
		lo, hi = math.Min(lo, x), math.Max(hi, x)
	}
	fmt.Printf("%s,%.4f,%.4f,%.4f\n", name, r.Median(v), lo, hi)
}
func table(path string) *r.Table {
	f := must(os.Open(path))
	defer f.Close()
	return must(r.ReadCSV(f))
}

// score file inputs target horizon units seeds
func score(a []string) {
	t := table(a[0])
	in, tg := strings.Split(a[1], ","), []string{a[2]}
	x, y := must(t.Numbers(in)), must(t.Numbers(tg))
	var lin, rep float64
	var k int
	v := par(atoi(a[5]), func(s uint64) float64 {
		p := must(r.TrainAndCompare(r.Task{Inputs: x, Outputs: y, InputNames: in, OutputNames: tg, Horizon: atoi(a[3]), Units: atoi(a[4]), Seed: s}))
		if s == 1 {
			lin, rep, k = p.Linear, p.Repeat, p.LinearRows
		}
		return p.Reservoir
	})
	show("reservoir "+strings.Join(a[1:5], " "), v)
	fmt.Printf("linear(%d),%.4f\nrepeat,%.4f\n", k, lin, rep)
}

func narma(c r.Config, s uint64) float64 {
	u, y, _ := signals.NARMA10(4000, s)
	c.Seed = s
	m := must(r.Train(c, u[:3000], y[:3000]))
	return r.NRMSE(must(m.Run(u))[3000:], y[3000:])
}
func lorenz(c r.Config, s uint64) float64 {
	d := signals.Lorenz(7000, s)
	c.Seed, c.Squares, c.PassInput = s, true, false
	m := must(r.Train(c, d[:4999], d[1:5000]))
	m.InputNames = []string{"x", "y", "z"}
	m.OutputNames, m.Horizon = m.InputNames, 1
	f, _ := m.Forecast(d[:5000], 2000)
	return float64(r.ValidSteps(f, d[5000:], 0.4)) * signals.LorenzStep * signals.LorenzExponent
}
func memory(c r.Config, s uint64) float64 {
	c.Seed = s
	v, _, e := r.MemoryCapacity(c, 150, max(5000, 10*c.Units))
	if e != nil {
		return math.NaN()
	}
	return v
}

func sweep() {
	base := func(in, units int) r.Config { c := r.DefaultConfig(in, in, units); c.InputScale = 0.1; return c }
	run := func(kind string, v float64, set func(c *r.Config)) {
		if len(os.Args) > 2 && os.Args[2] != kind {
			return
		}
		mem := base(1, 100)
		mem.Ridge = 1e-9
		set(&mem)
		show(fmt.Sprintf("%s,memory,%g", kind, v), par(20, func(s uint64) float64 { return memory(mem, s) }))
		n := base(1, 200)
		set(&n)
		show(fmt.Sprintf("%s,narma,%g", kind, v), par(20, func(s uint64) float64 { return narma(n, s) }))
		l := base(3, 300)
		set(&l)
		show(fmt.Sprintf("%s,lorenz,%g", kind, v), par(20, func(s uint64) float64 { return lorenz(l, s) }))
	}
	for _, v := range []float64{0.1, 0.3, 0.5, 0.7, 0.9, 1, 1.1, 1.2, 1.3, 1.5, 1.7, 2} {
		run("radius", v, func(c *r.Config) { c.SpectralRadius = v })
	}
	for _, v := range []float64{25, 50, 100, 200, 400, 800} {
		run("size", v, func(c *r.Config) { c.Units, c.Density = int(v), math.Min(1, 10/v) })
	}
	for _, v := range []float64{0.01, 0.03, 0.1, 0.3, 0.5, 1, 2, 5} {
		run("input", v, func(c *r.Config) { c.InputScale = v })
	}
	for _, v := range []float64{0.1, 0.3, 0.5, 0.7, 1} {
		run("leak", v, func(c *r.Config) { c.LeakRate = v })
	}
}

// fails: the experiments for the post on where reservoirs fail.
func fails() {
	both := func(name string, train int, data func(s uint64) (x, y [][]float64)) {
		wash := min(100, train/10)
		var mu sync.Mutex
		var lin []float64
		v := par(20, func(s uint64) float64 {
			x, y := data(s)
			c := r.DefaultConfig(1, 1, 200)
			c.Seed, c.Washout = s, wash
			m := must(r.ChooseReservoir(c, x[:train], y[:train]))
			l := must(r.ChooseLinear(x[:train], y[:train]))
			e := r.NRMSE(l.Run(x)[train+100:], y[train+100:])
			mu.Lock()
			lin = append(lin, e)
			mu.Unlock()
			return r.NRMSE(must(m.Run(x))[train+100:], y[train+100:])
		})
		show(name+" reservoir", v)
		show(name+" linear", lin)
	}
	col := func(v []float64) [][]float64 {
		o := make([][]float64, len(v))
		for i := range v {
			o[i] = []float64{v[i]}
		}
		return o
	}
	both("dice", 3000, func(s uint64) (x, y [][]float64) {
		g := r.NewRNG(s)
		v := make([]float64, 4001)
		for i := range v {
			v[i] = g.Uniform(1)
		}
		return col(v[:4000]), col(v[1:])
	})
	for _, d := range []int{10, 20, 40, 80} {
		both(fmt.Sprintf("recall %d back", d), 3000, func(s uint64) (x, y [][]float64) {
			g := r.NewRNG(s)
			v := make([]float64, 4000+d)
			for i := range v {
				v[i] = g.Uniform(1)
			}
			return col(v[d:]), col(v[:4000])
		})
	}
	// Mackey-Glass, 10 ahead, with a level that jumps after training.
	for _, up := range []float64{0, 0.05, 0.1, 0.2, 0.5} {
		both(fmt.Sprintf("shift %g", up), 3000, func(s uint64) (x, y [][]float64) {
			d := signals.MackeyGlass(4010, s)
			v := make([]float64, len(d))
			for i := range d {
				v[i] = d[i][0]
				if i >= 3010 {
					v[i] += up
				}
			}
			return col(v[:4000]), col(v[10:])
		})
	}
	for _, n := range []int{150, 200, 300, 500, 1000, 3000} {
		both(fmt.Sprintf("mackey20 rows %d", n), n, func(s uint64) (x, y [][]float64) {
			d := signals.MackeyGlass(n+1120, s)
			return d[:n+1100], d[20:]
		})
	}
}

// ecg file fit horizon units seeds: errors per row for the first seed go to a file
func ecg(a []string) {
	x := must(table(a[0]).Numbers([]string{"mv"}))
	fit, h := atoi(a[1]), atoi(a[2])
	in, out := x[:len(x)-h], x[h:]
	l := must(r.ChooseLinear(in[:fit-h], out[:fit-h]))
	lo := l.Run(in)
	res := make([][][]float64, atoi(a[4]))
	par(len(res), func(s uint64) float64 {
		c := r.DefaultConfig(1, 1, atoi(a[3]))
		c.Seed = s
		m := must(r.ChooseReservoir(c, in[:fit-h], out[:fit-h]))
		res[s-1] = must(m.Run(in))
		fmt.Fprintln(os.Stderr, s, m.Net.SpectralRadius, m.Net.LeakRate, m.Net.InputScale)
		return 0
	})
	w := csv.NewWriter(os.Stdout)
	for i := range in {
		row := []string{fmt.Sprint(i + h), fmt.Sprintf("%.4f", out[i][0]), fmt.Sprintf("%.4f", lo[i][0])}
		for _, o := range res {
			row = append(row, fmt.Sprintf("%.4f", o[i][0]))
		}
		w.Write(row)
	}
	w.Flush()
}

func main() {
	need := map[string]int{"sweep": 2, "fails": 2, "score": 8, "ecg": 7}
	if len(os.Args) < 2 || need[os.Args[1]] == 0 || len(os.Args) < need[os.Args[1]] {
		fmt.Fprintln(os.Stderr, "usage: experiments sweep | fails | score ... | ecg ... (see README.md)")
		os.Exit(2)
	}
	switch os.Args[1] {
	case "score":
		score(os.Args[2:])
	case "sweep":
		sweep()
	case "fails":
		fails()
	case "ecg":
		ecg(os.Args[2:])
	}
}
