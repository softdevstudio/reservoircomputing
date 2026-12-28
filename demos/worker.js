// Runs the engine off the page's main thread.
"use strict";
importScripts("wasm_exec.js?v={{.Version}}");
const ready = (async () => {
  const go = new Go();
  const res = await fetch("reservoir.wasm?v={{.Version}}");
  if (!res.ok) throw new Error("the engine file could not be loaded (" + res.status + ")");
  const { instance } = await WebAssembly.instantiate(await res.arrayBuffer(), go.importObject);
  go.run(instance);
})();
onmessage = async ({ data: { id, name, args } }) => {
  try {
    await ready;
    if (name === "frame") {
      const b = reservoirFrame();
      postMessage({ id, out: new Float32Array(b.buffer) }, [b.buffer]);
      return;
    }
    const r = reservoirCall(name, JSON.stringify(args || {}));
    if (r.error) throw new Error(r.error);
    postMessage({ id, out: JSON.parse(r.json) });
  } catch (e) {
    postMessage({ id, error: e.message || String(e) });
  }
};
