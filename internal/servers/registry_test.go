package servers

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

func writeRegistry(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "servers.toml")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoadList(t *testing.T) {
	path := writeRegistry(t, `
[[server]]
name = "alpha"
region = "eu"
country = "DE"
host = "203.0.113.10"
port = 51820
protocol = "wireguard"

[[server]]
name = "beta"
region = "us"
country = "US"
host = "198.51.100.20"
port = 51820
protocol = "wireguard"
`)
	r, err := LoadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if r.Count() != 2 {
		t.Fatalf("Count() = %d, want 2", r.Count())
	}
	if got := len(r.List("eu")); got != 1 {
		t.Fatalf("List(eu) = %d servers, want 1", got)
	}
	if got := len(r.List("EU")); got != 1 {
		t.Fatalf("List(EU) = %d servers, want 1 (case-insensitive)", got)
	}
	if got := len(r.List("")); got != 2 {
		t.Fatalf("List(all) = %d servers, want 2", got)
	}
}

func TestLoadInvalid(t *testing.T) {
	path := writeRegistry(t, "[[server]]\nname = \"x\"\nhost = \"203.0.113.1\"\nport = 0\n")
	if _, err := LoadFile(path); err == nil {
		t.Fatal("expected error for invalid port")
	}
}

func TestPingAndBest(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			c.Close()
		}
	}()
	port := ln.Addr().(*net.TCPAddr).Port

	path := writeRegistry(t, `
[[server]]
name = "live"
region = "eu"
host = "127.0.0.1"
port = `+strconv.Itoa(port)+`

[[server]]
name = "dead"
region = "eu"
host = "127.0.0.1"
port = 1
`)
	r, err := LoadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	s, d, err := r.Best(ctx, "eu", 500*time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	if s.Name != "live" {
		t.Fatalf("Best() = %s, want live", s.Name)
	}
	if d <= 0 {
		t.Fatalf("Best() latency = %v, want > 0", d)
	}
}
