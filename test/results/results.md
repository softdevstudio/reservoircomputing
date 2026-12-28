# Recorded results

Median of 20 seeds, with the lowest and highest. Each seed draws a new reservoir
and a new stretch of data. Error 0 is perfect and 1 is no better than guessing the
average. The Mackey-Glass and NARMA10 rows search for settings on the training
rows, for both models. For Lorenz only the linear model's settings are searched and
the reservoir's are fixed beforehand. Memory has no linear row: a plain list of the
last k values recalls exactly k. NARMA10 inputs redrawn because the system ran away: 0.

| Task | Model | Median | Lowest | Highest | Unit |
|---|---|---|---|---|---|
| Mackey-Glass, 1 step ahead | reservoir, 300 units | 0.000101 | 7.65e-05 | 0.000139 | error |
| Mackey-Glass, 1 step ahead | linear model | 0.000609 | 0.000593 | 0.000633 | error |
| Mackey-Glass, 20 steps ahead | reservoir, 300 units | 0.000277 | 0.00021 | 0.000437 | error |
| Mackey-Glass, 20 steps ahead | linear model | 0.449 | 0.437 | 0.471 | error |
| NARMA10 | reservoir, 300 units | 0.179 | 0.156 | 0.23 | error |
| NARMA10 | linear model | 0.384 | 0.349 | 0.437 | error |
| Lorenz, running alone | reservoir, 100 units | 4.78 | 2.68 | 9.84 | Lyapunov times |
| Lorenz, running alone | reservoir, 300 units | 7.69 | 3.24 | 9.51 | Lyapunov times |
| Lorenz, running alone | linear model | 0.236 | 0.127 | 0.544 | Lyapunov times |
| Memory, spectral radius 0.3 | reservoir, 100 units | 10.5 | 9.98 | 10.9 | steps |
| Memory, spectral radius 0.9 | reservoir, 100 units | 22.7 | 18.4 | 24.6 | steps |
| Memory, spectral radius 1.5 | reservoir, 100 units | 5.8 | 2.11 | 20.8 | steps |
| Bucket, two rhythms | water, 12 probes | 99.5 | 97.8 | 100 | % right |
| Bucket, two rhythms | linear, last gap only | 49.6 | 47 | 54.8 | % right |
| Bucket, two rhythms | linear, given every gap | 100 | 100 | 100 | % right |
