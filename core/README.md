# core — clean-room C bindings for the Neo browser's VPN engine

This directory contains the *interface contract* between the Neo browser's
VPN tunnel engine (`libmimic.so` / `libmimic.dll` / `libmimic.dylib`,
v7.0.21-5f3fe27) and independent clients. Everything here was recovered by
static analysis and validated against live Mimic nodes — see
[docs/ANALYSIS.md](../docs/ANALYSIS.md). No upstream source code is
reproduced.

## Contents

| File | Purpose |
|---|---|
| `src/mimic_abi.h` | The complete C ABI: feedback struct (6 callbacks), tunnel settings, DNS config, server-probing descriptor, all 12 exported functions, plus the symbol/dispatcher address map |
| `src/harness.c` | A validated driver that exercises the full path: `CreateTunnel → ConnectTunnelV2 (mTLS) → ConnectSocket (fd bridge) → HTTP through the tunnel → DisconnectTunnel` |

## Building the harness

```sh
cd core/src
cc -O2 -o harness harness.c -ldl
```

You also need the certificate material next to the binary (`client_ca.pem`,
`client_crt.pem`, `client_key.pem` — request a bundle with the unauthenticated
trial endpoint; `internal/center` does exactly that from Go):

```sh
uuid=$(cat /proc/sys/kernel/random/uuid)
curl -s "https://vpncenter.neobrowser.ai/api/desktop/v1/trial?uuid=$uuid&is_default_browser=true&product_code=neo801&browser_state=default" \
  | python3 -c 'import json,sys,base64 as b; d=json.load(sys.stdin)["data"]; print(b.b64decode(d["ca"]).decode())' > client_ca.pem
# repeat for crt -> client_crt.pem and key -> client_key.pem
```

## Running it

```sh
# node list: https://vpncenter.neobrowser.ai/api/mobile/v1/locations
./harness /opt/neo/neo/libmimic.so 152.233.12.97 443 93.184.216.34 80
```

Expected trace: `[cb version] 7.0.21-5f3fe27`, status callbacks 4 → 5
(connecting → connected), then an `HTTP/1.0 200` response through the tunnel.

## Known pitfalls (mimic_abi.h + ANALYSIS.md §6.2)

- The `MimicFeedBack` struct must live in static/heap memory for the whole
  tunnel lifetime (the engine's statistics goroutine calls it later).
- Never `fork()` after loading the engine — it embeds a Go runtime.
- Destinations must be pre-resolved IP literals; the engine does not resolve
  DNS on the free tier.
- `QuotaStatus` / `ThrottleStatus` callback shims exist in the engine but are
  dead code in this build (no xrefs) — quota arrives via the HTTP API.
