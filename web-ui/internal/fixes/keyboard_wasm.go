//go:build js && wasm

package fixes

import (
	"syscall/js"
	"unicode/utf8"

	"fyne.io/fyne/v2"
)

// installNonASCIIKeyboard fixes typing non-ASCII characters (Cyrillic and the
// like) into any of the entry fields on this page.
//
// github.com/fyne-io/glfw-js@v0.4.0 (browser_wasm.go, the "keydown" handler)
// tells the control keys ("Enter", "ArrowLeft", ...) apart from the printable
// ones by the length of KeyboardEvent.key in BYTES:
//
//	keyStr := ke.Get("key").String()
//	if len(keyStr) == 1 { ... go w.charCallback(w, []rune(keyStr)[0]) }
//
// js.Value.String() returns UTF-8, so "a" (1 byte) gets through while "й"
// (2 bytes), "é" or "€" do not: charCallback is never called and the rune
// never reaches fyne.Focusable.TypedRune. Only the wasm driver is affected.
//
// The workaround is a second "keydown" listener on the document - glfw-js
// calls preventDefault but not stopPropagation, so the event still reaches us
// - delivering exactly the runes glfw-js dropped: ASCII is left alone, or we
// would get every latin character twice. Delivery takes the same route as the
// driver's own charInput (window_wasm.go, fyne v2.8.5): a goroutine per event
// that queues the rune on the main loop and waits for it. Typing it straight
// from the goroutine would overtake the ASCII runes still in that queue, and a
// mixed "hш" would come out as "шh". The wait must stay off the event handler
// itself: blocking there blocks the browser's event loop, and with it the
// animation frame the main loop may be waiting for.
//
// Remove once upstream checks utf8.RuneCountInString instead.
func installNonASCIIKeyboard() {
	js.Global().Get("document").Call("addEventListener", "keydown", js.FuncOf(func(_ js.Value, args []js.Value) any {
		if len(args) == 0 {
			return nil
		}
		event := args[0]

		// Ctrl/Alt/Meta mean a shortcut rather than text input (glfw-js does
		// not call charCallback for those either).
		if event.Get("ctrlKey").Bool() || event.Get("altKey").Bool() || event.Get("metaKey").Bool() {
			return nil
		}

		key := event.Get("key").String()
		r, size := utf8.DecodeRuneInString(key)
		switch {
		case r == utf8.RuneError, size < 2:
			return nil // ASCII - glfw-js already delivered it
		case size != len(key):
			return nil // a multi-character key name ("Enter", "Shift", ...)
		}

		go fyne.DoAndWait(func() { typeRune(r) })
		return nil
	}))
}

// typeRune repeats what the driver's (*window).processCharInput does: the rune
// goes to the focused widget, or to the canvas handler when nothing is focused.
func typeRune(r rune) {
	a := fyne.CurrentApp()
	if a == nil {
		return
	}

	for _, w := range a.Driver().AllWindows() {
		c := w.Canvas()
		if c == nil {
			continue
		}
		if focused := c.Focused(); focused != nil {
			focused.TypedRune(r)
			return
		}
		if onRune := c.OnTypedRune(); onRune != nil {
			onRune(r)
			return
		}
	}
}
