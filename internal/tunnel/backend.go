// Package tunnel abstracts VPN tunnel backends.
package tunnel

import (
        "context"
        "fmt"
        "strings"

        "github.com/maniesh-nr/neo-vpn/internal/config"
        "github.com/maniesh-nr/neo-vpn/internal/dnsblock"
        "github.com/maniesh-nr/neo-vpn/internal/split"
)

// Status of a backend.
type Status string

const (
        StatusUp   Status = "up"
        StatusDown Status = "down"
)

// Backend is a tunnel implementation.
type Backend interface {
        // Name returns a human-readable backend name.
        Name() string
        // Up brings the tunnel up.
        Up(ctx context.Context) error
        // Down brings the tunnel down.
        Down() error
        // Status reports the current state and a detail line.
        Status() (Status, string)
        // Foreground reports whether the host process must stay alive while
        // the tunnel is up (true for userspace backends).
        Foreground() bool
}

// NewForProfile builds the backend selected by a profile.
func NewForProfile(p config.Profile, block *dnsblock.Engine, sp *split.Engine) (Backend, error) {
        switch strings.ToLower(p.Backend) {
        case "wireguard":
                return NewWGQuick(p.Wireguard)
        case "socks":
                return NewSOCKS(p.Socks, block, sp)
        case "mimic":
                return NewMimic(p.Mimic, block, sp)
        case "openvpn":
                return nil, fmt.Errorf("openvpn backend is not implemented yet (see docs/ROADMAP.md)")
        default:
                return nil, fmt.Errorf("unknown backend %q", p.Backend)
        }
}
