// Package app wires configuration, blocklists, split rules, server
// registries and a tunnel backend into one application.
package app

import (
	"fmt"
	"sort"
	"strings"

	"github.com/maniesh-nr/neo-vpn/internal/config"
	"github.com/maniesh-nr/neo-vpn/internal/dnsblock"
	"github.com/maniesh-nr/neo-vpn/internal/servers"
	"github.com/maniesh-nr/neo-vpn/internal/split"
	"github.com/maniesh-nr/neo-vpn/internal/tunnel"
)

// App is a loaded profile with all engines built.
type App struct {
	ProfileName string
	Profile     config.Profile
	Block       *dnsblock.Engine
	Split       *split.Engine
	Registry    *servers.Registry
	Backend     tunnel.Backend
}

// Load loads the config file and builds the engines for a profile.
// An empty profile name selects "default".
func Load(cfgPath, profile string) (*App, error) {
	if profile == "" {
		profile = "default"
	}
	cfg, err := config.Load(cfgPath)
	if err != nil {
		return nil, err
	}
	prof, ok := cfg.Profiles[profile]
	if !ok {
		names := make([]string, 0, len(cfg.Profiles))
		for n := range cfg.Profiles {
			names = append(names, n)
		}
		sort.Strings(names)
		return nil, fmt.Errorf("profile %q not found (available: %s)", profile, strings.Join(names, ", "))
	}

	block := dnsblock.New()
	if len(prof.Blocklists) > 0 {
		if err := block.LoadAll(prof.Blocklists); err != nil {
			return nil, err
		}
	}

	sp, err := split.NewEngine(prof.Split)
	if err != nil {
		return nil, err
	}

	var reg *servers.Registry
	if len(prof.Servers) > 0 {
		if reg, err = servers.LoadAll(prof.Servers); err != nil {
			return nil, err
		}
	}

	be, err := tunnel.NewForProfile(prof, block, sp)
	if err != nil {
		return nil, err
	}

	return &App{
		ProfileName: profile,
		Profile:     prof,
		Block:       block,
		Split:       sp,
		Registry:    reg,
		Backend:     be,
	}, nil
}
