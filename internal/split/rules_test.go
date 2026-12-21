package split

import (
	"net"
	"testing"

	"github.com/maniesh-nr/neo-vpn/internal/config"
)

func TestDecide(t *testing.T) {
	e, err := NewEngine(config.SplitRules{
		Default: "tunnel",
		Direct:  []string{"192.168.0.0/16", "*.lan", "172.16.0.0/12"},
		Tunnel:  []string{"*.corp.example.com"},
	})
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		host string
		ip   net.IP
		want Action
	}{
		{"printer.lan", nil, ActionDirect},
		{"lan", nil, ActionTunnel},         // *.lan matches subdomains only
		{"example.com", nil, ActionTunnel}, // default
		{"host", net.IPv4(192, 168, 1, 5), ActionDirect},
		{"host", net.IPv4(8, 8, 8, 8), ActionTunnel},
		{"a.b.corp.example.com", nil, ActionTunnel},
		{"host", net.IPv4(172, 20, 1, 1), ActionDirect},
	}
	for _, c := range cases {
		if got := e.Decide(c.host, c.ip); got != c.want {
			t.Errorf("Decide(%q, %v) = %v, want %v", c.host, c.ip, got, c.want)
		}
	}
}

func TestDefaultDirect(t *testing.T) {
	e, err := NewEngine(config.SplitRules{
		Default: "direct",
		Tunnel:  []string{"10.0.0.0/8", "*.corp.example.com"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := e.Decide("", net.IPv4(10, 1, 2, 3)); got != ActionTunnel {
		t.Errorf("10.0.0.0/8 should tunnel, got %v", got)
	}
	if got := e.Decide("", net.IPv4(1, 1, 1, 1)); got != ActionDirect {
		t.Errorf("default should be direct, got %v", got)
	}
	if got := e.Decide("anything", nil); got != ActionDirect {
		t.Errorf("host without rules should be direct, got %v", got)
	}
	if got := e.Decide("x.corp.example.com", nil); got != ActionTunnel {
		t.Errorf("*.corp rule should tunnel, got %v", got)
	}
}

func TestBadConfig(t *testing.T) {
	if _, err := NewEngine(config.SplitRules{Default: "bogus"}); err == nil {
		t.Fatal("expected error for bogus default")
	}
	if _, err := NewEngine(config.SplitRules{Tunnel: []string{"10.0.0.0/99"}}); err == nil {
		t.Fatal("expected error for bad CIDR")
	}
}
