package manager

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"amneziawg-web-ui/internal/wgconf"
	"amneziawg-web-ui/web-ui/api"
)

// SystemStatus is the backend's own health: what is installed, how many
// servers and clients there are, and the defaults it started with.
func (m *Manager) SystemStatus() api.SystemStatus {
	servers := m.Servers()
	active := 0
	for _, s := range servers {
		if s.Status == "running" {
			active++
		}
	}

	return api.SystemStatus{
		AWGAvailable:  m.tools.Available(),
		PublicIP:      m.PublicIP(),
		TotalServers:  len(servers),
		TotalClients:  m.ClientCount(),
		ActiveServers: active,
		UptimeSeconds: time.Since(m.started).Seconds(),
		Timestamp:     float64(time.Now().Unix()),
		Environment: api.SystemEnvironment{
			WebUIPort:        strconv.Itoa(m.settings.WebUIPort),
			AutoStartServers: m.settings.AutoStart,
			DefaultMTU:       m.settings.DefaultMTU,
			DefaultSubnet:    m.settings.DefaultSubnet,
			DefaultPort:      m.settings.DefaultPort,
			DefaultDNS:       strings.Join(m.settings.DNSServers, ","),
		},
	}
}

// IPTablesCheck reports which of a server's firewall rules are in place.
func (m *Manager) IPTablesCheck(serverID string) (api.IptablesTest, error) {
	srv, ok := m.Server(serverID)
	if !ok {
		return api.IptablesTest{}, serverNotFound(serverID)
	}
	return api.IptablesTest{
		ServerID:      serverID,
		ServerName:    srv.Name,
		Interface:     srv.Interface,
		Subnet:        srv.Subnet,
		IptablesCheck: m.tools.CheckIPTables(srv.Interface, srv.Subnet),
	}, nil
}

// DefaultISettings is the one definition of the standard set. A saved key
// wins even when empty: an empty I1 means I-settings are off, not "no opinion".
// A key never saved keeps its shipped value.
func (m *Manager) DefaultISettings() api.ISettings {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.defaultISettingsLocked()
}

// defaultISettingsLocked is the view itself, for callers that already hold mu
// and cannot take it again. The returned map is fresh, so overlaying client
// values on it cannot change the stored set.
func (m *Manager) defaultISettingsLocked() api.ISettings {
	out := wgconf.DefaultISettings()
	for key, value := range m.cfg.DefaultISettings {
		if _, ok := out[key]; ok {
			out[key] = value
		}
	}
	return out
}

// clientISettingsLocked is the one rule for the I1-I5 set a client stores,
// shared by create and edit so they cannot drift: empty with apply off;
// otherwise the set the client already stores - an edit keeps those saved
// values, the standard is not consulted again over them - or, for a client
// without one, the effective standard above, so enabling I-settings on an
// existing client lands exactly where create with the same fields would.
// Caller holds mu.
func (m *Manager) clientISettingsLocked(apply bool, own, sent api.ISettings) api.ISettings {
	if !apply {
		return api.ISettings{}
	}
	base := own
	if len(base) == 0 {
		base = m.defaultISettingsLocked()
	}
	return wgconf.MergeISettings(base, sent)
}

// UpdateDefaultISettings replaces the saved standard with all five fields as
// sent: an empty field is an empty value, not "no opinion" (that rule belongs
// to client overrides only). The shared rules reject a bad value before any
// write, and a failed write puts the old set back in memory.
func (m *Manager) UpdateDefaultISettings(settings api.ISettings) (api.ISettings, error) {
	if err := validateISettings(settings); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalid, err)
	}

	next := api.ISettings{}
	for i := 1; i <= 5; i++ {
		key := fmt.Sprintf("i%d", i)
		next[key] = strings.TrimSpace(settings[key])
	}

	m.mu.Lock()
	previous := m.cfg.DefaultISettings
	m.cfg.DefaultISettings = next
	m.mu.Unlock()

	if err := m.SaveConfig(); err != nil {
		m.mu.Lock()
		m.cfg.DefaultISettings = previous
		m.mu.Unlock()
		return nil, fmt.Errorf("saving the default I-settings: %w", err)
	}
	return m.DefaultISettings(), nil
}

// ClearDefaultISettings is the full reset: the saved set goes away and the
// shipped defaults stand again.
func (m *Manager) ClearDefaultISettings() (api.ISettings, error) {
	m.mu.Lock()
	previous := m.cfg.DefaultISettings
	if len(previous) == 0 {
		m.mu.Unlock()
		return m.DefaultISettings(), nil
	}
	m.cfg.DefaultISettings = nil
	m.mu.Unlock()

	if err := m.SaveConfig(); err != nil {
		m.mu.Lock()
		m.cfg.DefaultISettings = previous
		m.mu.Unlock()
		return nil, fmt.Errorf("saving the default I-settings: %w", err)
	}
	return m.DefaultISettings(), nil
}
