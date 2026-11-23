package e2e

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"amneziawg-web-ui/web-ui/api"
)

// The HiDPI fix raises window.devicePixelRatio to at least 2 so the canvas
// rasterises above the layout, while layout stays in CSS pixels and glfw-js
// multiplies click coordinates by the same overridden property. Every test in
// this suite clicks by coordinate, so the clicks must keep landing on the
// widget they aim at at true device pixel ratios other than 1 - the rest of
// the suite only ever exercises 1.
//
// The probe is the endpoint dialog 07 runs at a ratio of 1: opened, filled
// and saved purely by coordinate, with the REST API - not the canvas, which
// shows nothing selectable - as the oracle. A click that drifts off its
// widget never writes the endpoint, and the wait for it times out.
func TestMouseCoordinateConsistencyAcrossDevicePixelRatios(t *testing.T) {
	servers := getJSON[[]api.Server](t, "/api/servers")
	if len(servers) == 0 {
		t.Fatal("TestCreateServer must run first")
	}
	server := servers[0]
	if endpoint := serverEndpoint(t, server.ID); endpoint != "" {
		t.Fatalf("endpoint = %q, want it empty before the test", endpoint)
	}

	for _, dpr := range []float64{1, 1.25, 2} {
		t.Run(fmt.Sprintf("dpr=%g", dpr), func(t *testing.T) {
			// A subtest that died before its own clear can leave the
			// endpoint set; it has already reported itself, and the
			// next ratio must still start from the suite's state.
			clearEndpointIfSet(t, server.ID)

			a := newAppAtDPR(t, dpr)

			// The context's true ratio, read on the blank page before
			// the bundle loads and overrides it: the emulation set on
			// the context is really in effect.
			if native := devicePixelRatio(t, a); native != dpr {
				t.Fatalf("true devicePixelRatio = %v, want %v", native, dpr)
			}

			a.start()

			// After boot the override holds the ratio at at least 2.
			// At a true 1.25 the native value would be 1.25, so this
			// pins that the clicks below run under the override.
			if overridden := devicePixelRatio(t, a); overridden < 2 {
				t.Fatalf("window.devicePixelRatio = %v after boot, want >= 2 (the HiDPI override)", overridden)
			}

			// One endpoint per ratio: a value left behind by a failed
			// subtest can never satisfy the next one's wait.
			endpoint := "dpr" + strings.ReplaceAll(fmt.Sprintf("%g", dpr), ".", "p") + ".example.com"

			// The flow 07 runs at a ratio of 1: open the dialog, focus
			// the field, type, save - every step a coordinate click.
			a.click(endpointButtonX, cardActionsY)
			time.Sleep(1500 * time.Millisecond)
			a.shot(fmt.Sprintf("dpr-%g-dialog", dpr))
			a.click(endpointFieldX, endpointFieldY)
			a.typeText(endpoint)
			a.shot(fmt.Sprintf("dpr-%g-typed", dpr))
			a.click(dialogSaveX, dialogSaveY)

			eventually(t, 30*time.Second, fmt.Sprintf("the clicks at dpr=%g never wrote the endpoint", dpr), func() bool {
				return serverEndpoint(t, server.ID) == endpoint
			})

			// The clear 07 makes, through the same coordinates, so the
			// state the tests after this one expect comes back through
			// the UI and not only through a repair.
			a.click(endpointButtonX, cardActionsY)
			time.Sleep(1500 * time.Millisecond)
			a.click(endpointFieldX, endpointFieldY)
			a.press("Control+a")
			a.press("Delete")
			a.click(dialogSaveX, dialogSaveY)

			eventually(t, 30*time.Second, fmt.Sprintf("the endpoint was never cleared at dpr=%g", dpr), func() bool {
				return serverEndpoint(t, server.ID) == ""
			})

			a.noPageErrors()
		})
	}

	// Whatever any subtest left behind must not reach the tests after
	// this one: the UI clear may be precisely what a regression breaks,
	// so the API the dialog's Save writes to is the safety net.
	clearEndpointIfSet(t, server.ID)
}

// devicePixelRatio reads window.devicePixelRatio in the test's page.
func devicePixelRatio(t *testing.T, a *app) float64 {
	t.Helper()
	value, err := a.page.Evaluate("window.devicePixelRatio")
	must(t, err)
	// playwright-go hands whole numbers back as int and fractions as
	// float64, so a ratio of 1 or 2 arrives as int.
	switch ratio := value.(type) {
	case float64:
		return ratio
	case int:
		return float64(ratio)
	}
	t.Fatalf("window.devicePixelRatio = %#v, want a number", value)
	return 0
}

// clearEndpointIfSet puts the endpoint back to "" through the API when a
// failed path left it set - the coordinate clicks that would normally clear
// it are exactly what may be under test.
func clearEndpointIfSet(t *testing.T, serverID string) {
	t.Helper()
	if serverEndpoint(t, serverID) == "" {
		return
	}
	putEndpoint(t, serverID, "")
}

// putEndpoint writes the endpoint through the API - the same request the
// endpoint dialog's Save button sends.
func putEndpoint(t *testing.T, serverID, endpoint string) {
	t.Helper()
	body, err := json.Marshal(map[string]string{"endpoint": endpoint})
	must(t, err)
	req, err := http.NewRequest(http.MethodPut, baseURL+"/api/servers/"+serverID+"/endpoint", bytes.NewReader(body))
	must(t, err)
	req.SetBasicAuth(user, password)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	must(t, err)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		responseBody, _ := io.ReadAll(resp.Body)
		t.Fatalf("PUT /api/servers/%s/endpoint -> %d: %s", serverID, resp.StatusCode, responseBody)
	}
}
