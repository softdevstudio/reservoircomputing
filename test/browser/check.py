"""Drives every demo page in Chromium. Needs playwright.

    scripts/build-demos.sh && python3 test/browser/check.py [screenshot folder]

Fails on console errors, outside requests, sideways scrolling or wrong results.
"""
import functools, http.server, json, os, re, sys, tempfile, threading, shutil, subprocess

from playwright.sync_api import sync_playwright

root = os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__))))
shots = sys.argv[1] if len(sys.argv) > 1 else None
site = tempfile.mkdtemp()
shutil.copytree(os.path.join(root, "dist", "demos"), os.path.join(site, "demos"))


class Quiet(http.server.SimpleHTTPRequestHandler):
    def log_message(self, *a):
        pass


srv = http.server.ThreadingHTTPServer(("127.0.0.1", 0), functools.partial(Quiet, directory=site))
threading.Thread(target=srv.serve_forever, daemon=True).start()
base = f"http://127.0.0.1:{srv.server_port}/demos/"
problems = []


def expect(ok, what):
    print(("ok    " if ok else "FAIL  ") + what)
    if not ok:
        problems.append(what)


def number(page, sel):
    return float(page.inner_text(sel).rstrip("%"))


def wait_text(page, sel, pattern, timeout=60000):
    page.wait_for_function("([s, p]) => new RegExp(p).test(document.querySelector(s).textContent)", arg=[sel, pattern], timeout=timeout)


def bucket(page, touch):
    wait_text(page, "#say", "Take 1 of 3")

    def tap(gaps):
        # Timed inside the page, so the driver's own delays don't distort it.
        page.evaluate("""async (gaps) => {
          const el = document.getElementById('water');
          const hit = () => el.dispatchEvent(new PointerEvent('pointerdown', { bubbles: true, cancelable: true }));
          hit();
          for (const g of gaps) { await new Promise(r => setTimeout(r, g)); hit(); }
        }""", gaps)

    for k, g in (("A", [250, 500, 250]), ("B", [500, 250, 250])):
        for i in range(3):
            wait_text(page, "#say", ("hythm A" if k == "A" else "B") + r".*[Tt]ake %d of 3" % (i + 1))
            tap(g)
    wait_text(page, "#say", "^Learned")
    expect(number(page, "#sWater") > 95, f"bucket: {page.inner_text('#sWater')} from ripples, {page.inner_text('#sLast')} from the last gap, {page.inner_text('#sGaps')} from the gap list")
    expect(number(page, "#sLast") < 62, "bucket: the last gap alone is close to chance")
    tap([260, 510, 245])
    wait_text(page, "#say", "That was|Not sure")
    expect(page.inner_text("#say") == "That was A.", "bucket: names a fresh A")
    page.click("#playB")
    wait_text(page, "#guesses", "of 1")
    expect("1 of 1" in page.inner_text("#guesses"), "bucket: names a played B")
    page.click("#again")
    page.evaluate("() => { document.getElementById('ready').click(); document.getElementById('again').click(); }")
    page.wait_for_timeout(1500)
    expect("Take 1 of 3" in page.inner_text("#say") and page.is_disabled("#playA"), "bucket: starting over while it learns sticks")
    page.keyboard.press("Enter")
    page.wait_for_timeout(300)
    page.keyboard.press("Space")
    wait_text(page, "#say", "take 2 of 3")
    page.keyboard.press("Space")
    wait_text(page, "#say", "One tap isn't a rhythm")
    expect(True, "bucket: space bar taps, and a single tap is explained")
    page.click("#ready")
    wait_text(page, "#say", "Learned: A")
    # Long gaps must survive being played back, and a visitor can break in.
    page.evaluate("() => { takes = { A: [[1050, 300]], B: [[300, 1050]] }; return learn(); }")
    page.evaluate("() => { right = asked = 0; Math.random = () => 0.99; }")
    page.click("#playB")
    wait_text(page, "#guesses", "1 of 1")
    page.click("#playA")
    page.wait_for_timeout(400)
    page.click("#water")
    expect(page.evaluate("() => taps.length") == 1, "bucket: long gaps play back whole, and a visitor's tap takes over")


def inside(page, touch):
    wait_text(page, "#gap", r"\d")
    zones = {}
    for v in ("0", "1", "3"):
        page.evaluate("v => { const r = document.getElementById('radius'); r.value = v; r.dispatchEvent(new Event('input')); }", v)
        page.wait_for_timeout(1500)
        zones[v] = page.inner_text("#say").split(".")[0], page.inner_text("#mem"), page.inner_text("#gap")
    print("      ", zones)
    expect(zones["0"][0] == "Forgets" and zones["1"][0] == "Useful" and zones["3"][0] == "Chaotic", "inside: the three zones")
    expect(float(zones["0"][2]) == 0 and float(zones["3"][2]) > 0.1, "inside: copies meet when weak, stay apart when chaotic")
    page.evaluate("() => { const r = document.getElementById('radius'); r.value = 0.9; r.dispatchEvent(new Event('input')); }")
    page.click("#scatter")
    page.wait_for_timeout(500)


def chaos(page, touch):
    wait_text(page, "#say", "Ready")
    page.click("#go")
    wait_text(page, "#say", "Now running alone")
    for i in range(1, 3):
        page.click("#go")
        wait_text(page, "#medL", "your %d run" % (i + 1))
    r, l = number(page, "#sRes"), number(page, "#sLin")
    expect(r > l, f"chaos: reservoir {r}, linear {l} Lyapunov times")
    expect(number(page, "#sBest") >= number(page, "#sMed"), "chaos: a skipped run still counts, best is at least the median")


def data(page, touch):
    wait_text(page, "#say", "Ready")
    page.click("#sample")
    page.wait_for_selector("#result:not([hidden])", timeout=60000)
    print("      ", page.inner_text("#say"), "|", page.inner_text("#odd"))
    odd = page.inner_text("#odd")
    expect("row 641" in odd, "data: finds the planted dip")
    with page.expect_download() as d:
        page.click("#save")
    path = os.path.join(site, "model.json")
    d.value.save_as(path)
    # The downloaded model, run by the command-line tool and by plain Python,
    # must repeat what the page predicted.
    shown = page.evaluate("() => ({ csv, predicted: got.predicted })")
    csv_path = os.path.join(site, "data.csv")
    open(csv_path, "w").write(shown["csv"])
    cli = subprocess.run(["go", "run", "./cmd/reservoir", "run", path, csv_path], cwd=root, capture_output=True, text=True, check=True).stdout
    py = subprocess.run([sys.executable, "test/crosscheck/run_model.py", path, csv_path], cwd=root, capture_output=True, text=True, check=True).stdout
    for who, out in (("command-line tool", cli), ("plain Python", py)):
        worst = max(abs(float(a) - b[0]) for a, b in zip(out.split("\n")[1:], shown["predicted"]))
        expect(worst < 1e-9, f"data: downloaded model in the {who} differs by at most {worst:.1g}")
    page.set_input_files("#file", files=[{"name": "bad.csv", "mimeType": "text/csv", "buffer": b"a,b\nx,y\n"}])
    wait_text(page, "#problem", "No column")
    expect("can't be used" in page.inner_text("#say") and not page.is_visible("#result"), "data: a bad file clears the old result")
    expect(True, "data: a file without numbers is explained")
    page.set_input_files("#file", files=[{"name": "short.csv", "mimeType": "text/csv", "buffer": b"v\n1\n2\n3\n"}])
    wait_text(page, "#say", "Pick a column")
    page.click("#go")
    wait_text(page, "#problem", "too few")
    expect(True, "data: a file that's too short is explained")
    page.click("#sample")
    page.wait_for_selector("#result:not([hidden])", timeout=60000)


with sync_playwright() as p:
    b = p.chromium.launch()
    for label, view in (("desktop", {"width": 1280, "height": 900}), ("phone", {"width": 360, "height": 740})):
        for name, act in (("index", None), ("bucket", bucket), ("inside", inside), ("chaos", chaos), ("data", data)):
            print(f"{label} {name}")
            page = b.new_page(viewport=view, has_touch=label == "phone")
            page.on("console", lambda m: m.type in ("error", "warning") and problems.append(f"{name}: console {m.text}"))
            page.on("pageerror", lambda e: problems.append(f"{name}: {e}"))
            page.on("request", lambda r: r.url.startswith((base, "blob:", "data:")) or problems.append(f"{name}: outside request {r.url}"))
            page.goto(base + name + ".html")
            if act:
                act(page, label == "phone")
            over = page.evaluate("() => document.documentElement.scrollWidth - innerWidth")
            expect(over <= 0, f"no sideways scrolling ({over})")
            if shots:
                page.screenshot(path=os.path.join(shots, f"{label}-{name}.png"), full_page=True)
            page.close()
    page = b.new_page(reduced_motion="reduce")
    page.goto(base + "chaos.html")
    wait_text(page, "#say", "Ready")
    page.click("#go")
    wait_text(page, "#medL", "your 1 run")
    expect(True, "reduced motion: chaos shows the finished run")
    b.close()
print("\n".join(problems) if problems else "all browser checks passed")
sys.exit(bool(problems))
