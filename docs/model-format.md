# The model file

A trained model is one JSON file. It holds every weight, so any language can run
it without this library.

| Field | What it holds |
|---|---|
| `format` | Always `reservoir-model/1`. A change that breaks readers gets a new number. |
| `settings` | How the model was made: `inputs`, `outputs`, `units`, `spectralRadius`, `leakRate`, `inputScale`, `density`, `bias`, `seed`, `ridge`, `washout`, `passInput`, `squares`. To run a model you need `inputs`, `units`, `leakRate`, `passInput` and `squares`. |
| `inputNames`, `outputNames` | Column names, in order. |
| `horizon` | How many rows ahead the outputs lie. 0 means the same row. |
| `inputScaling`, `outputScaling` | `mean` and `scale` for each column. |
| `w` | Connections between units, row by row. The entries of unit `i` are positions `rowStart[i]` up to but not including `rowStart[i+1]` in `columns` and `values`. |
| `win` | Weights from inputs to units: unit `i`, input `j` is at `i * inputs + j`. |
| `bias` | One constant per unit. |
| `readout` | `weights` (one list per output) and `intercept`. This is the only trained part. |

## Running it

Start with all states `x` at 0. For each row:

1. Scale the inputs: `u = (row - mean) / scale`.
2. Update every unit from the old states:
   `x_new = (1 - leakRate) * x + leakRate * tanh(win*u + w*x + bias)`.
3. Collect the features: the states, then their squares if `squares` is true,
   then `u` if `passInput` is true.
4. Each output is `intercept + sum(weights * features)`, then
   `output * scale + mean`.

A complete reader in plain Python, with no libraries, is
[test/crosscheck/run_model.py](../test/crosscheck/run_model.py). Its answers are
compared with the Go engine's in `test/results/crosscheck.txt`.

## What a loader should check

The Go loader refuses a file when the format name is different, a field is missing
or null, a list has the wrong length, a connection points to a unit that doesn't exist, or a column scale
isn't above zero.
