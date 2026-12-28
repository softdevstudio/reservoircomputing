// Package signals makes the standard test series used in reservoir computing.
package signals

import (
	"math"

	"github.com/softdevstudio/reservoircomputing/reservoir"
)

// LorenzStep is the time between Lorenz rows, and LorenzExponent the rate at
// which nearby paths drift apart. One Lyapunov time, 1/LorenzExponent, is the
// time in which a small error grows by a factor of e.
const (
	LorenzStep     = 0.02
	LorenzExponent = 0.906
)

// Lorenz returns n rows (x, y, z) of the Lorenz system on its attractor.
func Lorenz(n int, seed uint64) [][]float64 {
	r := reservoir.NewRNG(seed)
	v := [3]float64{1 + r.Uniform(1), 1 + r.Uniform(1), 25 + r.Uniform(1)}
	f := func(v [3]float64) [3]float64 {
		return [3]float64{
			float64(10 * (v[1] - v[0])),
			float64(v[0]*(28-v[2])) - v[1],
			float64(v[0]*v[1]) - float64(8.0/3*v[2]),
		}
	}
	add := func(a, b [3]float64, h float64) [3]float64 {
		for i := range a {
			a[i] += float64(b[i] * h)
		}
		return a
	}
	const h, settle = LorenzStep, 1000
	out := make([][]float64, 0, n)
	for t := 0; t < settle+n; t++ {
		k1 := f(v)
		k2 := f(add(v, k1, h/2))
		k3 := f(add(v, k2, h/2))
		k4 := f(add(v, k3, h))
		for i := range v {
			v[i] += float64(h / 6 * (k1[i] + float64(2*k2[i]) + float64(2*k3[i]) + k4[i]))
		}
		if t >= settle {
			out = append(out, []float64{v[0], v[1], v[2]})
		}
	}
	return out
}

// MackeyGlass returns n rows of the Mackey-Glass series with delay 17, one row
// per time unit.
func MackeyGlass(n int, seed uint64) [][]float64 {
	const sub, tau, settle = 10, 17, 1000
	const h = 1.0 / sub
	r := reservoir.NewRNG(seed)
	hist := make([]float64, tau*sub+1) // ring: hist[i%len] is step i
	for i := range hist {
		hist[i] = 1.2 + r.Uniform(0.2)
	}
	x := hist[len(hist)-1]
	f := func(x, d float64) float64 {
		p := d * d
		p4 := p * p
		return 0.2*d/(1+float64(p4*p4)*p) - float64(0.1*x)
	}
	out := make([][]float64, 0, n)
	at := len(hist) - 1
	for t := 0; t < (settle+n)*sub; t++ {
		d0, d1 := hist[(at+1)%len(hist)], hist[(at+2)%len(hist)]
		dm := (d0 + d1) / 2
		k1 := f(x, d0)
		k2 := f(x+float64(h/2*k1), dm)
		k3 := f(x+float64(h/2*k2), dm)
		k4 := f(x+float64(h*k3), d1)
		x += float64(h / 6 * (k1 + float64(2*k2) + float64(2*k3) + k4))
		at++
		hist[at%len(hist)] = x
		if t >= settle*sub && (t+1)%sub == 0 {
			out = append(out, []float64{x})
		}
	}
	return out
}

// NARMA10 returns n inputs and the outputs of the tenth-order NARMA system. The
// system runs away for some inputs; those are redrawn with the next seed and
// redraws says how often that happened.
func NARMA10(n int, seed uint64) (u, y [][]float64, redraws int) {
	for ; ; redraws++ {
		r := reservoir.NewRNG(seed + uint64(redraws)*1000003)
		const settle = 200
		in, out := make([]float64, n+settle), make([]float64, n+settle)
		ok := true
		for t := range in {
			in[t] = 0.25 + r.Uniform(0.25)
			if t < 10 {
				continue
			}
			sum := 0.0
			for i := 1; i <= 10; i++ {
				sum += out[t-i]
			}
			out[t] = float64(0.3*out[t-1]) + float64(0.05*out[t-1]*sum) + float64(1.5*in[t-10]*in[t-1]) + 0.1
			if !(math.Abs(out[t]) < 5) {
				ok = false
				break
			}
		}
		if !ok {
			continue
		}
		for t := settle; t < n+settle; t++ {
			// Row t pairs the newest input with the output it leads to.
			u = append(u, []float64{in[t-1]})
			y = append(y, []float64{out[t]})
		}
		return u, y, redraws
	}
}
