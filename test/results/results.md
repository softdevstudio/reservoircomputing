# Recorded results

Median of 20 seeds, with the lowest and highest. Each seed draws a new reservoir
and a new stretch of data. Error 0 is perfect and 1 is no better than guessing the
average. NARMA10 inputs redrawn because the system ran away: 0.

| Task | Model | Median | Lowest | Highest | Unit |
|---|---|---|---|---|---|
| Mackey-Glass, 1 step ahead | reservoir, 300 units | 0.0001 | 7.65e-05 | 0.000139 | error |
| Mackey-Glass, 1 step ahead | linear model | 0.000607 | 0.000593 | 0.000633 | error |
| Mackey-Glass, 20 steps ahead | reservoir, 300 units | 0.000263 | 0.00021 | 0.000437 | error |
| Mackey-Glass, 20 steps ahead | linear model | 0.448 | 0.437 | 0.471 | error |
| NARMA10 | reservoir, 300 units | 0.178 | 0.156 | 0.23 | error |
| NARMA10 | linear model | 0.383 | 0.349 | 0.437 | error |
| Lorenz, running alone | reservoir, 100 units | 4.51 | 2.68 | 9.84 | Lyapunov times |
| Lorenz, running alone | reservoir, 300 units | 7.68 | 3.24 | 9.51 | Lyapunov times |
| Lorenz, running alone | linear model | 0.236 | 0.127 | 0.544 | Lyapunov times |
| Memory, spectral radius 0.3 | reservoir, 100 units | 10.5 | 9.98 | 10.9 | steps |
| Memory, spectral radius 0.9 | reservoir, 100 units | 22.6 | 18.4 | 24.6 | steps |
| Memory, spectral radius 1.5 | reservoir, 100 units | 5.34 | 2.11 | 20.8 | steps |
| Bucket, two rhythms | water, 12 probes | 100 | 98.2 | 100 | % right |
| Bucket, two rhythms | linear, latest tap only | 50 | 50 | 50 | % right |
| Bucket, two rhythms | linear, given every gap | 100 | 100 | 100 | % right |
