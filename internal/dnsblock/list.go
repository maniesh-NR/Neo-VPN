// Package dnsblock implements ad/tracker blocklist loading and matching.
package dnsblock

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"time"
)

// Engine is a set of blocked domains; safe for concurrent use.
type Engine struct {
	blocked map[string]struct{}
}

// New returns an empty engine.
func New() *Engine {
	return &Engine{blocked: map[string]struct{}{}}
}

// AddDomain normalizes a domain and adds it to the blocklist.
func (e *Engine) AddDomain(domain string) {
	d := normalize(domain)
	if d == "" {
		return
	}
	e.blocked[d] = struct{}{}
}

func normalize(domain string) string {
	d := strings.ToLower(strings.TrimSpace(domain))
	d = strings.TrimSuffix(d, ".")
	if d == "" || !strings.Contains(d, ".") {
		return ""
	}
	if strings.ContainsAny(d, " \t/") {
		return ""
	}
	return d
}

// Parse reads a blocklist stream. Supported line formats:
//
//	0.0.0.0 ads.example.com     (hosts style; 127.0.0.1 works too)
//	ads.example.com             (plain domain)
//	||ads.example.com^          (Adblock-style)
//	# or ! comments
func (e *Engine) Parse(r io.Reader) error {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "!") {
			continue
		}
		if strings.HasPrefix(line, "||") {
			d := line[2:]
			if i := strings.IndexAny(d, "^|/$, "); i >= 0 {
				d = d[:i]
			}
			e.AddDomain(d)
			continue
		}
		fields := strings.Fields(line)
		if len(fields) == 1 {
			e.AddDomain(fields[0])
			continue
		}
		if net.ParseIP(fields[0]) != nil {
			for _, f := range fields[1:] {
				e.AddDomain(f)
			}
		}
	}
	return sc.Err()
}

var httpClient = &http.Client{Timeout: 30 * time.Second}

// LoadFile loads a blocklist from a local file or an http(s) URL.
func (e *Engine) LoadFile(pathOrURL string) error {
	var r io.ReadCloser
	if strings.HasPrefix(pathOrURL, "http://") || strings.HasPrefix(pathOrURL, "https://") {
		resp, err := httpClient.Get(pathOrURL)
		if err != nil {
			return fmt.Errorf("fetch %s: %w", pathOrURL, err)
		}
		if resp.StatusCode < 200 || resp.StatusCode > 299 {
			resp.Body.Close()
			return fmt.Errorf("fetch %s: status %s", pathOrURL, resp.Status)
		}
		r = resp.Body
	} else {
		f, err := os.Open(pathOrURL)
		if err != nil {
			return fmt.Errorf("open %s: %w", pathOrURL, err)
		}
		r = f
	}
	defer r.Close()
	if err := e.Parse(r); err != nil {
		return fmt.Errorf("parse %s: %w", pathOrURL, err)
	}
	return nil
}

// LoadAll loads multiple blocklist files or URLs.
func (e *Engine) LoadAll(paths []string) error {
	for _, p := range paths {
		if err := e.LoadFile(p); err != nil {
			return err
		}
	}
	return nil
}

// Blocked reports whether host is on the blocklist. Matching is exact
// (hosts-file semantics), with an automatic www.-prefix variant.
func (e *Engine) Blocked(host string) bool {
	h := strings.ToLower(strings.TrimSpace(host))
	h = strings.TrimSuffix(h, ".")
	if h == "" {
		return false
	}
	if _, ok := e.blocked[h]; ok {
		return true
	}
	if rest, ok := strings.CutPrefix(h, "www."); ok {
		_, blocked := e.blocked[rest]
		return blocked
	}
	return false
}

// Count returns the number of unique blocked domains.
func (e *Engine) Count() int { return len(e.blocked) }
