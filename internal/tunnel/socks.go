package tunnel

import (
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"log"
	"net"
	"strconv"
	"sync"
	"time"

	"github.com/maniesh-nr/neo-vpn/internal/config"
	"github.com/maniesh-nr/neo-vpn/internal/dnsblock"
	"github.com/maniesh-nr/neo-vpn/internal/split"
	"golang.org/x/net/proxy"
)

const socks5Version = 5

// SOCKS5 reply codes used by the local server.
const (
	socks5RepSucceeded        = 0x00
	socks5RepGeneralFailure   = 0x01
	socks5RepNotAllowed       = 0x02 // blocklist / policy denial
	socks5RepHostUnreachable  = 0x04
	socks5RepCmdNotSupported  = 0x07
	socks5RepAddrNotSupported = 0x08
)

// SOCKS is a local SOCKS5 forwarding proxy. Every CONNECT is checked against
// the ad/tracker blocklist and the split-tunneling rules before it is dialed
// directly or through the upstream proxy.
//
// If no upstream is configured, "tunnel" connections are also dialed
// directly, which turns the backend into a standalone ad-blocking proxy.
type SOCKS struct {
	cfg   config.Socks
	block *dnsblock.Engine
	split *split.Engine

	mu       sync.Mutex
	listener net.Listener
	conns    map[net.Conn]struct{}
}

// NewSOCKS validates the configuration and returns a SOCKS backend.
func NewSOCKS(cfg config.Socks, block *dnsblock.Engine, sp *split.Engine) (*SOCKS, error) {
	if cfg.Listen == "" {
		cfg.Listen = "127.0.0.1:1080"
	}
	return &SOCKS{
		cfg:   cfg,
		block: block,
		split: sp,
		conns: map[net.Conn]struct{}{},
	}, nil
}

// Name returns the backend name.
func (s *SOCKS) Name() string { return "socks5 forwarding proxy" }

// Addr returns the listener address, or nil when not running.
func (s *SOCKS) Addr() net.Addr {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.listener == nil {
		return nil
	}
	return s.listener.Addr()
}

// Up starts the local listener.
func (s *SOCKS) Up(ctx context.Context) error {
	s.mu.Lock()
	if s.listener != nil {
		s.mu.Unlock()
		return fmt.Errorf("already listening on %s", s.cfg.Listen)
	}
	ln, err := net.Listen("tcp", s.cfg.Listen)
	if err != nil {
		s.mu.Unlock()
		return fmt.Errorf("listen %s: %w", s.cfg.Listen, err)
	}
	s.listener = ln
	s.mu.Unlock()

	log.Printf("[socks] listening on %s (upstream: %s)", ln.Addr(), upstreamDesc(s.cfg))
	go s.acceptLoop(ln)
	return nil
}

func upstreamDesc(cfg config.Socks) string {
	if cfg.Upstream == "" {
		return "none — all traffic dials directly (ad-blocking proxy mode)"
	}
	return cfg.Upstream
}

func (s *SOCKS) acceptLoop(ln net.Listener) {
	for {
		conn, err := ln.Accept()
		if err != nil {
			return // listener closed or fatal error
		}
		s.track(conn, true)
		go func() {
			defer s.track(conn, false)
			s.serve(conn)
		}()
	}
}

func (s *SOCKS) track(c net.Conn, add bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if add {
		s.conns[c] = struct{}{}
		return
	}
	delete(s.conns, c)
}

// Down stops the listener and closes active connections.
func (s *SOCKS) Down() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.listener == nil {
		return fmt.Errorf("not running")
	}
	err := s.listener.Close()
	s.listener = nil
	for c := range s.conns {
		c.Close()
	}
	s.conns = map[net.Conn]struct{}{}
	return err
}

// Status reports the current state.
func (s *SOCKS) Status() (Status, string) {
	addr := s.Addr()
	if addr == nil {
		return StatusDown, "not listening"
	}
	return StatusUp, "listening on " + addr.String()
}

// Foreground is true: the proxy lives with the process.
func (s *SOCKS) Foreground() bool { return true }

func (s *SOCKS) serve(c net.Conn) {
	defer c.Close()
	host, port, err := s.handshake(c)
	if err != nil {
		log.Printf("[socks] handshake: %v", err)
		return
	}

	if s.block != nil && s.block.Blocked(host) {
		log.Printf("[socks] blocked %s:%d (blocklist)", host, port)
		s.reply(c, socks5RepNotAllowed)
		return
	}

	action := split.ActionTunnel
	if s.split != nil {
		action = s.split.Decide(host, net.ParseIP(host))
	}

	if s.cfg.Upstream == "" || action == split.ActionDirect {
		s.dialAndRelay(c, s.dialDirect, host, port)
		return
	}
	s.dialAndRelay(c, s.dialUpstream, host, port)
}

func (s *SOCKS) dialDirect(ctx context.Context, host string, port int) (net.Conn, error) {
	var d net.Dialer
	return d.DialContext(ctx, "tcp", net.JoinHostPort(host, strconv.Itoa(port)))
}

func (s *SOCKS) dialUpstream(ctx context.Context, host string, port int) (net.Conn, error) {
	var auth *proxy.Auth
	if s.cfg.Username != "" {
		auth = &proxy.Auth{User: s.cfg.Username, Password: s.cfg.Password}
	}
	dialer, err := proxy.SOCKS5("tcp", s.cfg.Upstream, auth, proxy.Direct)
	if err != nil {
		return nil, err
	}
	addr := net.JoinHostPort(host, strconv.Itoa(port))
	if cd, ok := dialer.(proxy.ContextDialer); ok {
		return cd.DialContext(ctx, "tcp", addr)
	}
	return dialer.Dial("tcp", addr)
}

func (s *SOCKS) dialAndRelay(c net.Conn, dial func(context.Context, string, int) (net.Conn, error), host string, port int) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	up, err := dial(ctx, host, port)
	if err != nil {
		log.Printf("[socks] dial %s:%d: %v", host, port, err)
		s.reply(c, socks5RepHostUnreachable)
		return
	}
	defer up.Close()
	s.relay(c, up)
}

// handshake reads the SOCKS5 greeting and CONNECT request and replies
// accordingly. It returns the target host and port.
func (s *SOCKS) handshake(c net.Conn) (host string, port int, err error) {
	// Greeting: VER NMETHODS METHODS...
	var hdr [2]byte
	if _, err = io.ReadFull(c, hdr[:]); err != nil {
		return "", 0, fmt.Errorf("read greeting: %w", err)
	}
	if hdr[0] != socks5Version {
		return "", 0, fmt.Errorf("unsupported protocol version %d", hdr[0])
	}
	methods := make([]byte, int(hdr[1]))
	if _, err = io.ReadFull(c, methods); err != nil {
		return "", 0, fmt.Errorf("read methods: %w", err)
	}
	// The local server supports no authentication.
	if _, err = c.Write([]byte{socks5Version, 0x00}); err != nil {
		return "", 0, fmt.Errorf("write method reply: %w", err)
	}

	// Request: VER CMD RSV ATYP DST.ADDR DST.PORT
	var req [4]byte
	if _, err = io.ReadFull(c, req[:]); err != nil {
		return "", 0, fmt.Errorf("read request: %w", err)
	}
	if req[0] != socks5Version {
		return "", 0, fmt.Errorf("bad request version %d", req[0])
	}
	if req[1] != 0x01 { // CONNECT
		s.reply(c, socks5RepCmdNotSupported)
		return "", 0, fmt.Errorf("command 0x%02x not supported (only CONNECT)", req[1])
	}

	switch req[3] {
	case 0x01: // IPv4
		buf := make([]byte, 4)
		if _, err = io.ReadFull(c, buf); err != nil {
			return "", 0, err
		}
		host = net.IP(buf).String()
	case 0x03: // Domain name
		var l [1]byte
		if _, err = io.ReadFull(c, l[:]); err != nil {
			return "", 0, err
		}
		buf := make([]byte, int(l[0]))
		if _, err = io.ReadFull(c, buf); err != nil {
			return "", 0, err
		}
		host = string(buf)
	case 0x04: // IPv6
		buf := make([]byte, 16)
		if _, err = io.ReadFull(c, buf); err != nil {
			return "", 0, err
		}
		host = net.IP(buf).String()
	default:
		s.reply(c, socks5RepAddrNotSupported)
		return "", 0, fmt.Errorf("address type 0x%02x not supported", req[3])
	}

	var p [2]byte
	if _, err = io.ReadFull(c, p[:]); err != nil {
		return "", 0, err
	}
	port = int(binary.BigEndian.Uint16(p[:]))
	return host, port, nil
}

// reply sends a SOCKS5 reply with the given code.
func (s *SOCKS) reply(c net.Conn, code byte) {
	// VER REP RSV ATYP BND.ADDR BND.PORT (zero address)
	c.Write([]byte{socks5Version, code, 0x00, 0x01, 0, 0, 0, 0, 0, 0})
}

// relay copies bytes between the client and the upstream connection.
func (s *SOCKS) relay(c, up net.Conn) {
	if _, err := c.Write([]byte{socks5Version, socks5RepSucceeded, 0x00, 0x01, 0, 0, 0, 0, 0, 0}); err != nil {
		return
	}
	done := make(chan struct{}, 2)
	go func() {
		io.Copy(up, c)
		up.Close()
		done <- struct{}{}
	}()
	go func() {
		io.Copy(c, up)
		c.Close()
		done <- struct{}{}
	}()
	<-done
	<-done
}
