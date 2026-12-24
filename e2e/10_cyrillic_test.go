package e2e

import (
	"testing"

	"github.com/mxschmitt/playwright-go"
)

// Cyrillic reaches the entry through a workaround of ours, next to the
// driver's own path for ASCII (web-ui/internal/fixes/keyboard_wasm.go), so two
// things can break: the letters get lost, or they overtake the latin ones
// around them. The second only happens to keys pressed while the draw loop is
// waiting for a frame, hence the bursts: that is how a browser that is falling
// behind delivers the keyboard.
//
// The keys are dispatched on the document rather than sent through
// page.Keyboard(): Playwright has no key for a letter outside the US layout and
// inserts it as text, with no keydown for the app to see.
func TestCyrillicTyping(t *testing.T) {
	a := newApp(t)

	// The field is read back by copying it. The app looks writeText up on
	// navigator.clipboard, which only exists on a secure origin - localhost is.
	must(t, a.page.AddInitScript(playwright.Script{Content: new(`
		window.copied = null;
		if (window.Clipboard) {
			Clipboard.prototype.writeText = (text) => { window.copied = text; return Promise.resolve(); };
		}`)}))
	a.start()
	if secure, err := a.page.Evaluate(`() => window.isSecureContext`); err != nil || secure != true {
		t.Skipf("needs a secure origin to read the field back (secure = %v, err = %v)", secure, err)
	}

	a.click(130, 143)
	a.click(380, 205)

	const (
		alphabet = "Съешь ещё этих мягких французских булок, да выпей чаю. ЁЖИК ЩЪЫЭЮЯ"
		mixed    = "aйbцcуdкeеfнgгhшiщjзkхlъmфnыoвpаqпrрsоtлuдvжwэxяyчzс"
	)

	if got := a.typeKeys(alphabet, 1); got != alphabet {
		t.Errorf("typed %q, the field has %q", alphabet, got)
	}
	a.shot("17-cyrillic")

	// Whether a burst meets the waiting loop is a matter of timing, so one
	// round proves little.
	for round := range 8 {
		if got := a.typeKeys(mixed, 4); got != mixed {
			t.Errorf("round %d: typed %q, the field has %q", round, mixed, got)
			break
		}
	}

	a.noPageErrors()
}

// typeKeys replaces the text of the focused entry by pressing one key per
// character, burst of them at a time, and returns what the entry then holds.
func (a *app) typeKeys(text string, burst int) string {
	a.t.Helper()
	a.press("Control+a")
	a.press("Backspace")

	_, err := a.page.Evaluate(`async ([text, burst]) => {
		const keys = [...text];
		for (let i = 0; i < keys.length; i += burst) {
			for (const key of keys.slice(i, i + burst)) {
				for (const type of ['keydown', 'keyup']) {
					document.dispatchEvent(new KeyboardEvent(type, {key, bubbles: true, cancelable: true}));
				}
			}
			await new Promise((resolve) => setTimeout(resolve, 40));
		}
	}`, []any{text, burst})
	must(a.t, err)

	// The last keys may still be queued behind a frame: copy until the whole
	// text is there, and settle for what there is if it never comes.
	var got string
	for range 10 {
		a.press("Control+a")
		a.press("Control+c")
		copied, err := a.page.Evaluate(`async () => {
			await new Promise((resolve) => setTimeout(resolve, 400));
			return window.copied;
		}`)
		must(a.t, err)
		if got, _ = copied.(string); len(got) == len(text) {
			break
		}
	}
	return got
}
