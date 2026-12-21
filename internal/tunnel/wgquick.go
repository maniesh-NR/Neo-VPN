package tunnel

import (
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"github.com/maniesh-nr/neo-vpn/internal/config"
)

// WGQuick drives the standard wireguard-tools (wg-quick) to bring a
// wg-quick config up/down as a system-wide interface. Linux only for now.
type WGQuick struct {
	cfg config.Wireguard
	mu  sync.Mutex
}

// NewWGQuick validates the configuration and returns a wg-quick backend.
func NewWGQuick(cfg config.Wireguard) (*WGQuick, error) {
	if cfg.ConfigPath == "" {
		return nil, fmt.Errorf("wireguard.config_path is required")
	}
	return &WGQuick{cfg: cfg}, nil
}

// Name returns the backend name.
func (w *WGQuick) Name() string { return "wireguard (wg-quick)" }

// Interface returns the interface name for the configured config file.
func (w *WGQuick) Interface() string {
	if w.cfg.Interface != "" {
		return w.cfg.Interface
	}
	return strings.TrimSuffix(filepath.Base(w.cfg.ConfigPath), ".conf")
}

// Up brings the interface up via wg-quick.
func (w *WGQuick) Up(ctx context.Context) error {
	if runtime.GOOS != "linux" {
		return fmt.Errorf("the wg-quick backend currently supports Linux only (Windows and Android are planned; see docs/ROADMAP.md)")
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	out, err := exec.CommandContext(ctx, "wg-quick", "up", w.cfg.ConfigPath).CombinedOutput()
	if err != nil {
		return fmt.Errorf("wg-quick up: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// Down brings the interface down via wg-quick.
func (w *WGQuick) Down() error {
	if runtime.GOOS != "linux" {
		return fmt.Errorf("the wg-quick backend currently supports Linux only")
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	out, err := exec.Command("wg-quick", "down", w.cfg.ConfigPath).CombinedOutput()
	if err != nil {
		return fmt.Errorf("wg-quick down: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// Status reports whether the interface exists.
func (w *WGQuick) Status() (Status, string) {
	if runtime.GOOS != "linux" {
		return StatusDown, "unsupported platform"
	}
	if err := exec.Command("wg", "show", w.Interface()).Run(); err != nil {
		return StatusDown, "interface " + w.Interface() + " not found"
	}
	return StatusUp, "interface " + w.Interface() + " up"
}

// Foreground is false: the interface is system-wide and outlives the process.
func (w *WGQuick) Foreground() bool { return false }
