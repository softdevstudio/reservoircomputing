# Reservoir Computing: where the next session starts

Single source of truth for every agent on this repo. Read it all before
working. The plan, the specs, the state and the to-do list live here; there
is no separate roadmap file.

- Code: github.com/softdevstudio/reservoircomputing (this repo), Apache 2.0
- Site: github.com/photozeitgeist/reservoircomputing.com (Hugo, Launch theme)
- Pattern to copy for CI, releases and version checks:
  github.com/softdevstudio/oqft

## Who does what

- **Claude** does everything: engine, demos, tests, CI, releases and the
  site (owner's decision, 2026-12-28).
- **ChatGPT/Codex** can still pick up from this file if Claude is unavailable.
- **The owner** approves and connects the domain. He never publishes releases
  and doesn't run builds.

What passes from code to site is one folder, `dist/demos` (see "Demo
package"), plus the numbers in `test/results`.

## What this is

A small reservoir computing engine in Go with a command-line tool named
`reservoir`. The site explains the idea and runs the same engine in the
browser.

The promise: **see how it works, train one in your browser, take the trained
model with you.** So the test that matters most is that a saved model gives
the same answers somewhere else.

The picture used everywhere is a bucket of water. Drop pebbles in and the
ripples hold a short memory of what landed and when. You never train the
water, only the part that reads the ripples.

## Handoff rules

1. `git pull` first. Read "In progress" to see where to resume.
2. Run `go test ./...`. If it fails before you changed anything, that is the
   first job.
3. Before code, push an "In progress" section
   (what and why, design choices, steps with [x]/[ ], where to resume), and
   update it with every finished step. CLAUDE.md-only commits carry
   `[skip ci]`.
4. An assignment is done when its "Done when" line is true and CI is green.
   Tick it, add two or three lines under "Done", clear "In progress", stop.
5. Blocked, or a target can't be met: write what you measured and the
   options under "In progress", push, stop. Never loosen a test to pass.
6. Read the real error before any fix or rerun. Two fix rounds or 15 minutes
   on one failure is the limit.
7. If a spec here is wrong, say so under "Open questions" and pick the
   safest reading. Don't quietly build something else.

## Code rules

- Go standard library only. `go 1.24` in go.mod. Module path
  `github.com/softdevstudio/reservoircomputing`.
- `gofmt -l .`, `go vet ./...`, `go test -race ./...` before every push.
- Every operation has a test. Every input that comes from outside (CSV, model
  file, flags, values from the page) is validated and returns an error, never
  a panic.
- Every recorded result and every demo sits next to a plain linear model on
  the same task. When the linear model wins, it is shown winning.
- `VERSION`, `const Version` and `CHANGELOG.md` must agree; CI checks it.
  Stay at 0.0.0 until assignment 3B. 0.0.0 is never released.
- No product claims about beating neural networks, and nothing about domain
  names, in any file.

## Layout

    reservoir/        the engine: network, training, model file, baseline
    signals/          test signals: Mackey-Glass, Lorenz, NARMA10, sines
    tank/             the simulated water tank
    cmd/reservoir/    command-line tool
    cmd/wasm/         WebAssembly bridge (build tag js && wasm)
    internal/demo/    what the pages call, testable without a browser
    demos/            page sources: HTML, CSS, JavaScript
    scripts/          record-results.sh, build-demos.sh, check-version.sh
    docs/             model-format.md, cli.md
    test/crosscheck/  Python scripts for the outside checks
    test/results/     recorded output

## Specs

### Network

- State update: `x = (1-a)*x + a*tanh(Win*u + W*x + b)`. `a` is the leak
  rate, in (0, 1].
- `W` is sparse (stored by row), entries uniform in [-1, 1], kept with
  probability `Density`, then scaled to the requested spectral radius. `Win`
  is uniform in [-InputScale, InputScale], `b` in [-Bias, Bias].
- Settings: Inputs, Outputs, Units (1 to 2000), SpectralRadius (0 to 5, so
  the demo can reach chaos), LeakRate, InputScale, Density, Bias, Seed, Ridge,
  Washout, PassInput, Squares.
- Use a generator written in this repo (for example splitmix64 seeding
  xoshiro256**), not `math/rand`, so a seed gives the same weights on every
  platform and Go version.
- Spectral radius: plain power iteration fails, since the largest eigenvalues
  are usually a complex pair. Use the long-run growth rate of `W^k v` between
  two late steps, renormalising as you go, and check it against known
  matrices, including a rotation. Handle a zero or nilpotent `W` with an
  error.
- Wrap products as `float64(a*b) + c` in the update loop. Go may otherwise
  fuse them on arm64, and results would differ between machines.

### Readout

- Ridge regression on centred features, solved by Cholesky. The intercept is
  not penalised. Accumulate `X'X` and `X'Y` as data streams in, so training
  doesn't store every state.
- Features are the states, plus the squared states when `Squares` is on, plus
  the raw input when `PassInput` is on.
- Inputs and outputs are normalised (mean, standard deviation); the values are
  stored in the model. A constant column gets a scale of 1.
- Zero washout is legal. Too few rows, NaN or infinite values are errors.

### Linear baseline

Ridge on the last `k` input values, same targets, same split, same scoring.
Choose `k` and the penalty on the last fifth of the training rows, never on
the test rows. Give the reservoir's own settings the same treatment.

### Model file

JSON, `"format": "reservoir-model/1"`: settings, `W` as sparse rows, `Win`,
`b`, readout weights, intercept, scaling, column names. It stores the weights
themselves, so another language can run it without this library. Loading
checks the format name, every dimension, every index and that all numbers are
finite. Document each field in `docs/model-format.md`, with the update rule and
a 30-line Python example that is also the crosscheck script.

### Command-line tool

    reservoir train data.csv --target col [--inputs a,b] [--horizon 1] -o model.json
    reservoir run model.json data.csv
    reservoir forecast model.json data.csv --steps 200
    reservoir info model.json
    reservoir version

`train` holds out the last fifth, prints the error of the reservoir, the
linear model and "repeat the last value", and says in plain words which one
won. `run` and `forecast` write CSV to standard output. `forecast` needs a
model whose outputs are its inputs, and stops with a message if the values
blow up. Errors go to standard error with exit code 1, bad usage with 2.

### Tank

- A grid of about 40 by 40 cells, damped two-dimensional wave equation, walls
  that reflect, average height held at zero. Check that the time step is
  stable and that energy falls after a tap.
- About 12 probes at fixed seeded positions read the water height.
- This wave equation is linear. The tank gives memory, and that is all this
  task needs. The page must not claim the water adds nonlinear power. The
  small network in demo 2 is where nonlinearity is explained.

### Demo package

`scripts/build-demos.sh` writes `dist/demos`:

    index.html  bucket.html  inside.html  chaos.html  data.html
    shared.css  shared.js  worker.js  wasm_exec.js  reservoir.wasm

- Works from any subfolder: relative paths only. It will be served at
  `/demos/` as plain static files.
- No outside requests at all: no fonts, libraries, analytics or cookies.
- The engine loads once per page and shows a plain message if WebAssembly is
  missing or fails. Heavy work runs in a Web Worker so the page stays
  responsive. Keep `reservoir.wasm` under 5 MB before compression.
- Works at 360 px wide and by touch, mouse and keyboard. Respects "reduce
  motion". Canvas drawings carry a text result beside them for screen readers.
- Each page: one short sentence on what to do, the demo, the score next to the
  linear model's score, then "What just happened" in under 120 words.
- Look, matching the site: text `#2A3544`, headings `#17212E`, brand
  `#1F3A5F`, accent `#0E7C86`, muted `#5F6B7A`, lines `#DCE3EA`, panel
  `#F4F7FA`, white background, 12 px corners, system sans-serif font. No
  gradients, no logo.
- Each page links to `/` and to the other demos.

## Targets

Claude tried the three tasks with a throwaway numpy script on 2026-12-28 to
see that they work at all. These are a guide for you, never numbers for the
site:

- Free-running Lorenz, step 0.02, 5000 training steps, squared states on,
  error threshold 0.4: 100 units lasted a median of about 6 Lyapunov times
  over 12 seeds, 300 units about 7.5. A linear model on the last 10 values
  lasted about 0.2.
- Tank with 12 probes telling the gap pattern short-short-long from
  long-short-short, 5% timing noise, 80 training examples: all 200 test
  examples right.
- NARMA10 can blow up for some input sequences. Detect it and redraw the
  input with the next seed; report how often that happened.

## Plan

**Phase 1, engine**
- [x] 1A Repo setup and core. License files, version files, CI on Linux and
  macOS copied from the oqft pattern, then the network, spectral radius and
  random generator. Done when: same seed gives the same weights in a golden
  test; spectral radius is within 0.5% of known values; two different starting
  states converge at radius 0.9 and stay apart at radius 3 with weak input.
- [x] 1B Training and the model file. Done when: the readout matches a
  hand-solved case; save, load and run gives identical output; damaged,
  truncated and wrong-size files each give a clear error.
- [x] 1C Signals, scoring and the linear baseline. Scores: normalised error,
  memory capacity, and valid prediction time in Lyapunov times. Done when:
  memory capacity never exceeds the number of units, and free-running Lorenz
  reaches a median of at least 4 Lyapunov times over 12 seeds with 300 units.
- [x] 1D Command-line tool and `docs/cli.md`. Done when: every command has a
  test that runs the built binary, including bad input.
- [x] 1E Outside checks. ReservoirPy given the same weights must produce the
  same states to 1e-9 and the same predictions to 1e-6; a plain Python script
  must run a saved model to 1e-9; the engine's tests must pass under
  WebAssembly with Node. ReservoirPy and numpy are used by the check script
  only. Commit its output as fixtures so `go test` needs no Python. Done when:
  all three pass and the WebAssembly run is in CI.
- [x] 1F Recorded results and README. `scripts/record-results.sh` writes
  Mackey-Glass, NARMA10, Lorenz and memory capacity, 20 seeds each, median and
  range, with the linear model beside them, plus the machine and Go version.
  The README is the manual. Done when: a second run gives the same scores.

**Phase 2, demos**
- [x] 2A WebAssembly bridge, worker, shared page and `build-demos.sh`. Done
  when: a test page trains a model in the browser and a Node test shows the
  same output as the command-line tool to 1e-9.
- [x] 2B `bucket.html`. The visitor taps rhythm A a few times, then rhythm B.
  The engine makes timing variations of those taps, trains the readout, then
  names each new rhythm the visitor taps. Water drawn live with the probes
  visible. Compared with a linear model that knows only the last gap, and with
  one handed every gap. Ready-made rhythms for
  people who don't want to tap.
- [x] 2C `inside.html`. About 50 units drawn as a network, activity shown
  live. One slider for spectral radius with the zones "forgets", "useful" and
  "chaotic" taken from measurement, not fixed numbers. Two copies started from
  different states run side by side, so the visitor sees them meet or drift
  apart. A memory score updates with the slider.
- [x] 2D `chaos.html`. Train on Lorenz, press go, watch the reservoir run
  alone next to the true path and the linear model. The score is how long each
  lasted. A new seed button, and the visitor's best and median so far.
- [x] 2E Browser check of all pages at 360 px and desktop width, keyboard use,
  no outside requests, console clean. Update `test/results`. Done when:
  `dist/demos` is ready for the site and this file says so.

**Phase 3, launch**
- [x] 3A Independent review of the engine and demos, fixes, fresh recording.
- [ ] 3B Release workflow from the oqft pattern, then 0.1.0 with Linux, macOS
  and Windows archives, `demos.zip` and SHA256SUMS. Archive names carry no
  version. Done when: a downloaded binary runs and `demos.zip` opens.
- [ ] 3C The site: clear the ukue content, copy the demos into
  `static/demos`, pages, posts, launch.

**Phase 4, version 0.2**
- [x] 4A Demo 4, your data: CSV, train locally, flag odd moments, download the
  model. Brought forward into 0.1.0, so the site keeps its promise from day one.
- [ ] 4A2 Microphone input for demo 4
- [ ] 4B Export as a C header for microcontrollers
- [ ] 4C Site update

**Phase 5**
- [ ] 5A softdevstudio.com listing, posts on hardware news

## In progress

**3B, release 0.1.0: blocked by GitHub, not by the code.** CI run 52260631791 on
the release commit is green on Linux, Windows, WebAssembly and the browser
checks. The macOS job never started: GitHub had no arm64 Mac free, twice in a
row ("The job was not acquired by Runner"). The first code commit did pass on
macOS. Nothing has been released yet.

The rename to "Reservoir Computing" went to main after that, so its own CI run is
now the one to release from: don't rerun 52260631791. If its macOS job gets no
machine either, Claude reruns it on 2026-12-28 at 15:20 Israel time (owner's go).

Options: rerun the failed job of the newest run later
(`gh api -X POST repos/softdevstudio/reservoircomputing/actions/runs/RUN/rerun-failed-jobs`),
or move the macOS jobs in ci.yml and release.yml to Intel Macs (`macos-15-intel`),
which drops the Apple silicon smoke test. Once CI is green the release workflow
runs by itself. Then check the files and run a downloaded binary.

**3C, site:** built, checked and pushed. Hosting is Netlify (`netlify.toml` in
the site repo). Live since 2026-12-28. The site's name is
"Reservoir Computing", two words, without .com (owner's decision).
Contact address: info@marketresearchmedia.com. The download links need the release.

Phase 1 notes: water damping went from 0.985 to 0.9, because long ringing smeared
the rhythms (95% right against 99%). `scripts/test-wasm.sh` trims the environment,
since Go refuses to start WebAssembly with a large one. The rhythm result needs
care on the site: a linear model that is handed every gap also gets 100%, so the
claim is that the water remembers for you.

## Open questions

None yet.

## Done

- 2026-12-28, Claude: plan, specs and phase 1 (engine, tool, checks, results).
- 2026-12-28: independent review (3A) with 12 findings, all fixed with tests. The
  biggest: the bucket's rival knew nothing at all (now it knows the last gap, and
  the rhythms end on the same gap); "chaotic" now means that a tiny difference
  grows, with "split" for copies that are calm but stay apart; blank lines in a CSV
  file are an error; the verdict can say that neither model works.
- 2026-12-28, Claude: phase 2 (demos) plus demo 4. `test/browser/check.py` drives
  every page in Chromium at 1280 and 360 px and runs in CI. It also proves that a
  model downloaded from the page gives the same answers in the command-line tool
  and in plain Python.
