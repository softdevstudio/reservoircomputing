# Experiments behind the posts

These are not needed to use the engine. They reproduce the numbers in the posts on
reservoircomputing.com. Recorded output is in `test/results/experiments`.

    go run ./scripts/experiments sweep     # radius, size, input scale, leak rate
    go run ./scripts/experiments fails     # dice, recall, shifted level, few rows

    python3 scripts/experiments/prepare.py data    # downloads the public data
    go run ./scripts/experiments score data/sun.csv Sunspots Sunspots 12 200 20
    go run ./scripts/experiments score data/power.csv demand,tomorrow_off,tomorrow_temp demand 24 300 20
    go run ./scripts/experiments ecg data/ecg106.csv 7200 4 300 20 > errors.csv
    python3 scripts/experiments/ecg_score.py errors.csv data/ecg106-beats.csv

The arguments of `score` are file, inputs, target, horizon, units and seeds. Those of
`ecg` are file, rows to learn from, horizon, units and seeds.

## Data credits

- Sunspots: Zurich monthly numbers, Andrews and Herzberg, *Data* (1985), Time Series
  Data Library, via Jason Brownlee's Datasets repository.
- Electricity: Australian Energy Market Operator, via the tsibbledata package by
  Mitchell O'Hara-Wild, Rob Hyndman, Earo Wang and Rakshitha Godahewa.
- ECG: MIT-BIH Arrhythmia Database, record 106 (Moody and Mark, 2001), from PhysioNet
  (Goldberger and others, 2000), under the Open Data Commons Attribution License.
