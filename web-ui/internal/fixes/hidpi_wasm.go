//go:build js && wasm

package fixes

import (
	"math"
	"syscall/js"
)

// installHiDPICanvas works around fyne's wasm driver rasterising text at
// window.devicePixelRatio with no supersampling: at 1x each glyph pixel lands on
// one screen pixel and labels look jagged, while a 2x canvas downsampled by the
// browser is smooth. The override reports the live ratio raised to at least 2,
// rounded up to one decimal (fyne's scale grid). Layout and clicks are unchanged
// because glfw-js multiplies client coordinates by the same property.
//
// Remove once fyne's wasm painter rasterises text convincingly at 1x.
func installHiDPICanvas() {
	window := js.Global()
	object := window.Get("Object")
	reflect := window.Get("Reflect")

	// The ratio is an accessor on window in current engines, inherited from
	// Window.prototype in older ones: take the first callable getter found.
	original := js.Undefined()
	for _, holder := range []js.Value{window, window.Get("Window").Get("prototype")} {
		desc := object.Call("getOwnPropertyDescriptor", holder, "devicePixelRatio")
		if desc.Type() != js.TypeObject {
			continue
		}
		if getter := desc.Get("get"); getter.Type() == js.TypeFunction {
			original = getter
			break
		}
	}

	// Reflect.apply passes window as the getter's receiver, which a WebIDL
	// getter requires; Value.Invoke would pass undefined and throw. The Func is
	// never released: the override calls it for the app's lifetime.
	scaled := js.FuncOf(func(js.Value, []js.Value) any {
		ratio := 1.0
		if original.Type() == js.TypeFunction {
			if v := reflect.Call("apply", original, window, js.ValueOf([]any{})); v.Type() == js.TypeNumber {
				ratio = v.Float()
			}
		}
		if math.IsNaN(ratio) || math.IsInf(ratio, 0) {
			ratio = 1
		}
		if ratio = math.Ceil(ratio*10) / 10; ratio < 2 {
			return 2.0
		}
		return ratio
	})

	// A non-configurable property makes defineProperty throw; leave it alone
	// rather than take the app down.
	func() {
		defer func() { recover() }()
		descriptor := js.ValueOf(map[string]any{"get": scaled.Value, "configurable": true})
		object.Call("defineProperty", window, "devicePixelRatio", descriptor)
	}()
}
