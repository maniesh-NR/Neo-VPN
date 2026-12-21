// Package servers manages server registries: listing by region, latency
// checks and picking the best server.
package servers

import (
	"context"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/BurntSushi/toml"
)

// Server is one entry in a server registry.
type Server struct {
	Name     string `toml:"name"`
	Region   string `toml:"region"`
	Country  string `toml:"country"`
	Host     string `toml:"host"`
	Port     int    `toml:"port"`
	Protocol string `toml:"protocol"` // informational: wireguard | openvpn | socks
}

// Addr returns host:port.
func (s Server) Addr() string {
	return net.JoinHostPort(s.Host, strconv.Itoa(s.Port))
}

// Registry is a list of servers.
type Registry struct {
	servers []Server
}

// LoadFile reads a registry file ([[server]] tables).
func LoadFile(path string) (*Registry, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	var doc struct {
		Servers []Server `toml:"server"`
	}
	if err := toml.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	for i, s := range doc.Servers {
		if s.Host == "" {
			return nil, fmt.Errorf("%s: server %d has no host", path, i+1)
		}
		if s.Port < 1 || s.Port > 65535 {
			return nil, fmt.Errorf("%s: server %q has invalid port %d", path, s.Name, s.Port)
		}
	}
	return &Registry{servers: doc.Servers}, nil
}

// LoadAll reads and combines registry files.
func LoadAll(paths []string) (*Registry, error) {
	r := &Registry{}
	for _, p := range paths {
		sub, err := LoadFile(p)
		if err != nil {
			return nil, err
		}
		r.servers = append(r.servers, sub.servers...)
	}
	return r, nil
}

// Count returns the number of registered servers.
func (r *Registry) Count() int { return len(r.servers) }

// List returns servers, optionally filtered by region (case-insensitive).
func (r *Registry) List(region string) []Server {
	if region == "" {
		return append([]Server(nil), r.servers...)
	}
	want := strings.ToLower(region)
	var out []Server
	for _, s := range r.servers {
		if strings.ToLower(s.Region) == want {
			out = append(out, s)
		}
	}
	return out
}

// Ping measures TCP connect latency to a server.
func Ping(ctx context.Context, s Server) (time.Duration, error) {
	var d net.Dialer
	start := time.Now()
	conn, err := d.DialContext(ctx, "tcp", s.Addr())
	if err != nil {
		return 0, err
	}
	conn.Close()
	return time.Since(start), nil
}

// Best pings all servers in a region concurrently and returns the fastest
// reachable one.
func (r *Registry) Best(ctx context.Context, region string, perServerTimeout time.Duration) (Server, time.Duration, error) {
	list := r.List(region)
	if len(list) == 0 {
		if region != "" {
			return Server{}, 0, fmt.Errorf("no servers in region %q", region)
		}
		return Server{}, 0, fmt.Errorf("no servers configured")
	}
	type result struct {
		idx     int
		latency time.Duration
		ok      bool
	}
	ch := make(chan result, len(list))
	for i, s := range list {
		go func(idx int, srv Server) {
			ctxPing, cancel := context.WithTimeout(ctx, perServerTimeout)
			defer cancel()
			d, err := Ping(ctxPing, srv)
			ch <- result{idx: idx, latency: d, ok: err == nil}
		}(i, s)
	}
	best := -1
	var bestLatency time.Duration
	for range list {
		res := <-ch
		if res.ok && (best < 0 || res.latency < bestLatency) {
			best, bestLatency = res.idx, res.latency
		}
	}
	if best < 0 {
		return Server{}, 0, fmt.Errorf("all %d servers unreachable", len(list))
	}
	return list[best], bestLatency, nil
}
