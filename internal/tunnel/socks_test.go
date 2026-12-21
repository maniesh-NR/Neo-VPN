package tunnel

import (
	"context"
	"io"
	"net"
	"strconv"
	"testing"
	"time"

	"github.com/maniesh-nr/neo-vpn/internal/config"
	"github.com/maniesh-nr/neo-vpn/internal/dnsblock"
	"github.com/maniesh-nr/neo-vpn/internal/split"
)

func startOrigin(t *testing.T, greeting string) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				io.WriteString(c, greeting)
			}()
		}
	}()
	return ln.Addr().String()
}

func originPort(t *testing.T, addr string) int {
	t.Helper()
	_, port, err := net.SplitHostPort(addr)
	if err != nil {
		t.Fatal(err)
	}
	p, err := strconv.Atoi(port)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// socksRequest performs a SOCKS5 CONNECT against proxyAddr and returns the
// reply code and the (still open) connection.
func socksRequest(t *testing.T, proxyAddr, host string, port int) (byte, net.Conn) {
	t.Helper()
	c, err := net.DialTimeout("tcp", proxyAddr, 2*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	c.SetDeadline(time.Now().Add(3 * time.Second))

	// greeting: we offer no-auth
	if _, err := c.Write([]byte{5, 1, 0}); err != nil {
		t.Fatal(err)
	}
	var hdr [2]byte
	if _, err := io.ReadFull(c, hdr[:]); err != nil {
		t.Fatal(err)
	}
	if hdr[0] != 5 || hdr[1] != 0 {
		t.Fatalf("unexpected greeting reply: %#v", hdr)
	}

	// CONNECT request
	var req []byte
	if ip := net.ParseIP(host); ip != nil {
		if ip4 := ip.To4(); ip4 != nil {
			req = append([]byte{5, 1, 0, 1}, ip4...)
		} else {
			req = append([]byte{5, 1, 0, 4}, ip.To16()...)
		}
	} else {
		req = append([]byte{5, 1, 0, 3, byte(len(host))}, []byte(host)...)
	}
	req = append(req, byte(port>>8), byte(port))
	if _, err := c.Write(req); err != nil {
		t.Fatal(err)
	}
	var rep [10]byte
	if _, err := io.ReadFull(c, rep[:]); err != nil {
		t.Fatal(err)
	}
	return rep[1], c
}

func upSOCKS(t *testing.T, cfg config.Socks, block *dnsblock.Engine, sp *split.Engine) *SOCKS {
	t.Helper()
	be, err := NewSOCKS(cfg, block, sp)
	if err != nil {
		t.Fatal(err)
	}
	if err := be.Up(context.Background()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { be.Down() })
	return be
}

func TestSOCKSDirectAndBlocked(t *testing.T) {
	origin := startOrigin(t, "hello-origin")
	port := originPort(t, origin)

	block := dnsblock.New()
	block.AddDomain("ads.blocked.example")
	sp, err := split.NewEngine(config.SplitRules{Default: "tunnel"})
	if err != nil {
		t.Fatal(err)
	}
	be := upSOCKS(t, config.Socks{Listen: "127.0.0.1:0"}, block, sp)
	proxy := be.Addr().String()

	// blocked domain -> reply 0x02 (connection not allowed by ruleset)
	if code, _ := socksRequest(t, proxy, "ads.blocked.example", 80); code != socks5RepNotAllowed {
		t.Fatalf("blocked domain reply = %#x, want %#x", code, socks5RepNotAllowed)
	}
	// allowed destination -> relays to the origin
	code, c := socksRequest(t, proxy, "127.0.0.1", port)
	if code != socks5RepSucceeded {
		t.Fatalf("allowed reply = %#x, want %#x", code, socks5RepSucceeded)
	}
	buf := make([]byte, len("hello-origin"))
	if _, err := io.ReadFull(c, buf); err != nil {
		t.Fatal(err)
	}
	if string(buf) != "hello-origin" {
		t.Fatalf("relayed %q, want %q", string(buf), "hello-origin")
	}
}

func TestSOCKSUpstreamChain(t *testing.T) {
	origin := startOrigin(t, "via-upstream")
	port := originPort(t, origin)

	upstream := upSOCKS(t, config.Socks{Listen: "127.0.0.1:0"}, nil, nil)

	block := dnsblock.New()
	block.AddDomain("tracker.example")
	frontend, err := NewSOCKS(config.Socks{Listen: "127.0.0.1:0", Upstream: upstream.Addr().String()}, block, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := frontend.Up(context.Background()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { frontend.Down() })

	if code, _ := socksRequest(t, frontend.Addr().String(), "tracker.example", 80); code != socks5RepNotAllowed {
		t.Fatalf("blocked reply = %#x, want %#x", code, socks5RepNotAllowed)
	}
	code, c := socksRequest(t, frontend.Addr().String(), "127.0.0.1", port)
	if code != socks5RepSucceeded {
		t.Fatalf("chained reply = %#x, want %#x", code, socks5RepSucceeded)
	}
	buf := make([]byte, len("via-upstream"))
	if _, err := io.ReadFull(c, buf); err != nil {
		t.Fatal(err)
	}
	if string(buf) != "via-upstream" {
		t.Fatalf("relayed %q, want %q", string(buf), "via-upstream")
	}
}
