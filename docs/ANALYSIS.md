# Norton Neo VPN — Reverse Engineering Analysis

> Full analysis of how the Norton Neo browser's built-in VPN works, down to the
> wire protocol and the C ABI of its tunnel engine. Everything below was
> recovered from the official Neo browser installers (Linux `.deb` and
> Windows `.exe`) using static analysis, Go type-metadata extraction and live
> experimentation. No Norton source code is reproduced in this repository.

## 1. Target

| | |
|---|---|
| Product | Norton Neo browser (`https://neobrowser.ai`), by Gen Digital |
| VPN | "built-in VPN ... 5 GB of free VPN data every month", unlimited when Neo is the default browser |
| Desktop engine | `libmimic.so` / `libmimic.dll` / `libmimic.dylib` — **v7.0.21-5f3fe27** (cgo shared library, Go) |
| Backend | Avast/Gen Digital "Mimic" protocol on Tenta VPN infrastructure (`*.tentanetworks.com`) |
| Installers | `https://neobrowser.ai/api/download/{windows,linux,mac-arm,mac-intel}` → `https://download.neobrowser.ai/installer/...` |

The Linux `.deb` (`NeoInstaller-amd64.deb`, ~158 MB) unpacks to `/opt/neo/neo/`:

```
chrome                        304 MB  main Chromium fork binary
resources.pak                  46 MB
libmimic.so                     7 MB  <-- the VPN tunnel engine (this repo's subject)
chrome-management-service      14 MB
libggml-vulkan.so.0 / libllama.so / libggml-*.so     local AI (llama.cpp)
chrome_crashpad_handler, icudtl.dat, locales, ...
```

## 2. Reconnaissance trail

1. `strings`/`rg -a` over the 304 MB `chrome` binary revealed the whole API
   surface (see §3) around a `[VpnCenterV2]` client log tag.
2. `libmimic.so` contains Go package paths:
   - `git.int.avast.com/mimic/mimic-core/...` — protocol core
   - `git.int.avast.com/mimic/mimic-socket/pkg/socket` — browser socket bridge
   - `git.int.avast.com/mimic/mimic-vpn-browser/export` — the C API
   - compiled with a **custom Go toolchain fork "go-pqe"** (post-quantum TLS)
3. GoReSym (Mandiant) extracted the full symbol table + Go type metadata from
   the stripped library — giving exact struct layouts (see §6).
4. Disassembly (`objdump`) of `main.*` cgo wrappers + `mimic-core` functions
   mapped the C ABI (see `core/src/mimic_abi.h`).
5. A C harness (see `core/src/harness.c`) drove the library against live nodes
   and validated every signature empirically.
6. **The browser itself was run headless under Xvfb** with an interposer
   library (`tools/mimicspy.c`) that logged every engine call — yielding the
   real tunnel parameters (see §6.1).

## 3. VPN Center API (`vpncenter.neobrowser.ai`)

All endpoints found as string constants in the `chrome` binary:

| Endpoint | Auth | Purpose |
|---|---|---|
| `GET api/mobile/v1/locations` | **none** | full server list (34 locations, 29 countries) |
| `GET api/desktop/v1/trial?uuid=<device>&is_default_browser=true&product_code=neo801&browser_state=default` | **none** | issue a 10-year mTLS client certificate (type `CERTGEN_V2_COMBO`) |
| `GET api/v1/quota/status?uuid=<device>` | **none** | quota: tier, used/limit bytes, period end |
| `GET api/desktop/v1/paid?uuid=&wallet_key=` | wallet key | paid/entitled flow |
| `GET api/v1/locations` | Bearer | locations (richer than mobile?) |
| `GET api/v1/nodes?location_key=N` | Bearer | node details: `node_ip`, `handshake_data`, `ech_public_key`, `remote_identifier`, `signature`, `signature_version` |
| `GET api/v1/cert` | Bearer (`X-Product-Code: neo801`) | certificate refresh |
| `POST api/v1/auth/refresh` | refresh token | token refresh (`device_creds{device_udid, device_password}`) |
| `POST api/v1/rewards/bonus` | none | quota bonuses (`{"uuid","grant_id":"browser_default"}` → +5 GB; verified live) |

The product code is **`neo801`**. The browser caches auth state in a local
`center.json` (`account_id`, `access_token`, `refresh_token`, `device_udid`,
`device_password`, `client_cert`, `client_key`, `cert_expires_at`); the
pre-trial cert response is stored encrypted (`v10` os_crypt, PBKDF2
"peanuts"/"saltysalt" on Linux) in `Vpn/pre_trial_client_auth`.

### Locations response (unauthenticated!)

```json
{
 "status": "OK", "type": "VPN_CENTER_API",
 "data": {"locations": [{
    "id": 2, "country": "Netherlands", "country_short": "NL", "city": "Amsterdam",
    "latitude": 52.370216, "longitude": 4.895168,
    "openvpns": [],
    "mimic": [{
        "id": "4", "node_alias": "ams-7", "ip_version": "4",
        "ip_address": "152.233.12.97", "port": "443",
        "frisky_port": 8989, "frisky_weight": 1, "score": 50 }],
    "proxies": []
 }]}}
```

34 Mimic nodes across: AR, AT, AU(×2), BE, BR, CA, CH, CO, DE, ES, FR, GR,
HU, IE, IT, JP, MX, NL, NZ, PL, PT, RO, SE, SG, TR, UK, US(×6), ZA.
Full snapshot with IPs: [data/locations.json](../data/locations.json).

### Trial certificates (unauthenticated!)

`GET /api/desktop/v1/trial?uuid=<any-uuid>` returns:

- `ca` — the **Fort-Funston CA** (self-signed, CN=Fort-Funston CA — the classic
  Tenta/OpenVPN CA name)
- `crt` — client certificate, `CN=<uuid>, OU=OpenVPN, O=Mobile VPN Users`, RSA-2048
- `key` — matching RSA-2048 private key (PKCS#8)
- `expires_at` — unix time (≈10 years)

These client certs are signed by the same CA that signs the servers'
`*.tentanetworks.com` (O=Tenta VPN Servers, OU=OpenVPN) certificates, and the
nodes accept them for mutual TLS on port 443.

### Quota (unauthenticated)

```json
{"throttle": false, "unlimited": false, "client_registered": true,
 "tier": "trial", "used_bytes": 0, "limit_bytes": 5368709120,
 "period_end_utc": "2027-01-01T00:00:00Z", "use_all_locations": true,
 "is_neobrowser": true, "is_mobile": false, "max_down_bps": null}
```

## 4. Other first-party services in the browser

- `identity.neobrowser.ai/api/auth` (DELETE-only — auth teardown), `/api/integration`, `/api/referral`
- `config.neobrowser.ai/configuration` — remote config
- `assets.neobrowser.ai/adblock/network-rules.json` — the browser's adblock list!
- `my-win.ff.avast.com/v1/query/get-exact-application-licenses` — Avast **VAAR**
  licensing (`walletKeys`, headers `Vaar-Header-Device-Id`, etc.). Free tier =
  "Neo Browser Default Free" license (PREAUTHTRIAL).
- `ip-info.ff.avast.com/v1/info` — geo lookup
- `urlite.ff.avast.com/v3/urlinfo` — scam/URL analyzer
- Browser VPN prefs: `navigator.vpn.connection.{enabled, auto_connect,
  kill_switch, active_server, show_in_toolbar, ...}`; settings WebUI at
  `chrome://neo-preferences/security/vpn`; the toolbar popup WebUI is
  `chrome://vpneo.top-chrome/`.

## 5. The Mimic protocol

`libmimic.so` implements Gen Digital's **Mimic** protocol (Avast SecureLine's
censorship-resistant transport). Confirmed properties:

- **Transport**: TLS 1.3 to node port **443** (cert `*.tentanetworks.com`,
  pinned Fort-Funston CA via `CACert` "legacy" mode), or **public-PKI +
  ECH** mode (`Domain` + `ech_public_key` from the authenticated nodes API —
  "ECH and custom CA (CACert) are mutually exclusive").
- **PQE**: post-quantum hybrid key exchange mixed into the TLS key schedule —
  Kyber512/MLKEM via `cloudflare/circl` (`SecP256r1+MLKEM768+X25519`,
  `SecP384r1+MLKEM1024`). PQE is optional: "PQE key NOT applied ... tunnel
  stays on classical TLS keys".
- **Framing**: multiplexed streams over the TLS channel. Messages seen in the
  binary: `Dial` (Address, AddressType, NetworkType, Port, StreamId), `Close`
  (StreamId), `Credentials` (username/password), `Error`, `Ping`/`Pong`
  (CRC8-nonce keepalive), `Hello` (Tango dance: "Incoming Tango Alice!" →
  "Tango complete! Unblocking dialer!"), handshake state machine
  `Greeted → Open` ("Protocol v%d: Transitioned from Greeted to Open").
- **Streams**: "weaver"/"looper" threads, per-stream flow control with
  receive windows, BDP estimation, `TCP_NOTSENT_LOWAT` tuning, BBR-like
  congestion control ("BBRoke at readStop").
- **Data plane**: per-socket bridging via `mimic-socket` — the browser hands
  raw socket fds to the library, which binds them to a loopback listener and
  dials the destination remotely (`Dial` message), piping data through the
  tunnel. "socket [%d] loopback refused a connection from %s, not the browser
  socket at %s" shows the bridge checks the peer.
- **frisky_port 8989**: alternate front — TLS to 8989 without ECH gets
  connection-reset (it's the ECH/obfuscation port, not plain TLS).
- Fallback DNS inside the library: 8.8.8.8, 8.8.4.4, 1.1.1.1, 1.0.0.1, 9.9.9.9.

Related documentation: `hma-anywhere`'s `docs/MIMIC.md` describes the same
protocol as "WireGuard-in-TLS1.3 with PQE (MLKEM1024-P384) and optional ECH"
for HMA's deployment.

## 6. The C API of libmimic (recovered — and validated live)

GoReSym recovered the cgo type metadata; disassembly + live testing produced
the exact signatures. Full header: `core/src/mimic_abi.h`.

```go
// Go type metadata (verbatim from the binary):
type CgoMimicFeedBack struct {   // 6 C function pointers, in this order:
    status               Status               // (ctx, state, tunnel, level)
    logger               Logger               // (ctx, char* msg)
    statistics           Statistics           // (ctx, bytes_in, bytes_out, delta_in, delta_out)
    throttle_status      ThrottleStatus       // (ctx, throttled, max_bps)
    quota_status         QuotaStatus          // (ctx, used, limit)
    on_disconnect_reason OnDisconnectReason   // (ctx, reason, tunnel)
}

type wrapper.DialerConfig struct {  // the tunnel configuration:
    id, Domain, CACert, ClientCert, ClientKey string
    Credentials *DialerCredentials               // {Username, Password}
    DNSConfig  *DNSConfig                        // {IPs, Hostnames, Mode, DNSSEC, TLS}
    ConnectTimeout time.Duration; StrictPQE bool; StrictPQETimeout time.Duration
    SessionID []uint8; ECHConfigList []uint8; ECHOuterServerName string
    SkipTLSVerify bool; ...
}
```

```c
/* Validated C signatures: */
int64_t CreateTunnel(const CgoMimicFeedBack*, void* context);            /* -> tunnel id */
int64_t ConnectTunnelV2(const char* host, int64_t port, uint64_t id,
                        const CgoTunnelSettings*, const void* ech, int32_t ech_len);
/* *** THE CORRECTED SIGNATURE (this was the last blocker) *** */
int64_t ConnectSocket(int64_t fd, int64_t af /*2|10*/, int64_t net /*1=TCP,2=UDP*/,
                      const char* host, int64_t PORT, uint64_t id);
void     GetSharedLibVersion(void (*cb)(const char*));
void     SetLogLevel(int); void SetLogFile(const char*);
int64_t  SetDNSConfig(uint64_t id, void* dns);
int64_t  GetFastestServer(void* probing_info_array, int64_t count);
int64_t  DisconnectTunnel(uint64_t id, void* reason16);  /* + ReleaseTunnel, DetachSocket */
```

`CgoTunnelSettings` layout (offsets from `main.makeDialerConfig`):
`+0x00 reserved, +0x08 domain, +0x10 ca_cert, +0x18 client_cert, +0x20 client_key,
+0x28 username, +0x30 password, +0x38 dns_settings, +0x40 int64* connect_timeout`.

### 6.1 How the final blocker was cracked (2026-12-20)

The harness used to fail with `remote dial error` on every `Dial`. Two live
experiments closed the gap:

1. **Run the browser and capture its calls.** The Linux Neo build runs fine
   under `Xvfb` in a container. Enabling the VPN is enough to flip the
   service on (`navigator.vpn.connection.enabled=true` + auto-connect prefs
   in `Preferences`; the toolbar popup lives at `chrome://vpneo.top-chrome/`
   — reachable by clicking the toolbar shield at window x≈1141, y≈60 at
   1280×900). A wrapper library (`tools/mimicspy.c`) was installed as
   `libmimic.so` with the original renamed to `libmimic_real.so`; it logs
   every engine call the browser makes:
   ```
   ConnectTunnel(host=103.107.199.90, port=443, id)
     settings: domain=<NULL> ca(len=1459)="-----BEGIN CERTIFICATE..."
              ccrt(len=1370)="..." ckey(len=1703)="..."
              user=<NULL> pass=<NULL> dns=(nil)
   ConnectSocket(fd=23, af=2, net=1, dest=104.26.9.225, ...) -> 115
   ```
2. **Disassemble the browser's call site** (`net/socket/navigator/vpn/`)
   which loads the port into `r8` as a **uint16 from the sockaddr** — proving
   the 5th parameter is the destination PORT, and `host` is a bare
   hostname/IP (the browser pre-resolves DNS and passes an IPv4 literal).

Conclusions (all verified live):

- The **free tier uses NO Mimic Credentials**: `username=NULL`, `password=NULL`.
- **No SNI/Domain** is passed (`domain=NULL`) — plain IP + Fort-Funston CA.
- **No DNS override** (`dns_settings=NULL`).
- With the corrected port argument the data plane works: full HTTPS pages
  load through the tunnel (`HTTP/200`, 0.5 MB from github.com through
  ams-7 in testing).

### 6.2 Known pitfalls for anyone re-implementing

- **Callback/settings lifetime**: `CreateTunnel(fb, ctx)` keeps the `fb`
  pointer for the lifetime of the tunnel. It must live in static/heap
  memory (a stack local dies when the connecting function returns and the
  Go statistics goroutine later calls into garbage → SIGSEGV inside
  `_Cfunc_DispatchStatistics`).
- **Never `fork()` after loading the engine** — it embeds a Go runtime
  (threads + locks). Use `pthread` per connection instead.
- The engine resolves nothing: give it resolved IPs (like the browser).
  Remote DNS through the node is possible (`Dial` accepts hostnames for
  the authenticated tier) but the free flow pre-resolves locally.

## 7. What works today (validated live, 2026-12-20)

- [x] Full server list without authentication (34 locations / 29 countries)
- [x] Trial certificate issuance without authentication (10-year mTLS cert)
- [x] Quota readout without authentication (5 GB free; +5 GB via
      `POST api/v1/rewards/bonus {"uuid","grant_id":"browser_default"}`)
- [x] **Tunnel connects** to every tested node (ams-7, dtw-1, sin-4, fra-5,
      hnd-*) on port 443: TLS 1.3 + mTLS + Mimic `Greeted → Open` handshake
      complete, status callbacks fire (4=connecting → 5=connected)
- [x] **Data plane works**: `ConnectSocket(fd, AF_INET, TCP, host, PORT, id)`
      bridges sockets; full HTTPS responses retrieved through the tunnel
      (engine v7.0.21-5f3fe27, both in-harness and in the SOCKS5 client)
- [x] **SOCKS5 proxy client** (`neovpn proxy`) with adblock + tracker
      blocking and per-domain split tunneling — all proven with live
      traffic (HTTP 200 through ams-7; blocklist hits; direct bypass)

## 8. What is still missing (see ROADMAP)

- Native Windows/Android builds of the front end (the engine itself ships
  as `libmimic.dll` in the Windows Neo installer and as an arm64
  `libmimic.so` inside the Android APK `com.norton.neo`; the C core is
  already written portably with `#ifdef _WIN32`).
- System-wide mode (tun2socks) and the Android `VpnService` wiring.
- The paid flow (`api/desktop/v1/paid?uuid=&wallet_key=` + Avast VAAR
  licensing with the `saltiestsaltiest`-salted device fingerprint) remains
  documented-but-unimplemented; the free tier does not need it.
- The authenticated `api/v1/*` endpoints (`locations`, `nodes` with
  `handshake_data`/`ech_public_key`, `auth/refresh` with
  `device_creds{device_udid,device_password}`) exist in the binary but
  404 on the live server — reserved for the paid tier.

## 9. Tooling used

- `dpkg-deb`, `ar`, `strings`, `objdump`, `openssl s_client` (binutils/standard)
- [GoReSym](https://github.com/mandiant/GoReSym) — Go symbol/type recovery
- `tools/offset_dump.py` — binary window-dump helper (this repo)
- `tools/xref_scan.py` — ELF relocation-aware LEA cross-reference scanner (this repo)
- `tools/dis_range.py` — capstone disassembler with RIP-relative string annotations (this repo)
- `tools/mimicspy.c` — the drop-in engine interposer that captured the
  browser's real tunnel parameters (this repo)
- `core/src/harness.c` — the validated driver (this repo)
- Reference projects: [opera-proxy](https://github.com/Snawoot/opera-proxy),
  [FoxyVPN](https://github.com/Vauth/FoxyVPN), [hma-anywhere](https://github.com/charindithjaindu/hma-anywhere)
