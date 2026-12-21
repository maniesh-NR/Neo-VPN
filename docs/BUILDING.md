# Building

## Prerequisites

- Go 1.21 or newer — https://go.dev/dl/
- For the WireGuard backend on Linux: `wireguard-tools`
  (`sudo apt install wireguard` on Debian/Ubuntu)

## Build and test

```bash
go build -o neovpn ./cmd/neovpn
go test ./...
go vet ./...
```

## Cross-compile (the SOCKS5 backend works everywhere Go runs)

```bash
GOOS=windows GOARCH=amd64 go build -o neovpn.exe ./cmd/neovpn
GOOS=darwin  GOARCH=arm64 go build -o neovpn-darwin ./cmd/neovpn
```

Note: the module path is lowercase (`github.com/maniesh-nr/neo-vpn`).
GitHub URLs are case-insensitive, so clones and builds work from the
`maniesh-NR/Neo-VPN` repo URL unchanged.

## Android

Open `android/` in Android Studio (JDK 17, AGP 8.x) or run
`./gradlew assembleDebug` from that directory. The skeleton app builds
standalone; the tunnel wiring arrives in phase P3 — see
[ROADMAP.md](ROADMAP.md).
