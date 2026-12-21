# Roadmap

## Phase P0 — core skeleton (done)

- [x] Config + profiles (TOML), validation, defaults
- [x] SOCKS5 forwarding backend with blocklist + split decisions (unit + integration tested)
- [x] wg-quick backend (Linux, system-wide)
- [x] Server registry, region filter, latency-based best pick (tested)
- [x] CLI: up / down / status / servers / blocklist
- [x] Starter ad/tracker blocklist (hosts format)

## Phase P1 — DNS-level blocking

- [ ] Local DNS forwarder (UDP/TCP :53) that resolves via DoH upstreams and
      answers `0.0.0.0` for blocked domains — makes blocking system-wide
      instead of proxy-scoped
- [ ] Linux: per-profile integration with systemd-resolved / NetworkManager
- [ ] Windows: NRPT rules

## Phase P2 — Windows

- [ ] Native service wrapping wireguard-go + wintun (or the official
      WireGuard service via its documented IPC)
- [ ] Tray UI: profile switching, connect on boot, status

## Phase P3 — Android

- [ ] `VpnService` hosting the official WireGuard tunnel library
      (`com.wireguard.android:tunnel`)
- [ ] Import the same `config.toml` profiles, blocklists and split rules
      as the CLI
- [ ] Per-app split tunneling via `VpnService.addAllowedApplication` /
      `addDisallowedApplication`
- [ ] Foreground service with connection status and blocked-domain counters

## Phase P4 — reliability & privacy

- [ ] Kill switch: nftables (Linux) / Windows Firewall rules that only allow
      traffic via the tunnel while it is up
- [ ] Auto-connect on untrusted Wi-Fi (NetworkManager / WinRT / Android
      `ConnectivityManager`)
- [ ] OS keychain credential storage (Windows Credential Manager, libsecret,
      Android Keystore)
- [ ] Authentication for the local SOCKS5 listener (username/password)

## Phase P5 — protocols & providers

- [ ] OpenVPN backend (drive the `openvpn` binary via its management socket)
- [ ] Provider config importers (any provider that emits standard
      WireGuard/OpenVPN configs)
- [ ] Latency history and server scoring
