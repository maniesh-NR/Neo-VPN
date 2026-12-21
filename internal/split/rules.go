// Package split implements split-tunneling rules: which destinations go
// through the VPN tunnel and which bypass it.
package split

import (
	"fmt"
	"net"
	"strings"

	"github.com/maniesh-nr/neo-vpn/internal/config"
)

// Action is the routing decision for a destination.
type Action int

const (
	// ActionTunnel sends the connection through the VPN.
	ActionTunnel Action = iota
	// ActionDirect bypasses the VPN and dials directly.
	ActionDirect
)

func (a Action) String() string {
	switch a {
	case ActionTunnel:
		return "tunnel"
	case ActionDirect:
		return "direct"
	default:
		return fmt.Sprintf("Action(%d)", int(a))
	}
}

type rule struct {
	pattern        string
	domain         string // matching domain ("" for CIDR rules)
	subdomainsOnly bool   // pattern started with "*."
	cidr           *net.IPNet
	action         Action
}

// Engine is an immutable, ordered set of split rules; safe for concurrent use.
type Engine struct {
	rules []rule
	deflt Action
}

// NewEngine builds a rule engine from configuration. Direct rules are
// evaluated before tunnel rules, so they act as exceptions. The default
// action applies when nothing matches.
//
// Rule patterns are either domains ("example.com" matches the domain and
// all subdomains; "*.example.com" matches subdomains only) or CIDRs
// ("192.168.0.0/16"), which match when the destination IP is known.
func NewEngine(cfg config.SplitRules) (*Engine, error) {
	e := &Engine{}
	switch strings.ToLower(strings.TrimSpace(cfg.Default)) {
	case "", "tunnel":
		e.deflt = ActionTunnel
	case "direct":
		e.deflt = ActionDirect
	default:
		return nil, fmt.Errorf("split.default: unknown action %q (want \"tunnel\" or \"direct\")", cfg.Default)
	}
	for _, p := range cfg.Direct {
		r, err := compile(p, ActionDirect)
		if err != nil {
			return nil, err
		}
		e.rules = append(e.rules, r)
	}
	for _, p := range cfg.Tunnel {
		r, err := compile(p, ActionTunnel)
		if err != nil {
			return nil, err
		}
		e.rules = append(e.rules, r)
	}
	return e, nil
}

func compile(pattern string, action Action) (rule, error) {
	p := strings.ToLower(strings.TrimSpace(pattern))
	if p == "" {
		return rule{}, fmt.Errorf("split: empty rule pattern")
	}
	if strings.Contains(p, "/") {
		_, cidr, err := net.ParseCIDR(p)
		if err != nil {
			return rule{}, fmt.Errorf("split: bad CIDR rule %q: %w", pattern, err)
		}
		return rule{pattern: p, cidr: cidr, action: action}, nil
	}
	sub := strings.HasPrefix(p, "*.")
	return rule{
		pattern:        p,
		domain:         strings.TrimPrefix(p, "*."),
		subdomainsOnly: sub,
		action:         action,
	}, nil
}

// Decide returns the action for a destination host and/or IP. Domain rules
// are checked against host; CIDR rules against ip (when known). When a
// destination is given as a raw IP, pass it as both host and ip.
func (e *Engine) Decide(host string, ip net.IP) Action {
	h := strings.ToLower(strings.TrimSpace(host))
	h = strings.TrimSuffix(h, ".")
	for _, r := range e.rules {
		if r.cidr != nil {
			if ip != nil && r.cidr.Contains(ip) {
				return r.action
			}
			continue
		}
		if h == "" {
			continue
		}
		if strings.HasSuffix(h, "."+r.domain) {
			return r.action
		}
		if h == r.domain && !r.subdomainsOnly {
			return r.action
		}
	}
	return e.deflt
}

// Count returns the number of compiled rules.
func (e *Engine) Count() int { return len(e.rules) }

// Default returns the default action.
func (e *Engine) Default() Action { return e.deflt }
