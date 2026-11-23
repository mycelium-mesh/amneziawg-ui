package serverdialogs

import (
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"fyne.io/fyne/v2/test"

	"amneziawg-web-ui/web-ui/api"
	"amneziawg-web-ui/web-ui/internal/ui/widgets"
)

func TestMain(m *testing.M) {
	// Widgets build against the theme; the test driver needs no display.
	test.NewApp()
	os.Exit(m.Run())
}

// The endpoint editor decides what "Save" sends against the snapshot the card
// rendered the dialog from. A re-render racing behind the dialog can leave
// that snapshot stale, and judging against it read a confirmed clear as
// "nothing changed" (snapshot "", typed "") and closed the dialog without
// sending - the edit was dropped in silence. The rule is now "always send
// after validation": validation, not snapshot equality, is the only gate.
// These cases pin it from both sides - what must go out, what must not - on a
// counted stub. "The dialog closes" is the bool the confirm callback reports,
// the contract dialogs.ShowForm acts on.

// saveStub stands in for the backend with every call counted.
type saveStub struct {
	mu      sync.Mutex
	updates []sent
	sentCh  chan sent
}

// sent is one UpdateServerEndpoint call.
type sent struct{ serverID, endpoint string }

func newSaveStub() *saveStub {
	return &saveStub{sentCh: make(chan sent, 1)}
}

func (s *saveStub) UpdateServerEndpoint(serverID, endpoint string) error {
	got := sent{serverID, endpoint}
	s.mu.Lock()
	s.updates = append(s.updates, got)
	s.mu.Unlock()
	select {
	case s.sentCh <- got:
	default:
	}
	return nil
}

func (s *saveStub) sentSoFar() []sent {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]sent(nil), s.updates...)
}

// notifyStub records what the dialog would have told the operator.
type notifyStub struct {
	mu   sync.Mutex
	ok   []string
	fail []error
}

func (n *notifyStub) OK(message string) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.ok = append(n.ok, message)
}

func (n *notifyStub) Warn(message string) {} // this dialog never warns

func (n *notifyStub) Fail(err error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.fail = append(n.fail, err)
}

func (n *notifyStub) successes() []string {
	n.mu.Lock()
	defer n.mu.Unlock()
	return append([]string(nil), n.ok...)
}

func (n *notifyStub) failures() []error {
	n.mu.Lock()
	defer n.mu.Unlock()
	return append([]error(nil), n.fail...)
}

// reloadStub counts the "fetch the server list again" hook.
type reloadStub struct {
	mu sync.Mutex
	n  int
}

func (r *reloadStub) call() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.n++
}

func (r *reloadStub) calls() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.n
}

// confirm plays "Save" in the endpoint editor: the entry gets the typed text
// and the returned bool is what the dialog acts on - true closes it, false
// leaves it open over the input.
func confirm(t *testing.T, stub *saveStub, notes *notifyStub, reload *reloadStub, srv api.Server, typed string) bool {
	t.Helper()
	endpoint := widgets.NewEntry()
	endpoint.SetText(typed)
	return endpointConfirm(stub, notes, reload.call, srv, endpoint)()
}

// waitSent reports what the save sent, or fails when nothing went out.
func waitSent(t *testing.T, stub *saveStub) sent {
	t.Helper()
	select {
	case got := <-stub.sentCh:
		return got
	case <-time.After(5 * time.Second):
		t.Fatal("nothing was sent, want UpdateServerEndpoint to be called")
		return sent{}
	}
}

// waitFor gives the save goroutine a moment to finish the work after its
// send - the notification and the reload happen past the call itself.
func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

// The defect this pins: the typed value equals the snapshot the dialog was
// rendered from, so the old "nothing changed, nothing to send" rule dropped
// the save in silence - the dialog closed over an edit that never went out.
// The stale-clear case is the one the e2e clear step tripped on: a card still
// showing Endpoint "" makes a confirmed clear look like a no-op.
func TestEndpointSaveSendsWhenTheTypedValueMatchesTheSnapshot(t *testing.T) {
	cases := []struct {
		name     string
		snapshot string // what the card rendered the dialog from
		typed    string
	}{
		{"stale clear", "", ""},
		{"value equal to the snapshot", "vpn.example.com", "vpn.example.com"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			stub := newSaveStub()
			notes := &notifyStub{}
			reload := &reloadStub{}

			if !confirm(t, stub, notes, reload, api.Server{ID: "srv-1", Endpoint: c.snapshot}, c.typed) {
				t.Error("the dialog should close: the save was accepted")
			}
			if got := waitSent(t, stub); got != (sent{"srv-1", c.typed}) {
				t.Errorf("sent %v, want the typed value %q for srv-1", got, c.typed)
			}
			// The accepted cost of the rule: a save that truly changed
			// nothing still reports success and re-renders.
			waitFor(t, "the success notification", func() bool { return len(notes.successes()) == 1 })
			waitFor(t, "the reload hook", func() bool { return reload.calls() == 1 })
		})
	}
}

// The normal path is unchanged: a value that differs from the snapshot is
// validated, sent, reported, and followed by a reload.
func TestEndpointSaveSendsAChangedValue(t *testing.T) {
	stub := newSaveStub()
	notes := &notifyStub{}
	reload := &reloadStub{}
	srv := api.Server{ID: "srv-1", Endpoint: "old.example.com"}

	if !confirm(t, stub, notes, reload, srv, "new.example.com") {
		t.Fatal("the dialog should close on a save that went out")
	}
	if got := waitSent(t, stub); got != (sent{"srv-1", "new.example.com"}) {
		t.Errorf("sent %v, want the typed value for srv-1", got)
	}
	waitFor(t, "the success notification", func() bool { return len(notes.successes()) == 1 })
	waitFor(t, "the reload hook", func() bool { return reload.calls() == 1 })
}

// Validation is the only gate: a space fails api.ValidateEndpoint, the
// problem is reported, the dialog stays open over the mistake - and no
// request goes out, because validation runs before the goroutine starts.
func TestEndpointSaveRejectsAnInvalidEndpointWithoutSending(t *testing.T) {
	stub := newSaveStub()
	notes := &notifyStub{}
	reload := &reloadStub{}
	srv := api.Server{ID: "srv-1", Endpoint: "old.example.com"}

	if confirm(t, stub, notes, reload, srv, "bad host") {
		t.Error("the dialog must stay open over a value that does not validate")
	}
	fails := notes.failures()
	if len(fails) != 1 || !strings.Contains(fails[0].Error(), "IP address or a hostname") {
		t.Errorf("want the validation problem reported once, got %v", fails)
	}
	if got := stub.sentSoFar(); len(got) != 0 {
		t.Errorf("UpdateServerEndpoint was called %v, want none", got)
	}
	if reload.calls() != 0 {
		t.Errorf("reload called %d times, want 0", reload.calls())
	}
}
