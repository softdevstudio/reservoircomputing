//go:build js && wasm

// Command wasm is the engine for the browser demos. It adds two functions to the
// page: reservoirCall(name, json) and reservoirFrame().
package main

import (
	"syscall/js"
	"unsafe"

	"github.com/softdevstudio/reservoircomputing/internal/demo"
)

func main() {
	s := &demo.Session{}
	js.Global().Set("reservoirCall", js.FuncOf(func(_ js.Value, a []js.Value) any {
		if len(a) != 2 || a[0].Type() != js.TypeString || a[1].Type() != js.TypeString {
			return map[string]any{"error": "reservoirCall needs a name and a JSON string"}
		}
		out, err := s.Call(a[0].String(), []byte(a[1].String()))
		if err != nil {
			return map[string]any{"error": err.Error()}
		}
		return map[string]any{"json": string(out)}
	}))
	js.Global().Set("reservoirFrame", js.FuncOf(func(js.Value, []js.Value) any {
		f := s.Frame()
		b := js.Global().Get("Uint8Array").New(len(f) * 4)
		if len(f) > 0 {
			js.CopyBytesToJS(b, unsafe.Slice((*byte)(unsafe.Pointer(&f[0])), len(f)*4))
		}
		return b
	}))
	select {}
}
