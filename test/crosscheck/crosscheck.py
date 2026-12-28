"""Checks the engine against outside code. Needs numpy and reservoirpy.

1. A plain Python script (run_model.py) runs a saved model and must agree with
   `reservoir run` to 1e-9.
2. ReservoirPy, given the same weights, must reach the same states to 1e-9, and
   its own ridge readout must give the same predictions to 1e-6.

Writes the ReservoirPy states and predictions to testdata/, so that `go test`
can repeat check 2 without Python.
"""
import csv, io, json, math, os, subprocess, sys, tempfile

import numpy as np
import reservoirpy as rpy
from reservoirpy.nodes import Reservoir, Ridge

rpy.set_seed(0)
here = os.path.dirname(os.path.abspath(__file__))
root = os.path.dirname(os.path.dirname(here))
sys.path.insert(0, here)
from run_model import run

tmp = tempfile.mkdtemp()
tool = os.path.join(tmp, "reservoir")
subprocess.run(["go", "build", "-o", tool, "./cmd/reservoir"], cwd=root, check=True)

rows = [(math.sin(t / 5) * math.cos(t / 17), math.sin(t / 7) ** 3) for t in range(700)]
data = os.path.join(tmp, "data.csv")
with open(data, "w") as f:
    f.write("a,b\n" + "".join(f"{a!r},{b!r}\n" for a, b in rows))
model = os.path.join(tmp, "model.json")
subprocess.run([tool, "train", data, "--target", "a,b", "--units", "50", "-o", model], check=True, stdout=subprocess.DEVNULL)
m = json.load(open(model))
out = subprocess.run([tool, "run", model, data], check=True, capture_output=True, text=True).stdout
ours = np.array([[float(v) for v in r] for r in list(csv.reader(io.StringIO(out)))[1:]])

plain = np.array(list(run(m, rows)))
d1 = np.abs(plain - ours).max()

c = m["settings"]
W = np.zeros((c["units"], c["units"]))
for i in range(c["units"]):
    for k in range(m["w"]["rowStart"][i], m["w"]["rowStart"][i + 1]):
        W[i, m["w"]["columns"][k]] = m["w"]["values"][k]
Win = np.array(m["win"]).reshape(c["units"], c["inputs"])
U = (np.array(rows) - m["inputScaling"]["mean"]) / m["inputScaling"]["scale"]
node = Reservoir(W=W, Win=Win, bias=np.array(m["bias"]), lr=c["leakRate"], activation="tanh")
X = np.asarray(node.run(U))

# The same training rows as the engine: horizon 1, after the washout.
Y = (np.array(rows)[1:] - m["outputScaling"]["mean"]) / m["outputScaling"]["scale"]
F = np.hstack([X] + ([X**2] if c["squares"] else []) + ([U] if c["passInput"] else []))
w0 = c["washout"]
ridge = Ridge(ridge=c["ridge"])
ridge.fit(F[:-1][w0:], Y[w0:])
theirs = np.asarray(ridge.run(F)) * m["outputScaling"]["scale"] + m["outputScaling"]["mean"]

# Our states, rebuilt by the plain script's rule through the saved weights.
x, S = np.zeros(c["units"]), []
for u in U:
    x = (1 - c["leakRate"]) * x + c["leakRate"] * np.tanh(Win @ u + W @ x + m["bias"])
    S.append(x)
d2 = np.abs(np.array(S) - X).max()
d3 = np.abs(theirs - ours)[w0:].max()

keep = list(range(0, 700, 100)) + [699]
os.makedirs(os.path.join(root, "reservoir", "testdata"), exist_ok=True)
with open(os.path.join(root, "reservoir", "testdata", "reservoirpy.json"), "w") as f:
    json.dump({"reservoirpy": rpy.__version__, "model": m, "inputs": rows, "rows": keep,
               "states": X[keep].tolist(), "predictions": theirs[keep].tolist()}, f)
print(f"reservoirpy {rpy.__version__}, numpy {np.__version__}")
print(f"plain Python vs reservoir run, largest difference:      {d1:.2g} (limit 1e-9)")
print(f"ReservoirPy states vs the update rule (go test repeats this with the engine): {d2:.2g} (limit 1e-9)")
print(f"ReservoirPy readout vs ours, largest difference:        {d3:.2g} (limit 1e-6)")
sys.exit(0 if d1 < 1e-9 and d2 < 1e-9 and d3 < 1e-6 else 1)
