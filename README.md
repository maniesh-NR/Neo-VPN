# NeoVPN

<div align="center">

# NeoVPN

**Standalone client for the [Norton Neo](https://neobrowser.ai) browser's built-in VPN — independent of the browser.**

Free VPN network, 34 Mimic nodes in 29 countries · Windows · Linux · Android

*Same idea as [opera-proxy](https://github.com/Snawoot/opera-proxy) and [FoxyVPN](https://github.com/Vauth/FoxyVPN) — but for Norton's Neo browser.*

</div>

---

## What this is

The Norton Neo browser (by Gen Digital) ships a free "built-in VPN" (5 GB/month,
unlimited if Neo is your default browser). This project makes that VPN usable
**outside the browser**:

- a **CLI** (`neovpn`) that lists servers, registers your device, fetches the
  free-tier certificate and drives the tunnel engine,
- the recovered **C ABI** of Neo's own tunnel engine (`libmimic`), including a
  working test harness,
- an **Android scaffold** (Kotlin `VpnService` + the engine via JNI) with
  native per-app split tunneling,
- full **reverse-engineering documentation** of the VPN Center API and the
  Mimic protocol (see [docs/ANALYSIS.md](docs/ANALYSIS.md)).

The tunnel engine is Gen Digital's `libmimic` — a Go implementation of their
**Mimic** protocol (TLS 1.3 + mTLS + post-quantum Kyber/MLKEM key exchange,
multiplexed streams, optional ECH) running on Tenta VPN infrastructure.
`neovpn` loads the same library the browser uses; no Norton code is
redistributed — you extract it from your own Neo installation
(`scripts/extract_libmimic.sh`).

## Status

| What | State |
|---|---|
| Server list (34 locations / 29 countries) | **working, unauthenticated** |
| Device registration + 10-year mTLS cert (free tier) | **working, unauthenticated** |
| Quota readout (5 GB/month) | **working, unauthenticated** |
| Tunnel connect (TLS 1.3 + mTLS + Mimic handshake) | **working** against live nodes |
| Socket bridging through the tunnel | engine API working; remote dials pending one missing device-auth step — see [docs/ROADMAP.md](docs/ROADMAP.md) |
| SOCKS5/HTTP front, adblock, split tunneling | designed + scaffolded (ROADMAP) |

Everything up to the data plane is proven live: the harness connects to
Amsterdam/Detroit/Frankfurt/Tokyo nodes, completes the Mimic
`Greeted → Open` handshake, streams status/quota/statistics callbacks.
The one remaining gap (dial authorization) is precisely documented with
everything needed to finish it.

## Quick start

```bash
# 1) grab the tunnel engine from the official Neo .deb (~160 MB download)
./scripts/extract_libmimic.sh .

# 2) explore the API (no auth needed)
python3 scripts/api_probe.py locations      # 34 nodes
python3 scripts/api_probe.py trial          # writes /tmp/neovpn_{ca,crt,key}.pem
python3 scripts/api_probe.py quota          # 0 / 5 GB used

# 3) drive the tunnel engine
cd core && make
./harness ./libmimic.so 152.233.12.97 443 example.com:80   # ams-7 (Amsterdam)
```

Expected output (working tunnel):

```
[harness] GetSharedLibVersion(cb) = 0x0        -> cb prints v7.0.21-5f3fe27
[harness] CreateTunnel(feedback, NULL) = 0x...
[CB logger    ] [T-1] -- tunnel connecting to [152.233.12.97:443]
[CB status    ] state=4
[CB logger    ] [T-1] -- tunnel connected to [152.233.12.97:443]
[CB status    ] state=5
[harness] wrote 68 bytes request
[CB logger    ] [T-1] -- mimic dial failed: remote dial error   <- see ROADMAP
```

## Current server list (snapshot 2026-12-20)

AR Buenos Aires · AT Vienna · AU Perth/Sydney · BE Brussels · BR São Paulo ·
CA Vancouver · CH Zurich · CO Bogotá · DE Frankfurt · ES Barcelona · FR Paris ·
GR Athens · HU Budapest · IE Dublin · IT Milan · JP Tokyo · MX Querétaro ·
NL Amsterdam · NZ Auckland · PL Warsaw · PT Lisbon · RO Bucharest ·
SE Stockholm · SG Singapore · TR Istanbul · UK London ·
US Dallas/Detroit/LA/Miami/NY(+2) · ZA Johannesburg

Full JSON with IPs: [data/locations.json](data/locations.json).

## Repository layout

```
core/            C client — recovered ABI header, test harness, CLI
  src/mimic_abi.h     recovered C ABI of libmimic (the crown jewels)
  src/harness.c       validated driver (dlopen + callbacks + tunnel + socket)
  src/neovpn_cli.c    full CLI (list / quota / connect)
scripts/         extraction + API clients
tools/           RE tooling (offset_dump.py)
docs/            ANALYSIS.md · ROADMAP.md · (protocol writeups)
android/         Android app scaffold (VpnService + JNI + split tunneling)
data/            server list snapshot
```

## Features (implemented + planned)

- **Server selection** — list 34 locations with scores; auto-select fastest
  (`GetFastestServer` / latency probing) — *planned*
- **Ad blocking** — reuse Neo's own blocklist
  (`assets.neobrowser.ai/adblock/network-rules.json`) plus EasyList/OISD at the
  proxy layer — *planned*
- **Tracker blocking** — EasyPrivacy — *planned*
- **Split tunneling** — per-app on Android (`VpnService` native), per-domain
  at the proxy layer, per-app via cgroups/nftables on Linux — *planned*
- **Kill switch**, **auto-connect on untrusted Wi-Fi**, **DoH**, **quota
  gauge**, **multi-hop**, PAC generation, TUI dashboard — *planned*
- See [docs/ROADMAP.md](docs/ROADMAP.md) for the full list and architecture.

## Legal

This is an independent interoperability/research project, not affiliated with
or endorsed by Gen Digital. It redistributes **no** Norton/Avast code or
binaries — `libmimic` is extracted by each user from their own legitimate
installation. The free tier's 5 GB/month quota and Norton's Terms of Service
apply to anyone using these services; treat this as you would the browser's
own VPN. Nothing here bypasses payment or licensing.

See [DISCLAIMER.md](DISCLAIMER.md). License: [MIT](LICENSE).

## Acknowledgements

- [opera-proxy](https://github.com/Snawoot/opera-proxy) — the template for this kind of project
- [FoxyVPN](https://github.com/Vauth/FoxyVPN) — Firefox VPN standalone client (MASQUE)
- [hma-anywhere](https://github.com/charindithjaindu/hma-anywhere) — documented Mimic on HMA's backend
- [GoReSym](https://github.com/mandiant/GoReSym) — Go symbol/type recovery
- [REA](https://github.com/morluto/rea) — RE tooling for agents (methodology reference)
