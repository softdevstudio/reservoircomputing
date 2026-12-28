// Small helpers shared by the demo pages. All the maths is in the engine.
"use strict";
const $ = (id) => document.getElementById(id);
const calm = matchMedia("(prefers-reduced-motion: reduce)").matches;

const engine = (() => {
  if (typeof WebAssembly !== "object" || typeof Worker !== "function") {
    fail("This browser can't run WebAssembly, which the demos need.");
    return { call: () => new Promise(() => {}) };
  }
  const worker = new Worker("worker.js?v={{.Version}}");
  const waiting = new Map();
  let next = 1;
  worker.onmessage = ({ data }) => {
    const w = waiting.get(data.id);
    waiting.delete(data.id);
    if (!w) return;
    if (data.error) w.no(new Error(data.error));
    else w.yes(data.out);
  };
  worker.onerror = () => fail("The engine didn't load. Reload the page to try again.");
  return {
    call: (name, args) => new Promise((yes, no) => {
      waiting.set(next, { yes, no });
      worker.postMessage({ id: next++, name, args });
    }),
  };
})();

function fail(msg) {
  const p = $("problem");
  p.textContent = msg;
  p.hidden = false;
}
function clearFail() { $("problem").hidden = true; }

// guard runs an async handler and shows its error on the page.
const guard = (f) => async (...a) => {
  try { clearFail(); await f(...a); } catch (e) {
    fail(cap(e.message));
    if (/^(Training|Measuring|Learning|Loading|Playing)/.test($("say").textContent)) $("say").textContent = "Stopped.";
  }
};
const cap = (s) => s.charAt(0).toUpperCase() + s.slice(1) + (/[.!?]$/.test(s) ? "" : ".");
const pct = (v) => (v * 100).toFixed(1).replace(/\.0$/, "") + "%";
const num = (v) => v === undefined ? "none" : v === 0 ? "0" : Math.abs(v) < 0.001 ? v.toExponential(1) : v.toPrecision(3);

// pen sizes a canvas to its box and the screen, and returns its context.
function pen(cv) {
  const r = cv.getBoundingClientRect(), d = Math.min(devicePixelRatio || 1, 2);
  const w = Math.max(1, Math.round(r.width * d)), h = Math.max(1, Math.round(r.height * d));
  if (cv.width !== w || cv.height !== h) { cv.width = w; cv.height = h; }
  const c = cv.getContext("2d");
  c.setTransform(d, 0, 0, d, 0, 0);
  c.clearRect(0, 0, r.width, r.height);
  return { c, w: r.width, h: r.height };
}
const COLOR = { ink: "#17212E", text: "#2A3544", muted: "#5F6B7A", line: "#DCE3EA", accent: "#0E7C86", warm: "#B8511F", brand: "#1F3A5F", soft: "#F4F7FA" };
