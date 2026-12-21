// Package config loads and validates NeoVPN configuration.
package config

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/BurntSushi/toml"
)

// Config is the root configuration document.
type Config struct {
	General  General            `toml:"general"`
	Profiles map[string]Profile `toml:"profile"`
}

// General holds global settings.
type General struct {
	// LogLevel is reserved for a future leveled logger (debug/info/warn/error).
	// It is parsed but not yet wired into the standard library logger.
	LogLevel string `toml:"log_level"`
}

// Profile is one named connection profile.
type Profile struct {
	Backend    string     `toml:"backend"`    // "wireguard" | "socks"
	Servers    []string   `toml:"servers"`    // server registry files
	Blocklists []string   `toml:"blocklists"` // blocklist files or URLs
	Split      SplitRules `toml:"split"`
	Wireguard  Wireguard  `toml:"wireguard"`
	Socks      Socks      `toml:"socks"`
}

// Wireguard configures the wg-quick backend (Linux, system-wide).
type Wireguard struct {
	ConfigPath string `toml:"config_path"` // path to a wg-quick .conf file
	Interface  string `toml:"interface"`   // optional; defaults to the file name
}

// Socks configures the userspace SOCKS5 forwarding backend.
type Socks struct {
	Listen   string `toml:"listen"`   // local SOCKS5 listen address
	Upstream string `toml:"upstream"` // optional upstream SOCKS5 server
	Username string `toml:"username"` // optional upstream username
	Password string `toml:"password"` // optional upstream password
}

// SplitRules configures split tunneling.
type SplitRules struct {
	Default string   `toml:"default"` // "tunnel" (default) or "direct"
	Tunnel  []string `toml:"tunnel"`  // domains / CIDRs that must use the tunnel
	Direct  []string `toml:"direct"`  // domains / CIDRs that bypass the tunnel
}

// DefaultConfigPath returns the default configuration file location.
func DefaultConfigPath() string {
	if dir, err := os.UserConfigDir(); err == nil {
		return filepath.Join(dir, "neovpn", "config.toml")
	}
	return "config.toml"
}

// Load reads and validates a configuration file.
func Load(path string) (*Config, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read config: %w", err)
	}
	var c Config
	if err := toml.Unmarshal(raw, &c); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	c.normalize()
	if err := c.validate(); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return &c, nil
}

func (c *Config) normalize() {
	if c.Profiles == nil {
		c.Profiles = map[string]Profile{}
	}
	if len(c.Profiles) == 0 {
		c.Profiles["default"] = Profile{
			Backend: "socks",
			Socks:   Socks{Listen: "127.0.0.1:1080"},
		}
	}
	for name, p := range c.Profiles {
		if p.Socks.Listen == "" {
			p.Socks.Listen = "127.0.0.1:1080"
		}
		c.Profiles[name] = p
	}
}

func (c *Config) validate() error {
	for name, p := range c.Profiles {
		switch p.Backend {
		case "socks":
			if p.Socks.Listen == "" {
				return fmt.Errorf("profile %q: socks.listen is required", name)
			}
		case "wireguard":
			if p.Wireguard.ConfigPath == "" {
				return fmt.Errorf("profile %q: wireguard.config_path is required", name)
			}
		default:
			return fmt.Errorf("profile %q: unknown backend %q (want \"socks\" or \"wireguard\")", name, p.Backend)
		}
	}
	return nil
}
