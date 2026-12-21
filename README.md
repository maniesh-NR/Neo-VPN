# NeoVPN

NeoVPN is an open-source, system-level VPN client built on **standard protocols** — WireGuard and SOCKS5 today, with OpenVPN planned — featuring built-in **ad and tracker blocking**, **split tunneling**, and **latency-aware server selection**.

The core engine and CLI are written in Go: one small static binary, two tiny dependencies, runs anywhere Go runs. On Linux the WireGuard backend gives you a real system-wide tunnel; on Windows and macOS (and Linux too) the SOCKS5 backend works as a userspace forwarding proxy with the full feature set.

**Use NeoVPN with servers you are authorized to access** — your own VPS or homelab, your company's VPN, or any provider that gives you standard WireGuard/OpenVPN configs.

> **Independence note:** NeoVPN is an independent community project. It is not affiliated with, endorsed by, or derived from Neo Browser (neobrowser.ai), Norton, Gen Digital, or any other product with a similar name, and it does not use or extract any third party's VPN credentials.

## Features

- **WireGuard system-wide tunneling** on Linux via `wg-quick` — interface, routes and DNS managed by the standard tools you already trust
- **SOCKS5 forwarding mode** — a local SOCKS5 proxy on `127.0.0.1:1080` (any OS); point apps or browsers at it
  - **Ad & tracker blocking** at connect time: hosts-format and Adblock-style (`||domain^`) blocklists, from local files or URLs
  - **Split tunneling**: domain and CIDR rules decide tunnel vs direct; keep LAN and corporate traffic out of the VPN
- **Server registry**: list servers by region, ping them, pick the fastest automatically
- **Zero proprietary code**: MIT-licensed, no vendored binaries

## Status

| Feature | Linux | Windows / macOS | Android |
|---|---|---|---|
| WireGuard system-wide tunnel | working (`wg-quick`) | planned (wintun / wireguard-go) | planned (official tunnel library) |
| SOCKS5 proxy + blocking + split | working | working (builds anywhere Go runs) | n/a |
| Server registry / latency picking | working | working | planned |
| System DNS-level blocking | planned | planned | planned |

## Quick start

```bash
git clone https://github.com/maniesh-NR/Neo-VPN && cd Neo-VPN
go build -o neovpn ./cmd/neovpn
go test ./...

cp configs/config.example.toml config.toml   # edit to taste
./neovpn up -config config.toml               # SOCKS5 backend: runs in foreground
```

Then, in another terminal:

```bash
curl --socks5-hostname 127.0.0.1:1080 https://example.org   # through the proxy
./neovpn blocklist check doubleclick.net -config config.toml
```

The shipped starter list blocks common ad/tracker endpoints (54 domains); point `blocklists` at any hosts-format list file or URL to extend it.

### WireGuard, system-wide (Linux)

```bash
sudo apt install wireguard           # provides wg / wg-quick
# put your wg-quick config somewhere, e.g. /etc/neovpn/myserver.conf
./neovpn up -profile work -config config.toml
```

The interface persists after the command exits (like `wg-quick up`); `neovpn down` tears it down.

### Server selection

```toml
[profile.default]
servers = ["configs/servers.example.toml"]   # your own registry
```

```bash
./neovpn servers list -config config.toml
./neovpn servers ping -region eu -config config.toml
./neovpn servers best -config config.toml
```

## Security notes

- Credentials (e.g. upstream SOCKS5 username/password) live in your config file — keep it `chmod 600`. OS keychain integration is planned.
- The local SOCKS5 server binds to `127.0.0.1` by default; do not expose it without authentication (planned).
- See [SECURITY.md](SECURITY.md).

## Documentation

- [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) — components, data flow, rule semantics
- [docs/BUILDING.md](docs/BUILDING.md) — building, testing, cross-compiling, prerequisites
- [docs/ROADMAP.md](docs/ROADMAP.md) — Windows, Android, DNS-level blocking, kill switch, OpenVPN
- [android/](android/) — Android app skeleton

## Acceptable use

NeoVPN is for connecting to networks you are authorized to access. Do not use it to bypass the access controls of services you are not authorized to use.

## License

[MIT](LICENSE)
