// Command reservoir trains and runs reservoir computers on CSV files.
package main

import (
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"strconv"
	"strings"

	reservoircomputing "github.com/softdevstudio/reservoircomputing"
	"github.com/softdevstudio/reservoircomputing/reservoir"
)

const usage = `reservoir trains a reservoir computer on a CSV file and runs it.

  reservoir train data.csv --target col[,col] -o model.json
      --inputs a,b     columns to read (default: the target columns)
      --horizon 1      how many rows ahead to predict (0 means the same row)
      --units 200      size of the reservoir
      --seed 1         another seed draws another reservoir
      --quick          use the default settings instead of trying 18 of them
  reservoir run model.json data.csv
  reservoir forecast model.json data.csv --steps 200
  reservoir info model.json
  reservoir version

run and forecast write CSV to standard output. "-" as a data file means
standard input.
`

// usageError is a mistake in how the command was called (exit code 2).
type usageError struct{ msg string }

func (e usageError) Error() string { return e.msg }

func bad(format string, a ...any) error { return usageError{fmt.Sprintf(format, a...)} }

func main() {
	err := run(os.Args[1:], os.Stdin, os.Stdout)
	if err == nil {
		return
	}
	fmt.Fprintln(os.Stderr, "reservoir:", err)
	var u usageError
	if errors.As(err, &u) {
		fmt.Fprintln(os.Stderr, `Run "reservoir help" for the commands.`)
		os.Exit(2)
	}
	os.Exit(1)
}

func run(args []string, in io.Reader, out io.Writer) error {
	if len(args) == 0 {
		return bad("no command given")
	}
	switch args[0] {
	case "train":
		return train(args[1:], in, out)
	case "run":
		return runModel(args[1:], in, out)
	case "forecast":
		return forecast(args[1:], in, out)
	case "info":
		return info(args[1:], out)
	case "version", "--version":
		fmt.Fprintln(out, "reservoir", reservoircomputing.Version)
		return nil
	case "help", "-h", "--help":
		fmt.Fprint(out, usage)
		return nil
	}
	return bad("unknown command %q", args[0])
}

// parse splits arguments into files and options, in any order.
func parse(args []string, want int, what string, opts map[string]*string, flags map[string]*bool) ([]string, error) {
	var files []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "-" || !strings.HasPrefix(a, "-") {
			files = append(files, a)
			continue
		}
		name, val, has := strings.Cut(strings.TrimLeft(a, "-"), "=")
		if f, ok := flags[name]; ok && !has {
			*f = true
			continue
		}
		o, ok := opts[name]
		if !ok {
			return nil, bad("unknown option %s", a)
		}
		if !has {
			i++
			if i == len(args) {
				return nil, bad("%s needs a value", a)
			}
			val = args[i]
		}
		*o = val
	}
	if len(files) != want {
		return nil, bad("expected %s", what)
	}
	return files, nil
}

func number(name, s string, lo, hi int) (int, error) {
	n, err := strconv.Atoi(s)
	if err != nil || n < lo || n > hi {
		return 0, bad("--%s must be a whole number from %d to %d, got %q", name, lo, hi, s)
	}
	return n, nil
}

func train(args []string, in io.Reader, out io.Writer) error {
	target, inputs, horizon, units, seed, output, quick := "", "", "1", "200", "1", "", false
	files, err := parse(args, 1, "one data file", map[string]*string{"target": &target, "inputs": &inputs,
		"horizon": &horizon, "units": &units, "seed": &seed, "o": &output, "output": &output}, map[string]*bool{"quick": &quick})
	if err != nil {
		return err
	}
	if target == "" {
		return bad("--target is missing: which column should be predicted?")
	}
	if output == "" {
		return bad("-o is missing: where should the model go?")
	}
	h, err := number("horizon", horizon, 0, 1000000)
	if err != nil {
		return err
	}
	n, err := number("units", units, 1, reservoir.MaxUnits)
	if err != nil {
		return err
	}
	sd, err := number("seed", seed, 0, 1<<31-1)
	if err != nil {
		return err
	}
	if inputs == "" {
		inputs = target
	}
	t, err := openTable(files[0], in)
	if err != nil {
		return err
	}
	inNames, err := reservoir.CleanNames(strings.Split(inputs, ","))
	if err != nil {
		return bad("--inputs: %v", err)
	}
	outNames, err := reservoir.CleanNames(strings.Split(target, ","))
	if err != nil {
		return bad("--target: %v", err)
	}
	if t.Note != "" {
		fmt.Fprintln(out, t.Note)
	}
	if h == 0 {
		for _, a := range inNames {
			for _, b := range outNames {
				if a == b {
					return bad("with --horizon 0 the target %q can't also be an input", a)
				}
			}
		}
	}
	x, err := t.columns(inNames)
	if err != nil {
		return err
	}
	y, err := t.columns(outNames)
	if err != nil {
		return err
	}
	rep, err := reservoir.TrainAndCompare(reservoir.Task{Inputs: x, Outputs: y, InputNames: inNames, OutputNames: outNames,
		Horizon: h, Units: n, Seed: uint64(sd), Quick: quick})
	if err != nil {
		return err
	}
	f, err := os.Create(output)
	if err != nil {
		return err
	}
	if err := errors.Join(rep.Model.Save(f), f.Close()); err != nil {
		return err
	}
	fmt.Fprintf(out, "Scored on the last %d of %d rows, which training didn't see.\n", rep.TestRows, rep.Rows)
	fmt.Fprintf(out, "Error: 0 is perfect, 1 is no better than guessing the average.\n\n")
	fmt.Fprintf(out, "  %-26s %.4g\n", fmt.Sprintf("reservoir (%d units)", n), rep.Reservoir)
	fmt.Fprintf(out, "  %-26s %.4g\n", fmt.Sprintf("linear model (%d rows)", rep.LinearRows), rep.Linear)
	if !math.IsNaN(rep.Repeat) {
		fmt.Fprintf(out, "  %-26s %.4g\n", "repeat the last value", rep.Repeat)
	}
	fmt.Fprintf(out, "\n%s\n", rep.Verdict)
	fmt.Fprintf(out, "Saved %s, trained again on all rows.\n", output)
	return nil
}

func loadModel(path string) (*reservoir.Model, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	m, err := reservoir.Load(f)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return m, nil
}

func modelAndData(args []string, in io.Reader, opts map[string]*string) (*reservoir.Model, [][]float64, error) {
	files, err := parse(args, 2, "a model file and a data file", opts, nil)
	if err != nil {
		return nil, nil, err
	}
	m, err := loadModel(files[0])
	if err != nil {
		return nil, nil, err
	}
	t, err := openTable(files[1], in)
	if err != nil {
		return nil, nil, err
	}
	x, err := t.columns(m.InputNames)
	return m, x, err
}

func runModel(args []string, in io.Reader, out io.Writer) error {
	m, x, err := modelAndData(args, in, nil)
	if err != nil {
		return err
	}
	y, err := m.Run(x)
	if err != nil {
		return err
	}
	return writeCSV(out, m.OutputNames, y)
}

func forecast(args []string, in io.Reader, out io.Writer) error {
	steps := "200"
	m, x, err := modelAndData(args, in, map[string]*string{"steps": &steps})
	if err != nil {
		return err
	}
	n, err := number("steps", steps, 1, 10000000)
	if err != nil {
		return err
	}
	y, err := m.Forecast(x, n)
	if err != nil && !errors.Is(err, reservoir.ErrBlewUp) {
		return err
	}
	if w := writeCSV(out, m.OutputNames, y); w != nil {
		return w
	}
	if err != nil {
		return fmt.Errorf("stopped after %d of %d steps: %w", len(y), n, err)
	}
	return nil
}

func info(args []string, out io.Writer) error {
	files, err := parse(args, 1, "one model file", nil, nil)
	if err != nil {
		return err
	}
	m, err := loadModel(files[0])
	if err != nil {
		return err
	}
	c := m.Net.Config
	ahead := fmt.Sprintf("%d rows ahead", m.Horizon)
	switch m.Horizon {
	case 0:
		ahead = "same row"
	case 1:
		ahead = "1 row ahead"
	}
	fmt.Fprintf(out, "reads            %s\n", strings.Join(m.InputNames, ", "))
	fmt.Fprintf(out, "predicts         %s (%s)\n", strings.Join(m.OutputNames, ", "), ahead)
	fmt.Fprintf(out, "units            %d, %d connections between them\n", c.Units, len(m.Net.W.Values))
	fmt.Fprintf(out, "spectral radius  %g\nleak rate        %g\ninput scale      %g\nridge penalty    %g\nseed             %d\n",
		c.SpectralRadius, c.LeakRate, c.InputScale, c.Ridge, c.Seed)
	fmt.Fprintf(out, "trained weights  %d of %d\n", c.Outputs*(m.Net.Features()+1),
		c.Outputs*(m.Net.Features()+1)+len(m.Net.W.Values)+len(m.Net.Win)+len(m.Net.B))
	if err := m.CanForecast(); err == nil {
		fmt.Fprintln(out, "can run on its own output (reservoir forecast)")
	}
	return nil
}
