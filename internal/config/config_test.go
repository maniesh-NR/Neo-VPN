package config

import (
	"os"
	"path/filepath"
	"testing"
)

func write(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoadProfile(t *testing.T) {
	path := write(t, `
[general]
log_level = "debug"

[profile.alpha]
backend = "socks"
[profile.alpha.socks]
listen = "127.0.0.1:1900"
`)
	c, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if c.General.LogLevel != "debug" {
		t.Errorf("LogLevel = %q", c.General.LogLevel)
	}
	p := c.Profiles["alpha"]
	if p.Backend != "socks" || p.Socks.Listen != "127.0.0.1:1900" {
		t.Errorf("profile alpha = %+v", p)
	}
}

func TestDefaultProfileCreated(t *testing.T) {
	c, err := Load(write(t, ""))
	if err != nil {
		t.Fatal(err)
	}
	p, ok := c.Profiles["default"]
	if !ok {
		t.Fatal("expected default profile to be created")
	}
	if p.Backend != "socks" || p.Socks.Listen == "" {
		t.Errorf("default profile = %+v", p)
	}
}

func TestInvalidBackend(t *testing.T) {
	path := write(t, "[profile.x]\nbackend = \"bogus\"\n")
	if _, err := Load(path); err == nil {
		t.Fatal("expected validation error")
	}
}
