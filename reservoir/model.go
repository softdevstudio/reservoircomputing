package reservoir

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
)

// Format is the name and version of the model file format.
const Format = "reservoir-model/1"

// Model is a trained reservoir: the fixed network, the trained readout and the
// scaling of the columns.
type Model struct {
	Net     *Network
	Readout *Readout
	In, Out Scaler
	// InputNames and OutputNames are the column names. Horizon is how many
	// rows ahead the outputs lie (0 means the same row).
	InputNames, OutputNames []string
	Horizon                 int
}

func columnNames(prefix string, n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = fmt.Sprintf("%s%d", prefix, i+1)
	}
	return out
}

func checkTraining(c Config, inputs, targets [][]float64) error {
	if err := c.Validate(); err != nil {
		return err
	}
	if len(inputs) != len(targets) {
		return fmt.Errorf("%d input rows but %d target rows", len(inputs), len(targets))
	}
	if len(inputs) < c.Washout+10 {
		return fmt.Errorf("%d rows are too few to train on with a washout of %d; at least %d are needed", len(inputs), c.Washout, c.Washout+10)
	}
	if err := checkRows("input", inputs, c.Inputs); err != nil {
		return err
	}
	return checkRows("target", targets, c.Outputs)
}

// Train builds the reservoir for c, drives it with the inputs and fits the
// readout to the targets. targets[i] is what the model should say on seeing
// inputs[i].
func Train(c Config, inputs, targets [][]float64) (*Model, error) {
	ms, err := trainMany(c, inputs, targets, []float64{c.Ridge})
	if err != nil {
		return nil, err
	}
	return ms[0], nil
}

// trainMany trains one model per ridge penalty and runs the reservoir once.
func trainMany(c Config, inputs, targets [][]float64, ridges []float64) ([]*Model, error) {
	if err := checkTraining(c, inputs, targets); err != nil {
		return nil, err
	}
	net, err := NewNetwork(c)
	if err != nil {
		return nil, err
	}
	in, out := FitScaler(inputs), FitScaler(targets)
	x, tmp := make([]float64, c.Units), make([]float64, c.Units)
	u, y := make([]float64, c.Inputs), make([]float64, c.Outputs)
	f := make([]float64, net.Features())
	acc := NewRidge(len(f), c.Outputs)
	for t := range inputs {
		in.to(inputs[t], u)
		net.Step(x, u, tmp)
		if t >= c.Washout {
			net.features(x, u, f)
			out.to(targets[t], y)
			acc.Add(f, y)
		}
	}
	var ms []*Model
	for _, l := range ridges {
		ro, err := acc.Solve(l)
		if err != nil {
			if len(ridges) == 1 {
				return nil, err
			}
			continue
		}
		cp := *net
		cp.Ridge = l
		ms = append(ms, &Model{Net: &cp, Readout: ro, In: in, Out: out,
			InputNames: columnNames("in", c.Inputs), OutputNames: columnNames("out", c.Outputs)})
	}
	if len(ms) == 0 {
		return nil, errors.New("training failed for every ridge penalty tried")
	}
	return ms, nil
}

// Runner runs a model one row at a time and remembers the state in between.
type Runner struct {
	m               *Model
	x, tmp, u, f, z []float64
}

// NewRunner returns a runner that starts from the empty state.
func (m *Model) NewRunner() *Runner {
	return &Runner{m: m, x: make([]float64, m.Net.Units), tmp: make([]float64, m.Net.Units),
		u: make([]float64, m.Net.Inputs), f: make([]float64, m.Net.Features()), z: make([]float64, m.Net.Outputs)}
}

// Step takes one input row and returns the output row.
func (r *Runner) Step(in []float64) []float64 {
	r.m.In.to(in, r.u)
	r.m.Net.Step(r.x, r.u, r.tmp)
	r.m.Net.features(r.x, r.u, r.f)
	r.m.Readout.Apply(r.f, r.z)
	out := make([]float64, len(r.z))
	r.m.Out.back(r.z, out)
	return out
}

// State returns the reservoir's current state. It is only valid until the next
// Step.
func (r *Runner) State() []float64 { return r.x }

// Run feeds all rows through the model from the empty state.
func (m *Model) Run(inputs [][]float64) ([][]float64, error) {
	if err := checkRows("input", inputs, m.Net.Inputs); err != nil {
		return nil, err
	}
	r := m.NewRunner()
	out := make([][]float64, len(inputs))
	for i, u := range inputs {
		out[i] = r.Step(u)
		for _, v := range out[i] {
			if math.IsNaN(v) || math.IsInf(v, 0) {
				return nil, fmt.Errorf("the model's answer for row %d isn't a number; the model or the data is far out of range", i+1)
			}
		}
	}
	return out, nil
}

// ErrBlewUp means a free-running forecast left any sensible range.
var ErrBlewUp = errors.New("the forecast blew up: the model feeds on its own output and ran away; try a lower spectral radius or a higher ridge penalty")

// CanForecast reports why the model can't run on its own output, or nil.
func (m *Model) CanForecast() error {
	if m.Horizon != 1 {
		return fmt.Errorf("forecasting needs a model trained one row ahead; this one is trained %d rows ahead", m.Horizon)
	}
	if fmt.Sprint(m.InputNames) != fmt.Sprint(m.OutputNames) {
		return errors.New("forecasting needs a model that predicts exactly the columns it reads")
	}
	return nil
}

// Forecast warms the model up on the rows, then lets it run on its own output
// for the given number of steps. If it runs away it returns the steps up to
// that point together with ErrBlewUp.
func (m *Model) Forecast(warmup [][]float64, steps int) ([][]float64, error) {
	if err := m.CanForecast(); err != nil {
		return nil, err
	}
	if len(warmup) == 0 {
		return nil, errors.New("forecasting needs at least one row to start from")
	}
	if err := checkRows("input", warmup, m.Net.Inputs); err != nil {
		return nil, err
	}
	r := m.NewRunner()
	var y []float64
	for _, u := range warmup {
		y = r.Step(u)
	}
	return freeRun(r.Step, y, steps, m.In)
}

func freeRun(step func([]float64) []float64, y []float64, steps int, s Scaler) ([][]float64, error) {
	var out [][]float64
	for i := 0; i < steps; i++ {
		for j, v := range y {
			if !(math.Abs(v-s.Mean[j]) < 1000*s.Scale[j]) {
				return out, ErrBlewUp
			}
		}
		out = append(out, y)
		y = step(y)
	}
	return out, nil
}

type modelFile struct {
	Format       string    `json:"format"`
	Settings     Config    `json:"settings"`
	InputNames   []string  `json:"inputNames"`
	OutputNames  []string  `json:"outputNames"`
	Horizon      int       `json:"horizon"`
	InputScaling Scaler    `json:"inputScaling"`
	OutputScale  Scaler    `json:"outputScaling"`
	W            Sparse    `json:"w"`
	Win          []float64 `json:"win"`
	B            []float64 `json:"bias"`
	Readout      *Readout  `json:"readout"`
}

// Save writes the model as JSON. Numbers are written so that they read back
// exactly.
func (m *Model) Save(w io.Writer) error {
	return json.NewEncoder(w).Encode(modelFile{Format, m.Net.Config, m.InputNames, m.OutputNames,
		m.Horizon, m.In, m.Out, m.Net.W, m.Net.Win, m.Net.B, m.Readout})
}

// Load reads a model and checks every size and index in it.
func Load(rd io.Reader) (*Model, error) {
	data, err := io.ReadAll(rd)
	if err != nil {
		return nil, err
	}
	var head struct {
		Format string `json:"format"`
	}
	if err := json.Unmarshal(data, &head); err != nil {
		return nil, fmt.Errorf("not a readable model file: %w", err)
	}
	if head.Format != Format {
		return nil, fmt.Errorf("not a %s file (format is %q)", Format, head.Format)
	}
	if err := complete(data); err != nil {
		return nil, fmt.Errorf("damaged model file: %w", err)
	}
	var f modelFile
	dec := json.NewDecoder(bytes.NewReader(data))
	if err := dec.Decode(&f); err != nil {
		return nil, fmt.Errorf("damaged model file: %w", err)
	}
	if err := f.check(); err != nil {
		return nil, fmt.Errorf("damaged model file: %w", err)
	}
	return &Model{Net: &Network{Config: f.Settings, W: f.W, Win: f.Win, B: f.B}, Readout: f.Readout,
		In: f.InputScaling, Out: f.OutputScale, InputNames: f.InputNames, OutputNames: f.OutputNames, Horizon: f.Horizon}, nil
}

// complete checks that no field is missing and that nothing is null. The JSON
// package would quietly read both as 0.
func complete(data []byte) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	for {
		t, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		if t == nil {
			return errors.New("it holds a null where a value belongs")
		}
	}
	var want, got struct {
		All      map[string]json.RawMessage
		Settings map[string]json.RawMessage
	}
	empty, err := json.Marshal(modelFile{})
	if err != nil {
		return err
	}
	for _, p := range []struct {
		data []byte
		into *map[string]json.RawMessage
	}{{empty, &want.All}, {data, &got.All}} {
		if err := json.Unmarshal(p.data, p.into); err != nil {
			return err
		}
	}
	if err := errors.Join(json.Unmarshal(want.All["settings"], &want.Settings), json.Unmarshal(got.All["settings"], &got.Settings)); err != nil {
		return errors.New("the settings are missing or unreadable")
	}
	for k := range want.All {
		if _, ok := got.All[k]; !ok {
			return fmt.Errorf("%q is missing", k)
		}
	}
	for k := range want.Settings {
		if _, ok := got.Settings[k]; !ok {
			return fmt.Errorf("the setting %q is missing", k)
		}
	}
	return nil
}

func (f *modelFile) check() error {
	c := f.Settings
	if err := c.Validate(); err != nil {
		return err
	}
	if f.Readout == nil {
		return errors.New("the readout is missing")
	}
	size := func(name string, got, want int) error {
		if got != want {
			return fmt.Errorf("%s has %d entries, expected %d", name, got, want)
		}
		return nil
	}
	nnz := len(f.W.Values)
	if err := errors.Join(
		size("inputNames", len(f.InputNames), c.Inputs), size("outputNames", len(f.OutputNames), c.Outputs),
		size("inputScaling.mean", len(f.InputScaling.Mean), c.Inputs), size("inputScaling.scale", len(f.InputScaling.Scale), c.Inputs),
		size("outputScaling.mean", len(f.OutputScale.Mean), c.Outputs), size("outputScaling.scale", len(f.OutputScale.Scale), c.Outputs),
		size("w.rowStart", len(f.W.RowStart), c.Units+1), size("w.columns", len(f.W.Columns), nnz),
		size("win", len(f.Win), c.Units*c.Inputs), size("bias", len(f.B), c.Units),
		size("readout.weights", len(f.Readout.Weights), c.Outputs), size("readout.intercept", len(f.Readout.Intercept), c.Outputs),
	); err != nil {
		return err
	}
	if f.Horizon < 0 {
		return errors.New("horizon can't be negative")
	}
	if f.W.RowStart[0] != 0 || f.W.RowStart[c.Units] != nnz {
		return errors.New("w.rowStart doesn't match w.values")
	}
	for i := 0; i < c.Units; i++ {
		if f.W.RowStart[i] > f.W.RowStart[i+1] {
			return errors.New("w.rowStart goes backwards")
		}
	}
	for _, j := range f.W.Columns {
		if j < 0 || j >= c.Units {
			return fmt.Errorf("w.columns names unit %d of %d", j, c.Units)
		}
	}
	nf := (&Network{Config: c}).Features()
	for o, w := range f.Readout.Weights {
		if err := size(fmt.Sprintf("readout.weights[%d]", o), len(w), nf); err != nil {
			return err
		}
	}
	for _, s := range append(append([]float64{}, f.InputScaling.Scale...), f.OutputScale.Scale...) {
		if !(s > 0) {
			return errors.New("a column scale isn't above zero")
		}
	}
	return nil
}
