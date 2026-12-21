# Architecture

## Big picture

```
            +--------------------------------------------------+
            |                  neovpn CLI                        |
            |   up  |  down  |  status  |  servers  |  blocklist |
            +------------------------+-------------------------+
                                     |
                               app.Load()
                                     |
        +--------------+------------+------------+--------------+
        |              |            |            |              |
  +-----v-----+  +-----v----+  +---v-------+ +--v---------+ +--v---------+
  | config    |  | dnsblock |  | split     | | servers    | | tunnel     |
  | loader    |  | engine   |  | engine    | | registry   | | backends   |
  +-----------+  +----------+  +-----------+ +------------+ +------------+
                                                                     |    |
                                              wireguard (wg-quick)      socks5 proxy
                                              system-wide, Linux        userspace, any OS
```

## Package guide

| Package | Responsibility |
|---|---|
| `internal/config` | load/validate `config.toml`, profiles, defaults |
| `internal/dnsblock` | blocklist parsing (hosts + Adblock syntax) and matching |
| `internal/split` | split-tunneling rule engine |
| `internal/servers` | registry, region filter, latency pings, best-server pick |
| `internal/tunnel` | backends: `wg-quick` (Linux system-wide) and SOCKS5 forwarding |
| `internal/app` | composition root: builds the engines for one profile |
| `cmd/neovpn` | CLI (up / down / status / servers / blocklist) |

## SOCKS5 backend data flow (per connection)

```
client CONNECT
    |
    v
[handshake] -- bad version / unsupported cmd --> reply + close
    |
    v
[blocklist check] -- blocked -----------------> reply 0x02, log
    |
    v
[split decision] --------------------------------+
    |            |                                |
    v            v                                |
 direct rule   tunnel + upstream set       tunnel, no upstream
    |            |                                |
    v            v                                v
 dial directly  dial via upstream SOCKS5      dial directly
    +------------+--------------------------------+
                 |
                 v
             relay bytes both ways
```

## Semantics

- **Blocklist matching** is exact with an automatic `www.`-prefix variant
  (hosts-file semantics): an entry blocks the domain itself and `www.`
  of it, but not arbitrary subdomains. Lists that want subdomains must
  list them (as public hosts lists do).
- **Split evaluation order**: `direct` rules first, then `tunnel` rules,
  then the profile default. Direct rules therefore act as exceptions.
- **Domain patterns**: `example.com` matches the domain and all
  subdomains; `*.example.com` matches subdomains only.
- **CIDR rules** (`192.168.0.0/16`) match the destination IP when it is
  known (raw-IP SOCKS5 targets, or future DNS-resolved flows).
- If no **upstream** is configured, the SOCKS backend dials everything
  directly and acts as a standalone ad-blocking proxy.

## Platform notes

- **Linux**: the wg-quick backend drives the standard wireguard-tools
  (kernel interface, system-wide routes/DNS).
- **Windows** (planned): embed wireguard-go + the wintun driver, or drive
  the official WireGuard service over its documented IPC.
- **Android** (planned): `VpnService` hosting the official
  `com.wireguard.android:tunnel` library; same config.toml profiles,
  blocklists and split rules as the CLI.
