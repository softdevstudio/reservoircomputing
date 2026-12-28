"""Scores the heartbeat test.

    go run ./scripts/experiments ecg data/ecg106.csv 7200 4 300 20 > errors.csv
    python3 scripts/experiments/ecg_score.py errors.csv data/ecg106-beats.csv

The models learn from the first 60 seconds. Seconds 60 to 90 hold normal beats only
and set the alarm level, 1.1 times the most surprising one. The rest is the test.
"""
import csv, sys
import numpy as np

FS = 120
d = np.loadtxt(sys.argv[1], delimiter=",")
base, y = int(d[0, 0]), d[:, 1]
beats = [(float(r["row"]), r["mark"]) for r in csv.DictReader(open(sys.argv[2]))]
s, mark = np.array([b[0] for b in beats]), np.array([b[1] for b in beats])
calm, test = (s >= 61 * FS) & (s < 90 * FS), s >= 90.5 * FS


def surprise(e, peak):
    o = []
    for t in s:  # from 0.2 s before the beat's mark to 0.3 s after it
        w = e[max(int(t - 0.2 * FS) - base, 0) : int(t + 0.3 * FS) - base]
        o.append((w.max() if peak else np.sqrt((w**2).mean())) if len(w) > 20 else np.nan)
    return np.array(o)


def ranked(p, n):  # how often an early beat surprises more than a normal one
    v = np.concatenate([p, n])
    r = np.empty(len(v))
    r[v.argsort(kind="stable")] = np.arange(1, len(v) + 1)
    return (r[: len(p)].sum() - len(p) * (len(p) + 1) / 2) / len(p) / len(n)


print("measure,model,ranked right,early caught,normal flagged")
for peak in (False, True):
    rows = []
    for j in range(2, d.shape[1]):  # column 2 is the linear model
        f = surprise(abs(d[:, j] - y), peak)
        limit, ok = 1.1 * f[calm].max(), test & ~np.isnan(f)
        early, normal = f[ok & (mark == "V")], f[ok & (mark == "N")]
        rows.append((ranked(early, normal), (early > limit).mean(), (normal > limit).mean()))
    rows, name = np.array(rows), "peak" if peak else "average"
    for label, v in (("linear", rows[0]), ("reservoir median", np.median(rows[1:], 0)),
                     ("reservoir lowest", rows[1:].min(0)), ("reservoir highest", rows[1:].max(0))):
        print(name, label, *(f"{x:.4f}" for x in v), sep=",")

gap = np.diff(s)
early = np.array([False] + [i > 3 and gap[i] < 0.8 * np.median(gap[max(0, i - 10) : i]) for i in range(len(gap))])
print("gap under 80% of usual,rule,", *(f",{(early & test & (mark == m)).sum() / (test & (mark == m)).sum():.4f}" for m in "VN"), sep="")
