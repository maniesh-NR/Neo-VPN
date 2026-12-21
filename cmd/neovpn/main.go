// Command neovpn is the NeoVPN command-line client.
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/maniesh-nr/neo-vpn/internal/app"
	"github.com/maniesh-nr/neo-vpn/internal/config"
	"github.com/maniesh-nr/neo-vpn/internal/servers"
)

const version = "0.1.0"

const usage = `NeoVPN %s — system-level VPN client (WireGuard / SOCKS5) with ad & tracker blocking and split tunneling

Usage:
  neovpn COMMAND [flags]

Commands:
  up          bring the active profile's tunnel up
  down        bring the tunnel down
  status      show tunnel, blocklist and server status
  servers     list | ping | best — server registry commands
  blocklist   count | check DOMAIN... — blocklist utilities
  version     print the version

Flags (accepted anywhere after the command):
  -config PATH    config file (default %s)
  -profile NAME   profile to use (default "default")
  -region CODE    servers: filter by region (e.g. eu, us)
`

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintf(os.Stderr, usage, version, config.DefaultConfigPath())
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "up":
		err = cmdUp(os.Args[2:])
	case "down":
		err = cmdDown(os.Args[2:])
	case "status":
		err = cmdStatus(os.Args[2:])
	case "servers":
		err = cmdServers(os.Args[2:])
	case "blocklist":
		err = cmdBlocklist(os.Args[2:])
	case "version":
		fmt.Println("neovpn", version)
	default:
		err = fmt.Errorf("unknown command %q — run without arguments for usage", os.Args[1])
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "neovpn:", err)
		os.Exit(1)
	}
}

// opts holds the extracted global options.
type opts struct {
	args    []string // positional arguments (flags removed)
	config  string
	profile string
	region  string
}

// parseArgs extracts the global flags (-config, -profile, -region) from
// anywhere in args — both "-flag value" and "-flag=value" — and returns the
// remaining positional arguments.
func parseArgs(args []string) (opts, error) {
	o := opts{
		config:  config.DefaultConfigPath(),
		profile: "default",
	}
	set := func(name, val string, hasVal bool) (bool, error) {
		if !hasVal {
			return true, fmt.Errorf("flag -%s needs a value", name)
		}
		switch name {
		case "config":
			o.config = val
		case "profile":
			o.profile = val
		case "region":
			o.region = val
		}
		return true, nil
	}
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "-" || !isFlag(a) {
			o.args = append(o.args, a)
			continue
		}
		body := trimFlag(a)
		name, val, hasVal := body, "", false
		if eq := indexEq(body); eq >= 0 {
			name, val, hasVal = body[:eq], body[eq+1:], true
		}
		switch name {
		case "config", "profile", "region":
			if !hasVal && i+1 < len(args) && !isFlag(args[i+1]) {
				val, hasVal = args[i+1], true
				i++
			}
			if _, err := set(name, val, hasVal); err != nil {
				return o, err
			}
		default:
			o.args = append(o.args, a) // pass through for subcommand-level use
		}
	}
	return o, nil
}

func isFlag(s string) bool { return len(s) > 1 && s[0] == '-' }

func trimFlag(s string) string {
	if len(s) > 2 && s[:2] == "--" {
		return s[2:]
	}
	return s[1:]
}

func indexEq(s string) int {
	for i := 0; i < len(s); i++ {
		if s[i] == '=' {
			return i
		}
	}
	return -1
}

func cmdUp(args []string) error {
	o, err := parseArgs(args)
	if err != nil {
		return err
	}
	a, err := app.Load(o.config, o.profile)
	if err != nil {
		return err
	}
	if err := a.Backend.Up(context.Background()); err != nil {
		return err
	}
	st, detail := a.Backend.Status()
	fmt.Printf("profile:   %s\n", a.ProfileName)
	fmt.Printf("backend:   %s (%s)\n", a.Backend.Name(), st)
	if detail != "" {
		fmt.Printf("           %s\n", detail)
	}
	fmt.Printf("blocklist: %d domains\n", a.Block.Count())
	if a.Backend.Foreground() {
		fmt.Println("running in the foreground — press Ctrl+C to stop")
		ch := make(chan os.Signal, 1)
		signal.Notify(ch, os.Interrupt, syscall.SIGTERM)
		<-ch
		fmt.Println("shutting down")
		return a.Backend.Down()
	}
	return nil
}

func cmdDown(args []string) error {
	o, err := parseArgs(args)
	if err != nil {
		return err
	}
	a, err := app.Load(o.config, o.profile)
	if err != nil {
		return err
	}
	if err := a.Backend.Down(); err != nil {
		return err
	}
	fmt.Println("tunnel down")
	return nil
}

func cmdStatus(args []string) error {
	o, err := parseArgs(args)
	if err != nil {
		return err
	}
	a, err := app.Load(o.config, o.profile)
	if err != nil {
		return err
	}
	st, detail := a.Backend.Status()
	fmt.Printf("profile:   %s\n", a.ProfileName)
	fmt.Printf("backend:   %s\n", a.Backend.Name())
	fmt.Printf("state:     %s\n", st)
	if detail != "" {
		fmt.Printf("           %s\n", detail)
	}
	fmt.Printf("blocklist: %d domains\n", a.Block.Count())
	fmt.Printf("split:     %d rules (default %s)\n", a.Split.Count(), a.Split.Default())
	if a.Registry != nil {
		fmt.Printf("servers:   %d registered\n", a.Registry.Count())
	}
	return nil
}

func cmdServers(args []string) error {
	o, err := parseArgs(args)
	if err != nil {
		return err
	}
	sub := "list"
	if len(o.args) > 0 {
		sub = o.args[0]
	}
	a, err := app.Load(o.config, o.profile)
	if err != nil {
		return err
	}
	if a.Registry == nil || a.Registry.Count() == 0 {
		return fmt.Errorf("no servers configured — add registry files to profile.servers")
	}
	switch sub {
	case "list":
		for _, s := range a.Registry.List(o.region) {
			fmt.Printf("%-24s %-6s %-3s %-24s %s\n", s.Name, s.Region, s.Country, s.Addr(), s.Protocol)
		}
		return nil
	case "ping":
		for _, s := range a.Registry.List(o.region) {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			d, err := servers.Ping(ctx, s)
			cancel()
			if err != nil {
				fmt.Printf("%-24s unreachable (%v)\n", s.Name, err)
				continue
			}
			fmt.Printf("%-24s %d ms\n", s.Name, d.Milliseconds())
		}
		return nil
	case "best":
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		s, d, err := a.Registry.Best(ctx, o.region, 2*time.Second)
		if err != nil {
			return err
		}
		fmt.Printf("best: %s (%s, %s, %d ms)\n", s.Name, s.Region, s.Addr(), d.Milliseconds())
		return nil
	default:
		return fmt.Errorf("unknown servers subcommand %q (want list, ping or best)", sub)
	}
}

func cmdBlocklist(args []string) error {
	o, err := parseArgs(args)
	if err != nil {
		return err
	}
	if len(o.args) == 0 {
		return fmt.Errorf("usage: neovpn blocklist count | check DOMAIN...")
	}
	a, err := app.Load(o.config, o.profile)
	if err != nil {
		return err
	}
	switch o.args[0] {
	case "count":
		fmt.Printf("%d blocked domains\n", a.Block.Count())
		return nil
	case "check":
		if len(o.args) < 2 {
			return fmt.Errorf("usage: neovpn blocklist check DOMAIN...")
		}
		for _, d := range o.args[1:] {
			if a.Block.Blocked(d) {
				fmt.Printf("%-40s blocked\n", d)
			} else {
				fmt.Printf("%-40s allowed\n", d)
			}
		}
		return nil
	default:
		return fmt.Errorf("unknown blocklist subcommand %q (want count or check)", o.args[0])
	}
}
