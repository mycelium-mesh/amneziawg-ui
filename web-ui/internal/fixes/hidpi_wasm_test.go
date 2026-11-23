//go:build js && wasm

package fixes

import (
	"fmt"
	"syscall/js"
	"testing"
)

// setupWindow gives each case a fresh Window constructor and no own
// devicePixelRatio, and restores the previous globals afterwards: the override
// is process-global, so cases must not leak into each other.
func setupWindow(t *testing.T) (window, object js.Value) {
	t.Helper()
	window = js.Global()
	object = window.Get("Object")
	prevDPR := object.Call("getOwnPropertyDescriptor", window, "devicePixelRatio")
	prevWindow := object.Call("getOwnPropertyDescriptor", window, "Window")
	t.Cleanup(func() {
		restore := func(name string, desc js.Value) {
			if desc.Type() == js.TypeObject {
				object.Call("defineProperty", window, name, desc)
				return
			}
			window.Delete(name)
		}
		restore("devicePixelRatio", prevDPR)
		restore("Window", prevWindow)
	})
	window.Delete("devicePixelRatio")
	window.Set("Window", js.FuncOf(func(js.Value, []js.Value) any { return nil }).Value)
	return window, object
}

// receiverGetter returns an accessor that answers *ratio only when it is
// invoked with window as its receiver, and 7.5 otherwise: a wrong receiver then
// fails the mapping assertion instead of passing on the fallback.
func receiverGetter(window js.Value, ratio *float64) js.Value {
	return js.FuncOf(func(this js.Value, _ []js.Value) any {
		if !this.Equal(window) {
			return 7.5
		}
		return *ratio
	}).Value
}

// defineRatio installs an own configurable accessor returning *ratio.
func defineRatio(object, window js.Value, ratio *float64) {
	object.Call("defineProperty", window, "devicePixelRatio", js.ValueOf(map[string]any{
		"get":          receiverGetter(window, ratio),
		"configurable": true,
	}))
}

func readRatio(t *testing.T, window js.Value) float64 {
	t.Helper()
	v := window.Get("devicePixelRatio")
	if v.Type() != js.TypeNumber {
		t.Fatalf("devicePixelRatio is %s, want a number", v.Type())
	}
	return v.Float()
}

func TestInstallHiDPICanvasOwnGetter(t *testing.T) {
	window, object := setupWindow(t)
	ratio := 2.05
	defineRatio(object, window, &ratio)
	installHiDPICanvas()
	if got := readRatio(t, window); got != 2.1 {
		t.Errorf("devicePixelRatio = %v, want 2.1", got)
	}
}

func TestInstallHiDPICanvasInheritedGetter(t *testing.T) {
	window, object := setupWindow(t)
	ratio := 2.05
	prototype := window.Get("Window").Get("prototype")
	object.Call("defineProperty", prototype, "devicePixelRatio", js.ValueOf(map[string]any{
		"get":          receiverGetter(window, &ratio),
		"configurable": true,
	}))
	installHiDPICanvas()
	if got := readRatio(t, window); got != 2.1 {
		t.Errorf("devicePixelRatio = %v, want 2.1", got)
	}
}

func TestInstallHiDPICanvasMapping(t *testing.T) {
	cases := []struct{ in, want float64 }{
		{1, 2},
		{1.25, 2},
		{2, 2},
		{2.05, 2.1},
	}
	for _, c := range cases {
		t.Run(fmt.Sprintf("%v", c.in), func(t *testing.T) {
			window, object := setupWindow(t)
			ratio := c.in
			defineRatio(object, window, &ratio)
			installHiDPICanvas()
			if got := readRatio(t, window); got != c.want {
				t.Errorf("devicePixelRatio = %v, want %v", got, c.want)
			}
		})
	}
}

func TestInstallHiDPICanvasFollowsLiveRatio(t *testing.T) {
	window, object := setupWindow(t)
	ratio := 1.0
	defineRatio(object, window, &ratio)
	installHiDPICanvas()
	if got := readRatio(t, window); got != 2 {
		t.Fatalf("initial devicePixelRatio = %v, want 2", got)
	}
	ratio = 2.05
	if got := readRatio(t, window); got != 2.1 {
		t.Errorf("devicePixelRatio after change = %v, want 2.1", got)
	}
}

func TestInstallHiDPICanvasWithoutGetter(t *testing.T) {
	window, _ := setupWindow(t)
	// No own property and no Window.prototype accessor.
	installHiDPICanvas()
	if got := readRatio(t, window); got != 2 {
		t.Errorf("devicePixelRatio = %v, want 2", got)
	}
}

func TestInstallHiDPICanvasDataProperty(t *testing.T) {
	window, object := setupWindow(t)
	object.Call("defineProperty", window, "devicePixelRatio", js.ValueOf(map[string]any{
		"value":        1,
		"configurable": true,
	}))
	installHiDPICanvas()
	if got := readRatio(t, window); got != 2 {
		t.Errorf("devicePixelRatio = %v, want 2", got)
	}
}

// Non-configurable is last: a property that cannot be redefined cannot be
// removed again either, so this case cannot restore the global for later tests.
func TestInstallHiDPICanvasNonConfigurable(t *testing.T) {
	window, object := setupWindow(t)
	object.Call("defineProperty", window, "devicePixelRatio", js.ValueOf(map[string]any{
		"get":          js.FuncOf(func(js.Value, []js.Value) any { return 1.0 }).Value,
		"configurable": false,
	}))
	installHiDPICanvas() // must not panic
	if got := readRatio(t, window); got != 1 {
		t.Errorf("devicePixelRatio = %v, want 1 (override refused)", got)
	}
}
