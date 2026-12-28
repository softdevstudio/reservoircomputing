"""Downloads the public data behind the real-data posts and writes plain CSV files.

    pip install numpy wfdb
    python3 scripts/experiments/prepare.py out-folder

Writes sun.csv, power.csv and ecg106.csv (with its beat marks in ecg106-beats.csv).
"""
import csv, datetime, io, os, sys, tempfile, urllib.request

out = sys.argv[1]
os.makedirs(out, exist_ok=True)


def get(url):
    return urllib.request.urlopen(url).read()


# Zurich monthly sunspot numbers, Andrews and Herzberg (1985), Time Series Data Library.
sun = get("https://raw.githubusercontent.com/jbrownlee/Datasets/master/monthly-sunspots.csv").decode()
open(f"{out}/sun.csv", "w").write(sun.replace('"', "").strip() + "\n")

# Electricity demand in Victoria (AEMO) and Melbourne temperature, from tsibbledata.
VIC = "https://raw.githubusercontent.com/tidyverts/tsibbledata/master/data-raw/vic_elec/VIC2015/"
BASE = datetime.date(1899, 12, 30)


def hours(name, value):
    d = {}
    for r in csv.DictReader(io.StringIO(get(VIC + name).decode())):
        try:
            d.setdefault((int(r["Date"]), (int(r["Period"]) - 1) // 2), []).append(value(r))
        except ValueError:  # NA
            pass
    return {k: sum(v) / len(v) for k, v in d.items()}


demand = hours("demand.csv", lambda r: float(r["OperationalLessIndustrial"]) + float(r["Industrial"]))
temp = hours("temperature.csv", lambda r: float(r["Temp"]))
with open(f"{out}/power.csv", "w") as f:
    w = csv.writer(f)
    w.writerow(["date", "hour", "demand", "tomorrow_off", "tomorrow_temp"])
    day = (datetime.date(2013, 1, 1) - BASE).days
    while BASE + datetime.timedelta(day) < datetime.date(2015, 1, 1):
        date = BASE + datetime.timedelta(day)
        off = int((date + datetime.timedelta(1)).weekday() >= 5)
        for h in range(24):
            w.writerow([date, h, round(demand[day, h], 1), off, round(temp[day + 1, h], 2)])
        day += 1

# Record 106 of the MIT-BIH Arrhythmia Database, first lead, averaged from 360 to 120 Hz.
import wfdb

with tempfile.TemporaryDirectory() as t:
    wfdb.dl_database("mitdb", t, records=["106"], annotators=["atr"])
    rec, ann = wfdb.rdrecord(f"{t}/106"), wfdb.rdann(f"{t}/106", "atr")
mv = rec.p_signal[:, 0]
mv = mv[: len(mv) // 3 * 3].reshape(-1, 3).mean(axis=1)
with open(f"{out}/ecg106.csv", "w") as f:
    f.write("mv\n" + "".join(f"{v:.4f}\n" for v in mv))
with open(f"{out}/ecg106-beats.csv", "w") as f:
    f.write("row,mark\n" + "".join(f"{s / 3:.3f},{c}\n" for s, c in zip(ann.sample, ann.symbol) if c in "NV"))
