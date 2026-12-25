package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func env(values map[string]string) func(string) string {
	return func(name string) string { return values[name] }
}

func TestDefaultsAndOverrides(t *testing.T) {
	c, err := Load(env(map[string]string{"CHRONOS_DATABASE_URL": "postgres://db/x"}))
	if err != nil {
		t.Fatal(err)
	}
	if c.ListenAddr != ":8080" || c.Limits.MaxJobTicks != 1000 || c.SessionTTL != 7*24*time.Hour || c.CookieSecure != CookieAuto {
		t.Fatalf("defaults = %+v", c)
	}
	secret := filepath.Join(t.TempDir(), "password")
	if err := os.WriteFile(secret, []byte("s3cret\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	c, err = Load(env(map[string]string{
		"PGHOST": "postgres", "CHRONOS_DATABASE_PASSWORD_FILE": secret,
		"CHRONOS_MAX_JOB_TICKS": "25", "CHRONOS_ALLOWED_ORIGINS": "https://a.example/, https://b.example",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if c.DatabasePassword != "s3cret" || c.Limits.MaxJobTicks != 25 || len(c.AllowedOrigins) != 2 || c.AllowedOrigins[0] != "https://a.example" {
		t.Fatalf("overrides = %+v", c)
	}
}

func TestInvalidConfigurationFails(t *testing.T) {
	cases := []map[string]string{
		{},
		{"CHRONOS_DATABASE_URL": "x", "CHRONOS_WORKERS": "0"},
		{"CHRONOS_DATABASE_URL": "x", "CHRONOS_MAX_JOB_TICKS": "many"},
		{"CHRONOS_DATABASE_URL": "x", "CHRONOS_COOKIE_SECURE": "maybe"},
		{"CHRONOS_DATABASE_URL": "x", "CHRONOS_ALLOWED_ORIGINS": "*"},
		{"CHRONOS_DATABASE_URL": "x", "CHRONOS_DATABASE_PASSWORD_FILE": "/nonexistent"},
	}
	for _, values := range cases {
		if _, err := Load(env(values)); err == nil {
			t.Errorf("accepted %v", values)
		}
	}
}
