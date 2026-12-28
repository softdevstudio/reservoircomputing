// Package demo is what the browser pages call. It takes and returns plain data,
// so that all of it can be tested without a browser.
package demo

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"

	reservoircomputing "github.com/softdevstudio/reservoircomputing"
	"github.com/softdevstudio/reservoircomputing/reservoir"
	"github.com/softdevstudio/reservoircomputing/signals"
	"github.com/softdevstudio/reservoircomputing/tank"
)

// Session is the state of one page.
type Session struct {
	water    *tank.Tank
	listener *tank.Listener
	twin     *twin
	frame    []float32
}

// Call runs one named function on JSON arguments and returns its JSON answer.
// Whatever goes wrong comes back as an error, never as a crash.
func (s *Session) Call(name string, args []byte) (out []byte, err error) {
	defer func() {
		if r := recover(); r != nil {
			out, err = nil, fmt.Errorf("the engine hit a bug in %s: %v", name, r)
		}
	}()
	fn, ok := calls[name]
	if !ok {
		return nil, fmt.Errorf("no such function: %s", name)
	}
	v, err := fn(s, args)
	if err != nil {
		return nil, err
	}
	return json.Marshal(v)
}

func handle[A any](f func(*Session, A) (any, error)) func(*Session, []byte) (any, error) {
	return func(s *Session, data []byte) (any, error) {
		var a A
		if err := json.Unmarshal(data, &a); err != nil {
			return nil, fmt.Errorf("bad arguments: %w", err)
		}
		return f(s, a)
	}
}

type none struct{}

var calls = map[string]func(*Session, []byte) (any, error){
	"version": handle(func(*Session, none) (any, error) { return reservoircomputing.Version, nil }),
	"tankNew": handle((*Session).tankNew), "tankTick": handle((*Session).tankTick),
	"learn": handle((*Session).learn), "name": handle((*Session).name),
	"twinNew": handle((*Session).twinNew), "twinStep": handle((*Session).twinStep),
	"sweep": handle((*Session).sweep), "chaos": handle((*Session).chaos),
	"columns": handle((*Session).columns), "train": handle((*Session).train), "run": handle((*Session).run),
}

// ---- the bucket

type seedArg struct{ Seed uint64 }

func (s *Session) tankNew(a seedArg) (any, error) {
	s.water = tank.New(a.Seed)
	return map[string]any{"size": tank.Size, "probes": s.water.ProbeCells(), "stepMs": tank.StepMS,
		"dropX": tank.DropX, "dropY": tank.DropY, "maxGapMs": tank.MaxGapMS, "maxTaps": tank.MaxTaps}, nil
}

func (s *Session) tankTick(a struct{ Steps, Taps int }) (any, error) {
	if s.water == nil {
		return nil, errors.New("there is no tank yet")
	}
	for i := 0; i < min(a.Taps, 10); i++ {
		s.water.Tap(tank.DropX, tank.DropY)
	}
	for i := 0; i < min(a.Steps, 200); i++ {
		s.water.Step()
	}
	return nil, nil
}

// Frame returns the water surface, row by row.
func (s *Session) Frame() []float32 {
	if s.water == nil {
		return nil
	}
	h := s.water.Heights()
	if len(s.frame) != len(h) {
		s.frame = make([]float32, len(h))
	}
	for i, v := range h {
		s.frame[i] = float32(v)
	}
	return s.frame
}

func (s *Session) learn(a struct {
	A, B []tank.Rhythm
	Seed uint64
}) (any, error) {
	l, err := tank.Learn(a.A, a.B, a.Seed)
	if err != nil {
		return nil, err
	}
	s.listener = l
	return map[string]any{"accuracy": l.Accuracy, "lastGap": l.LastGap, "gapList": l.GapList,
		"trained": l.Trained, "tested": l.Tested}, nil
}

func (s *Session) name(a struct{ Gaps tank.Rhythm }) (any, error) {
	if s.listener == nil {
		return nil, errors.New("nothing has been learned yet")
	}
	return s.listener.Name(a.Gaps)
}

// ---- inside the reservoir

// twin is one reservoir running twice from different starting states on the same
// input.
type twin struct {
	net       *reservoir.Network
	x, y, tmp []float64
	rng       *reservoir.RNG
	t         int
	level     float64
}

type twinArg struct {
	Units  int
	Radius float64
	Seed   uint64
}

func insideConfig(units int, radius float64, seed uint64) reservoir.Config {
	c := reservoir.DefaultConfig(1, 1, units)
	c.Density = math.Min(1, 4/float64(units)+0.02) // few enough links to draw
	c.SpectralRadius, c.InputScale, c.Bias, c.Seed, c.Ridge = radius, 0.3, 0.1, seed, 1e-9
	return c
}

func newTwin(a twinArg) (*twin, error) {
	n, err := reservoir.NewNetwork(insideConfig(a.Units, a.Radius, a.Seed))
	if err != nil {
		return nil, err
	}
	w := &twin{net: n, x: make([]float64, a.Units), y: make([]float64, a.Units), tmp: make([]float64, a.Units), rng: reservoir.NewRNG(a.Seed + 99)}
	w.scatter()
	return w, nil
}

func (w *twin) scatter() {
	for i := range w.x {
		w.x[i], w.y[i] = w.rng.Uniform(1), w.rng.Uniform(1)
	}
}

func (w *twin) step() {
	// The input is a slow wave with a new random height every ten steps.
	if w.t%10 == 0 {
		w.level = w.rng.Uniform(1)
	}
	u := []float64{0.5*math.Sin(float64(w.t)/9) + 0.5*w.level}
	w.t++
	w.net.Step(w.x, u, w.tmp)
	w.net.Step(w.y, u, w.tmp)
}

func (w *twin) distance() float64 {
	d := 0.0
	for i := range w.x {
		d += (w.x[i] - w.y[i]) * (w.x[i] - w.y[i])
	}
	return math.Sqrt(d / float64(len(w.x)))
}

// growth follows a tiny difference between two copies and returns its average
// growth rate per step. It uses up the twin.
func (w *twin) growth() float64 {
	const tiny, steps = 1e-7, 3000
	sum, r := 0.0, reservoir.NewRNG(3)
	for i := range w.x {
		w.y[i] = w.x[i] + r.Uniform(tiny)
	}
	from := w.distance()
	for t := 0; t < steps; t++ {
		w.step()
		d := w.distance()
		if d < 1e-300 {
			return -1 // gone completely
		}
		sum += math.Log(d / from)
		for i := range w.x {
			w.y[i] = w.x[i] + (w.y[i]-w.x[i])*tiny/d
		}
		from = w.distance()
		if from == 0 {
			return -1
		}
	}
	return sum / steps
}

func (s *Session) twinNew(a twinArg) (any, error) {
	if a.Units > 200 {
		return nil, errors.New("too many units to draw")
	}
	w, err := newTwin(a)
	if err != nil {
		return nil, err
	}
	s.twin = w
	var links [][3]float64
	for i := 0; i < a.Units; i++ {
		for k := w.net.W.RowStart[i]; k < w.net.W.RowStart[i+1]; k++ {
			links = append(links, [3]float64{float64(w.net.W.Columns[k]), float64(i), w.net.W.Values[k]})
		}
	}
	return map[string]any{"links": links}, nil
}

func (s *Session) twinStep(a struct {
	Steps   int
	Scatter bool
}) (any, error) {
	if s.twin == nil {
		return nil, errors.New("there is no reservoir yet")
	}
	if a.Scatter {
		s.twin.scatter()
	}
	for i := 0; i < min(a.Steps, 100); i++ {
		s.twin.step()
	}
	return map[string]any{"a": s.twin.x, "b": s.twin.y, "distance": s.twin.distance()}, nil
}

// SweepPoint is what a reservoir does at one spectral radius.
type SweepPoint struct {
	Radius   float64 `json:"radius"`
	Memory   float64 `json:"memory"`   // steps of input it can recall
	Distance float64 `json:"distance"` // between the two copies after 1500 steps
	Growth   float64 `json:"growth"`   // of a tiny difference, per step; above 0 is chaos
	Zone     string  `json:"zone"`     // forgets, useful, split or chaotic
}

// MeetLimit is the distance below which the two copies count as having met.
const MeetLimit = 1e-3

func (s *Session) sweep(a struct {
	Units int
	Seed  uint64
}) (any, error) {
	if a.Units > 100 {
		return nil, errors.New("too many units to sweep")
	}
	var ps []SweepPoint
	best := 0.0
	for k := 0; k <= 30; k++ {
		r := float64(k) / 10
		w, err := newTwin(twinArg{a.Units, r, a.Seed})
		if err != nil {
			return nil, err
		}
		for i := 0; i < 1500; i++ {
			w.step()
		}
		c := insideConfig(a.Units, r, a.Seed)
		mc, _, err := reservoir.MemoryCapacity(c, 40, 1000)
		if err != nil {
			return nil, err
		}
		best = math.Max(best, mc)
		ps = append(ps, SweepPoint{Radius: r, Memory: mc, Distance: w.distance(), Growth: w.growth()})
	}
	for i := range ps {
		switch p := &ps[i]; {
		case p.Growth > 0.002:
			p.Zone = "chaotic"
		case p.Distance > MeetLimit:
			p.Zone = "split" // calm, but each copy keeps to its own state
		case p.Memory >= 0.8*best:
			p.Zone = "useful"
		default:
			p.Zone = "forgets"
		}
	}
	return ps, nil
}

// ---- predict chaos

func (s *Session) chaos(a struct {
	Seed  uint64
	Units int
}) (any, error) {
	if a.Units > 400 {
		return nil, errors.New("too many units for the browser")
	}
	const train, free = 4000, 800
	d := signals.Lorenz(train+free, a.Seed)
	c := reservoir.DefaultConfig(3, 3, a.Units)
	c.InputScale, c.Squares, c.PassInput, c.Seed = 0.1, true, false, a.Seed
	m, err := reservoir.Train(c, d[:train-1], d[1:train])
	if err != nil {
		return nil, err
	}
	m.OutputNames, m.Horizon = m.InputNames, 1
	l, err := reservoir.ChooseLinear(d[:train-1], d[1:train])
	if err != nil {
		return nil, err
	}
	res, err := m.Forecast(d[:train], free)
	if err != nil && !errors.Is(err, reservoir.ErrBlewUp) {
		return nil, err
	}
	lin, _ := l.Forecast(d[:train], free)
	truth := d[train:]
	const lyap = signals.LorenzStep * signals.LorenzExponent
	return map[string]any{"truth": truth, "reservoir": res, "linear": lin, "before": d[train-150 : train],
		"reservoirSteps": reservoir.ValidSteps(res, truth, 0.4), "linearSteps": reservoir.ValidSteps(lin, truth, 0.4),
		"lyapunovPerStep": lyap, "trainRows": train, "linearRows": l.K}, nil
}

// ---- your data

// MaxRows keeps a page responsive.
const MaxRows = 20000

func (s *Session) columns(a struct{ CSV string }) (any, error) {
	t, err := reservoir.ReadCSV(strings.NewReader(a.CSV))
	if err != nil {
		return nil, err
	}
	numeric := []string{}
	rows := 0
	for _, n := range t.Names {
		if v, err := t.Numbers([]string{n}); err == nil {
			numeric = append(numeric, n)
			rows = len(v)
		}
	}
	if len(numeric) == 0 {
		return nil, errors.New("no column holds only numbers")
	}
	if rows > MaxRows {
		return nil, fmt.Errorf("%d rows is more than the %d this page takes; the command-line tool has no such limit", rows, MaxRows)
	}
	return map[string]any{"columns": numeric, "rows": rows, "note": t.Note}, nil
}

func (s *Session) train(a struct {
	CSV            string
	Target, Inputs []string
	Horizon, Units int
	Seed           uint64
	Quick          bool
}) (any, error) {
	t, err := reservoir.ReadCSV(strings.NewReader(a.CSV))
	if err != nil {
		return nil, err
	}
	if len(a.Inputs) == 0 {
		a.Inputs = a.Target
	}
	if a.Horizon < 1 {
		return nil, errors.New("the horizon must be at least one row")
	}
	if a.Inputs, err = reservoir.CleanNames(a.Inputs); err != nil {
		return nil, err
	}
	if a.Target, err = reservoir.CleanNames(a.Target); err != nil {
		return nil, err
	}
	x, err := t.Numbers(a.Inputs)
	if err != nil {
		return nil, err
	}
	y, err := t.Numbers(a.Target)
	if err != nil {
		return nil, err
	}
	if len(x) > MaxRows {
		return nil, fmt.Errorf("more than %d rows; use the command-line tool", MaxRows)
	}
	r, err := reservoir.TrainAndCompare(reservoir.Task{Inputs: x, Outputs: y, InputNames: a.Inputs, OutputNames: a.Target,
		Horizon: a.Horizon, Units: a.Units, Seed: a.Seed, Quick: a.Quick})
	if err != nil {
		return nil, err
	}
	n := len(x) - a.Horizon
	odd, pred, err := r.Model.Surprises(x[:n], y[a.Horizon:], 6)
	if err != nil {
		return nil, err
	}
	for i := range odd {
		odd[i].Row += a.Horizon // the row being predicted, not the one it came from
	}
	if odd == nil {
		odd = []reservoir.Surprise{}
	}
	var buf bytes.Buffer
	if err := r.Model.Save(&buf); err != nil {
		return nil, err
	}
	out := map[string]any{"rows": r.Rows, "testRows": r.TestRows, "linearRows": r.LinearRows, "verdict": r.Verdict,
		"actual": y, "predicted": pred, "surprises": odd, "washout": r.Model.Net.Washout, "model": buf.String()}
	for k, v := range map[string]float64{"reservoir": r.Reservoir, "linear": r.Linear, "repeat": r.Repeat} {
		if !math.IsNaN(v) {
			out[k] = v // JSON has no NaN; a missing score means there was nothing to score
		}
	}
	return out, nil
}

func (s *Session) run(a struct{ Model, CSV string }) (any, error) {
	m, err := reservoir.Load(strings.NewReader(a.Model))
	if err != nil {
		return nil, err
	}
	t, err := reservoir.ReadCSV(strings.NewReader(a.CSV))
	if err != nil {
		return nil, err
	}
	x, err := t.Numbers(m.InputNames)
	if err != nil {
		return nil, err
	}
	return m.Run(x)
}
