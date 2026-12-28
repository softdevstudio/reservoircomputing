# Command reference

Options can come before or after the file names, as `--name value` or
`--name=value`. `-` as a data file means standard input. Mistakes in the command
exit with code 2, everything else that goes wrong with code 1.

## CSV files

The first row holds column names. If it is all numbers, the columns are called
`col1`, `col2` and so on. Columns that aren't numbers are fine as long as you don't
ask for them. A missing or unreadable number in a column you use is an error that
names the line, and so is a blank line between rows.

## reservoir train

    reservoir train data.csv --target load -o model.json

| Option | Meaning |
|---|---|
| `--target a,b` | Columns to predict. Needed. |
| `-o file` | Where the model goes. Needed. |
| `--inputs a,b` | Columns to read. Default: the target columns. |
| `--horizon n` | Rows ahead to predict. Default 1. With 0 the model estimates the target from other columns in the same row. |
| `--units n` | Reservoir size, 1 to 2000. Default 200. |
| `--seed n` | Draws a different reservoir. Default 1. |
| `--quick` | Use the default settings instead of trying 18 combinations of spectral radius, leak rate and input scale. |

The last fifth of the rows is kept back for scoring. Settings are chosen inside the
rest, both for the reservoir and for the linear model it is compared with. The
saved model is then trained once more on all rows.

At least 60 usable rows are needed. A few hundred is a better start.

## reservoir run

    reservoir run model.json data.csv > predictions.csv

Feeds the rows through the model and writes one row of output for each. The file
needs the model's input columns. The first rows are less reliable, since the
reservoir starts out empty.

## reservoir forecast

    reservoir forecast model.json data.csv --steps 200 > forecast.csv

Warms up on the rows, then lets the model feed on its own output. This needs a
model that predicts exactly the columns it reads, one row ahead. If the values run
away the command writes what it has, says so and exits with code 1.

## reservoir info, reservoir version

`info` prints what a model reads and predicts and how it was made. `version`
prints the version.
