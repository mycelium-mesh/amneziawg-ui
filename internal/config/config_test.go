package config

import (
	"slices"
	"testing"
)

func TestFromEnvReadsTheDocumentedVariables(t *testing.T) {
	t.Setenv("WEB_UI_PORT", "8080")
	t.Setenv("AUTO_START_SERVERS", "FALSE")
	t.Setenv("DEFAULT_MTU", "1420")
	t.Setenv("DEFAULT_DNS", " 9.9.9.9 ,, 1.0.0.1")
	t.Setenv("WEB_UI_PPROF", "1")

	s := FromEnv()
	if s.WebUIPort != 8080 || s.AutoStart || s.DefaultMTU != 1420 || !s.Pprof {
		t.Errorf("Settings = %+v", s)
	}
	if !slices.Equal(s.DNSServers, []string{"9.9.9.9", "1.0.0.1"}) {
		t.Errorf("DNSServers = %v", s.DNSServers)
	}
}

func TestFromEnvFallsBackOnGarbage(t *testing.T) {
	t.Setenv("WEB_UI_PORT", "eighty")
	t.Setenv("WEB_UI_PPROF", "yes please")
	t.Setenv("WEB_UI_AUTH", "no thanks")

	s := FromEnv()
	if s.WebUIPort != 54845 || s.Pprof || !s.Auth {
		t.Errorf("Settings = %+v", s)
	}
}

func TestFromEnvAuthIsOffOnlyWhenSaidSo(t *testing.T) {
	for value, want := range map[string]bool{
		"":      true,
		"true":  true,
		"1":     true,
		"off":   true,
		"false": false,
		"FALSE": false,
		"0":     false,
	} {
		t.Setenv("WEB_UI_AUTH", value)
		if got := FromEnv().Auth; got != want {
			t.Errorf("WEB_UI_AUTH=%q: Auth = %v, want %v", value, got, want)
		}
	}
}
