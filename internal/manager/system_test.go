package manager

import (
	"errors"
	"path/filepath"
	"testing"

	"amneziawg-web-ui/internal/awg"
	"amneziawg-web-ui/internal/awg/awgtest"
	"amneziawg-web-ui/internal/config"
	"amneziawg-web-ui/internal/store"
	"amneziawg-web-ui/internal/wgconf"
	"amneziawg-web-ui/web-ui/api"
)

// A saved key wins even when empty (an empty I1 means off); a key never saved,
// and a stray key, leave the shipped five-key set in place.
func TestDefaultISettingsLayersSavedOverShipped(t *testing.T) {
	m, _ := newTestManager(t)
	if got := m.DefaultISettings()["i1"]; got != wgconf.DefaultI1 {
		t.Errorf("with nothing saved i1 = %q, want the shipped value", got)
	}

	m.mu.Lock()
	m.cfg.DefaultISettings = api.ISettings{"i1": "<b 0xaabb>", "i6": "stray"}
	m.mu.Unlock()
	got := m.DefaultISettings()
	if got["i1"] != "<b 0xaabb>" || len(got) != 5 {
		t.Errorf("with a saved i1: %v, want the five I1-I5 keys and the saved value", got)
	}

	m.mu.Lock()
	m.cfg.DefaultISettings = api.ISettings{"i1": ""}
	m.mu.Unlock()
	if got := m.DefaultISettings()["i1"]; got != "" {
		t.Errorf("with a saved empty i1 = %q, want empty", got)
	}
}

// PUT saves all five fields as sent, including blanks; the shared rules reject
// a bad value without changing anything; DELETE restores the shipped defaults.
func TestSaveAndClearDefaultISettings(t *testing.T) {
	path := filepath.Join(t.TempDir(), "web_config.json")
	st := store.New(path)
	settings := config.Settings{ConfigFile: path}
	m := New(settings, st, awg.New(awgtest.New()))

	got, err := m.UpdateDefaultISettings(api.ISettings{
		"i1": "", "i2": "<r 20>", "i3": "", "i4": "", "i5": "",
	})
	if err != nil {
		t.Fatal(err)
	}
	if got["i1"] != "" || got["i2"] != "<r 20>" {
		t.Fatalf("after save: %v", got)
	}

	saved := st.Load().DefaultISettings
	if len(saved) != 5 || saved["i1"] != "" {
		t.Errorf("saved set = %v, want all five keys with an empty i1", saved)
	}
	if got := New(settings, st, awg.New(awgtest.New())).DefaultISettings(); got["i1"] != "" || got["i2"] != "<r 20>" {
		t.Errorf("after restart: %v", got)
	}

	if _, err := m.UpdateDefaultISettings(api.ISettings{"i1": "<b 0xabc>"}); !errors.Is(err, ErrInvalid) {
		t.Errorf("bad value: want ErrInvalid, got %v", err)
	}
	if got := m.DefaultISettings(); got["i1"] != "" || got["i2"] != "<r 20>" {
		t.Errorf("after rejection: %v, want the saved set untouched", got)
	}

	if _, err := m.ClearDefaultISettings(); err != nil {
		t.Fatal(err)
	}
	if got := m.DefaultISettings()["i1"]; got != wgconf.DefaultI1 {
		t.Errorf("after clear i1 = %q, want the shipped value", got)
	}
	if saved := st.Load().DefaultISettings; len(saved) != 0 {
		t.Errorf("saved set after clear = %v", saved)
	}
	if _, err := m.ClearDefaultISettings(); err != nil {
		t.Errorf("second clear: %v", err)
	}
}

// Client confirm keeps its own rule: a non-empty client value overrides the
// standard, while a blank one leaves the standard's value in place.
func TestAddClientOverridesTheStandard(t *testing.T) {
	m, _ := newTestManager(t)
	if _, err := m.UpdateDefaultISettings(api.ISettings{"i1": "<b 0xaabb>", "i2": "<r 20>"}); err != nil {
		t.Fatal(err)
	}

	client, _, err := m.AddClient("s1", api.AddClientRequest{
		Name: "bob", ApplyISettings: true,
		ISettings: api.ISettings{"i1": "<b 0xccdd>", "i2": ""},
	})
	if err != nil {
		t.Fatal(err)
	}
	if client.ISettings["i1"] != "<b 0xccdd>" {
		t.Errorf("i1 = %q, want bob's own value", client.ISettings["i1"])
	}
	if client.ISettings["i2"] != "<r 20>" {
		t.Errorf("i2 = %q, want the standard's value: a blank client field holds no opinion", client.ISettings["i2"])
	}
}

// A new client's base is the same effective set GET and ServerInfo report:
// a saved empty I1 gives the new client an empty I1 too, and clearing the
// standard brings the shipped one back for clients created afterwards.
func TestNewClientBaseKeepsAnEmptyStandardI1(t *testing.T) {
	m, _ := newTestManager(t)
	if _, err := m.UpdateDefaultISettings(api.ISettings{
		"i1": "", "i2": "<r 20>", "i3": "", "i4": "", "i5": "",
	}); err != nil {
		t.Fatal(err)
	}

	client, _, err := m.AddClient("s1", api.AddClientRequest{Name: "alice", ApplyISettings: true})
	if err != nil {
		t.Fatal(err)
	}
	standard := m.DefaultISettings()
	if standard["i1"] != "" || client.ISettings["i1"] != "" {
		t.Errorf("standard i1 = %q, client i1 = %q, want both empty", standard["i1"], client.ISettings["i1"])
	}
	if client.ISettings["i2"] != standard["i2"] {
		t.Errorf("client i2 = %q, want the standard's %q", client.ISettings["i2"], standard["i2"])
	}

	own, _, err := m.AddClient("s1", api.AddClientRequest{
		Name: "bob", ApplyISettings: true,
		ISettings: api.ISettings{"i2": "<r 30>"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if own.ISettings["i1"] != "" || own.ISettings["i2"] != "<r 30>" {
		t.Errorf("bob = %v, want the standard's empty i1 and his own i2", own.ISettings)
	}

	if _, err := m.ClearDefaultISettings(); err != nil {
		t.Fatal(err)
	}
	fresh, _, err := m.AddClient("s1", api.AddClientRequest{Name: "carol", ApplyISettings: true})
	if err != nil {
		t.Fatal(err)
	}
	if fresh.ISettings["i1"] != wgconf.DefaultI1 || fresh.ISettings["i1"] != m.DefaultISettings()["i1"] {
		t.Errorf("after clear: client i1 = %q, want the shipped %q", fresh.ISettings["i1"], wgconf.DefaultI1)
	}
}
