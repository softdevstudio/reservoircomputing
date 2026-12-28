"""Runs a saved reservoir model without the reservoir library or any other.

    python3 run_model.py model.json data.csv
"""
import csv, json, math, sys


def run(m, rows):
    c, w, a = m["settings"], m["w"], m["settings"]["leakRate"]
    x = [0.0] * c["units"]
    for row in rows:
        u = [(v - k) / s for v, k, s in zip(row, m["inputScaling"]["mean"], m["inputScaling"]["scale"])]
        new = []
        for i in range(c["units"]):
            s = m["bias"][i]
            s += sum(m["win"][i * c["inputs"] + j] * v for j, v in enumerate(u))
            for k in range(w["rowStart"][i], w["rowStart"][i + 1]):
                s += w["values"][k] * x[w["columns"][k]]
            new.append((1 - a) * x[i] + a * math.tanh(s))
        x = new
        f = x + ([v * v for v in x] if c["squares"] else []) + (u if c["passInput"] else [])
        y = [b + sum(p * q for p, q in zip(wt, f)) for wt, b in zip(m["readout"]["weights"], m["readout"]["intercept"])]
        yield [v * s + k for v, k, s in zip(y, m["outputScaling"]["mean"], m["outputScaling"]["scale"])]


if __name__ == "__main__":
    model = json.load(open(sys.argv[1]))
    data = list(csv.DictReader(open(sys.argv[2], encoding="utf-8-sig")))
    print(",".join(model["outputNames"]))
    for out in run(model, [[float(r[n]) for n in model["inputNames"]] for r in data]):
        print(",".join(map(repr, out)))
