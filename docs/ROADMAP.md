# Feature Roadmap & Architecture

## Current state (v0.3, 2026-12-20)

| Layer | Status |
|---|---|
| VPN Center API client (locations / trial certs / quota / rewards) | **working** (`neovpn list/register/quota`) |
| libmimic tunnel engine integration (C ABI) | **working** — tunnel connects & handshakes |
| Socket bridging through tunnel (data plane) | **WORKING** — HTTPS pages load through the VPN |
| SOCKS5 front proxy + blocklists + split tunneling | **WORKING** (`neovpn proxy`) |
| Windows front end | portable C core written (`#ifdef _WIN32`); needs packaging |
| Android app | scaffolded (`android/`) — needs the arm64 engine + wiring |

## The old blocker — SOLVED (2026-12-20)

Dials used to be rejected with `remote dial error`. Root cause (two findings):

1. `ConnectSocket`'s 5th argument is the destination **port** (uint16), not
   an out-param; the host is passed bare (resolved IP), never "host:port".
2. Nothing else was missing — the free tier passes **no credentials**
   (`username=NULL, password=NULL`), no SNI and no DNS override.

Captured live from the running browser via `tools/mimicspy.c` and confirmed
in the disassembly (`net/socket/navigator/vpn/socket_tunnel.cc` loads the
port from the sockaddr into `r8`). Full story: [ANALYSIS.md §6.1](ANALYSIS.md).

## Planned features

### Core tunnel & networking
- [x] Server/location listing (34 nodes, 29 countries)
- [x] Device registration + free-trial certificate issuance
- [x] Quota display (5 GB / month free tier + bonus grants)
- [x] Tunnel connect via the official engine (libmimic)
- [x] Data-plane dials (SOCKS5 proxy front end, live-tested)
- [x] AdBlock + tracker blocking at the proxy layer (hosts/EasyList formats)
- [x] Per-domain split tunneling (direct vs tunneled lists)
- [x] LAN/RFC1918 protection (refuse unless `--allow-private`)
- [ ] Auto server selection (latency probing — `GetFastestServer` + `score` field)
- [ ] Reconnect on drop + connection watchdog + kill switch at the proxy layer
- [ ] DNS-over-HTTPS through the tunnel (`SetDNSConfig` + `DNSConfig{Mode, DNSSEC, TLS}`)
- [ ] Remote-DNS mode (pass hostnames to `ConnectSocket` so the node resolves)
- [ ] IPv6 nodes (locations currently list `ip_version: "4"` only)

### Front-end apps
- [x] `neovpn` CLI (list / register / quota / connect / proxy)
- [x] System proxy mode: local SOCKS5 → tunnel sockets
- [ ] System-wide mode via `tun2socks` (`badvpn`/`hev-socks5tunnel`) wired to
      the local proxy — this is what makes it a real system VPN on desktop
- [ ] Windows packaging: the same core builds with MSVC/MinGW; the engine
      ships as `libmimic.dll` in the Windows Neo install (`NeoInstaller.exe`
      → `%LOCALAPPDATA%\neo`); add a tray app + system-proxy toggles
- [ ] Android app (`android/`): `VpnService` in Kotlin + the arm64 `libmimic.so`
      from the Neo APK (`com.norton.neo`) via JNI — per-app split tunneling
      comes free with `VpnService.addDisallowedApplication`

### Privacy features (proxy-layer filtering)
- [ ] Ship curated adblock+tracker lists by default (Neo's own
      `assets.neobrowser.ai/adblock/network-rules.json`, EasyList, OISD,
      StevenBlack, EasyPrivacy — the loader already accepts all formats)
- [x] Custom allow/block lists (local files) — `--adblock`
- [x] Per-domain split tunneling — `--direct-domains` / `--tunnel-domains`
- [ ] Per-app split tunneling (Android: `VpnService` allow/deny lists;
      Linux: cgroup/uid routing with nftables; Windows: WFP — stretch goal)
- [ ] Traffic statistics + data-remaining indicator (from quota callback)
- [ ] Auto-connect on untrusted Wi-Fi (desktop: network-manager hooks;
      Android: `ConnectivityManager` callback — the browser has this feature too)
- [ ] Multi-hop (chain two tunnels)
- [ ] PAC file generation for system-wide proxy with split rules

### Nice-to-haves
- [ ] TUI dashboard (server list, latency graph, quota gauge)
- [ ] Config file + profiles (`~/.config/neovpn/config.toml`)
- [ ] Import of browser quota state (`center.json`)
- [ ] Server-side score display + latency histogram
- [ ] Retry/backoff policies for the trial API

## Architecture

```
┌─────────────┐   HTTPS    ┌──────────────────────┐
│  neovpn CLI │──────────▶ │ vpncenter.neobrowser │  locations / trial / quota
│  (or app)   │            └──────────────────────┘
│             │   dlopen
│  ┌──────────▼───────────┐
│  │ libmimic(.so/.dll)    │  Mimic protocol: TLS1.3 + mTLS (+PQE, +ECH)
│  │  CreateTunnel         │──────────────▶ ams-7.neobrowser-vpn:443
│  │  ConnectTunnel        │                 (Fort-Funston CA / *.tentanetworks.com)
│  │  ConnectSocket(fd,    │
│  │     host, PORT, id)   │
│  └──────────┬───────────┘
│             │ bridged loopback fds (one per proxied connection)
│  ┌──────────▼───────────┐      ┌──────────────┐
│  │ local SOCKS5 proxy    │◀────▶│ any app /    │
│  │ + blocklists + rules  │      │ tun2socks    │
│  └──────────────────────┘      │ (system-wide)│
└────────────────────────────────┴──────────────┘
```

Android variant: the same `libmimic.so` (arm64, from the Neo APK) is loaded
from a Kotlin `VpnService`; the service's TUN fd traffic is routed through
`ConnectSocket` bridging (or a local SOCKS front end + tun2socks library).
