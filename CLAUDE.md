# ReservoirComputing: where to start

This file is the one place that says what is done and what comes next. Read it first, pull before working (ChatGPT/Codex and Claude both push here), and update it after every step with finished code. Commits that change only this file carry `[skip ci]`.

## What this is

A small reservoir computing engine in Go, with a command-line tool. The site, reservoircomputing.com (repo `photozeitgeist/reservoircomputing.com`), explains the idea and runs the same engine in the browser.

The promise: **see how it works, train one in your browser, take the trained model with you.** So the test that matters most is that a saved model gives the same answers somewhere else.

The explanatory picture, used on every page and in every demo, is a bucket of water. Drop pebbles in and the ripples hold a short memory of what landed and when. You never train the water, only the part that reads the ripples.

## Rules

- Go, standard library only. Apache 2.0.
- One engine. The browser demos run this code compiled to WebAssembly, never a second version in JavaScript.
- Every demo and every recorded result sits next to a plain linear model on the same task. When the linear model wins, say so.
- Every number on the site comes from `test/results`, written by a script.
- Private by design: demo data never leaves the browser.
- Read the real error before any fix or rerun. Two failed attempts or 15 minutes without a known cause: stop and report.
- `main` is the default branch. No side branches left behind.

## Plan

Each lettered item is one assignment.

**Phase 1, engine**
- 1A Core: seeded random weights, sparse reservoir, leaky tanh update, ridge readout, scaling, JSON model file
- 1B Signals, scoring and the linear baseline
- 1C Command-line tool: `train`, `run`, `forecast`, `info`
- 1D Tests: failure cases, a check against ReservoirPy, the model file run from Python, the engine under WebAssembly
- 1E Recorded results, README, model format reference, CI on Linux and macOS

**Phase 2, demos 1 to 3**
- 2A WebAssembly bridge and a shared page shell
- 2B The bucket: two tapped rhythms in a simulated tank, a few probes, a trained readout
- 2C Inside the reservoir: one slider from forgetful to useful to chaotic
- 2D Predict chaos: train, then run alone; the score is how long it lasted

**Phase 3, launch**
- 3A Site: remove all ukue content, set config values, add About, Quick Start, Demos, Reference and four posts (launch, explainer, testing, the name). Demos live in `static/demos`. The theme stays untouched.
- 3B Independent review of the engine, fixes, fresh recording, then the automated release workflow and 0.1.0

**Phase 4, version 0.2**
- 4A Demo 4, your data: CSV or microphone, train locally, flag anomalies, download the model
- 4B Export as a C header for microcontrollers

**Phase 5**
- 5A softdevstudio.com listing, posts on hardware news

## In progress

Phase 1. Nothing finished yet. Next: 1A.

Design decisions:
- Update rule: `x = (1-a)x + a*tanh(Win*u + W*x + b)`, the standard leaky echo state network.
- Own random generator, so a seed gives the same reservoir on every platform and Go version.
- Spectral radius from the long-run growth rate of `W^k v`. Plain power iteration fails here because the largest eigenvalues are usually a complex pair.
- Readout: ridge regression on centred states, solved by Cholesky. The intercept is not penalised.
- The model file stores the weights themselves, so another language can run it without this library.
