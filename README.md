# Reservoir Computing

A small reservoir computing engine in Go, with a command-line tool and demos that
run in your browser. See how it works, train one, take the trained model with you.

The site is [reservoircomputing.com](https://reservoircomputing.com/).

## The idea, with a bucket of water

Drop a few pebbles into a bucket of water and look at the surface. The ripples show
what just landed and, for a while, what landed before that. Nobody taught the water
to do this.

A reservoir computer uses that. Something with a fading memory (the reservoir) is
left exactly as it is, and only a simple reader of its surface is trained. The
reservoir here is usually a random network of a few hundred units. Because the
network is never trained, training comes down to solving one set of linear
equations. That takes about a second, on an ordinary processor.

## Install

Download a build for Linux, macOS or Windows from
[releases](https://github.com/softdevstudio/reservoircomputing/releases/latest), or
with Go 1.24 or later:

    go install github.com/softdevstudio/reservoircomputing/cmd/reservoir@latest

## Use

    reservoir train data.csv --target load -o model.json
    reservoir run model.json data.csv
    reservoir forecast model.json data.csv --steps 200

`train` keeps the last fifth of your data back, scores the reservoir on it next to
a plain linear model and tells you which one won. If the linear model wins, use
that. It often will on simple series.

- [Command reference](docs/cli.md)
- [Model file format](docs/model-format.md), with a reader in plain Python

As a Go library:

```go
cfg := reservoir.DefaultConfig(1, 1, 200) // one input, one output, 200 units
model, err := reservoir.Train(cfg, inputs, targets)
if err != nil { ... }
out, err := model.Run(inputs)
```

## What it's good at, and what it isn't

It suits signals that unfold over time: sensors, machines, weather-like systems,
rhythms. It trains fast on little data and the model is a small file.

It isn't a way to do language or images at scale. It also won't find a pattern that
isn't there, and on noisy or simple series the linear model is hard to beat.

## Results

All of these are in [test/results](test/results/results.md): median, lowest and
highest over 20 seeds, next to a linear model. The notes there say how the settings
were chosen.

## How it's checked

- Saved models are loaded and run again, and must give identical answers.
- A plain Python script runs the same model file, and
  [ReservoirPy](https://github.com/reservoirpy/reservoirpy) gets the same weights.
  Both must agree with this engine (`test/results/crosscheck.txt`).
- The engine's tests also run as WebAssembly, which is what the browser demos use.
- Damaged model files, bad CSV files and wrong options must give an error that
  helps, never a crash.

To repeat it: `go test ./...`, `scripts/test-wasm.sh` and
`scripts/record-results.sh`.

## Licence

Apache 2.0. See [LICENSE](LICENSE) and [NOTICE](NOTICE).

A [SoftDevStudio.com](https://softdevstudio.com) project.
