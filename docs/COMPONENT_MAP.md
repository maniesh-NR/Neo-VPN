# Neo Browser — Component Map for the Targeted Functionality

This document maps every part of the **Norton Neo browser** (Gen Digital, `neobrowser.ai`)
that implements the functionality NeoVPN targets:

| # | Targeted functionality | Present in Neo Browser as |
|---|---|---|
| F1 | Global VPN tunnel | VPNeo popup + `vpn_service`/`vpn_manager` + network-service `VpnController` + `libmimic.so` (Mimic protocol) |
| F2 | AdBlock | eyeo Chromium SDK (`components/adblock/**`) + `adblock_service` + stream adblock |
| F3 | Tracker blocking | Privacy-protection stack (URL-param stripping, anti-fingerprinting, cookie banners, forget-on-close) |
| F4 | Split tunneling | Per-tab tunnel nodes + per-domain rules + per-socket `ConnectSocket` bridge + auto-connect coordinators |
| F5 | Server selection | Location pickers + `GetFastestServer`/`GetOptimalServer` + VPN Center locations/nodes APIs |

Everything below was recovered **statically** from the official Linux installer
(`NeoInstaller-amd64.deb`, unpacked to `/opt/neo/neo/`) plus the public, unauthenticated
backend APIs. No decompiled source code is reproduced — only file names, symbol names,
interface definitions, wire formats and behavioral descriptions that constitute
interoperability documentation. Protocol/ABI-level detail of the tunnel engine is in
[ANALYSIS.md](ANALYSIS.md); this file stays at the *component* level.

---

## 1. How this map was produced (evidence trail)

| Evidence | Technique |
|---|---|
| `chrome` (317 MB, stripped ELF) | `rg -a` keyword search; `DCHECK`/assert message strings embed the original source file paths (e.g. `chrome/browser/navigator/vpn/vpn_manager.cc`), which survive stripping and give an exact map of the fork's source tree |
| `resources.pak` (47.7 MB, Chromium pak v5) | custom parser (`tools/pak_extract.py` in this repo, format from Chromium `ui/base/resource/data_pack.cc`): v5 header is 12 bytes — `u32 version`, `u8 encoding`, 3 padding, `u16 resource_count` @8, `u16 alias_count` @10; index is `(count+1) × {u16 id, u32 offset}`; 7234 resources, 566 aliases; ~4583 resources are gzip-compressed JS/HTML bundles |
| `libmimic.so` (7.2 MB, stripped Go cgo) | `nm -D` export table; GoReSym symbol/type recovery (see [ANALYSIS.md](ANALYSIS.md)) |
| Backend APIs | live `GET` requests (all unauthenticated endpoints) |
| Windows installer | earlier analysis of `NeoSetup.exe` (OLE compound file): same component set, `libmimic.dll` instead of `libmimic.so` |

Pak resources are addressed by numeric ID; the IDs cited below were identified by
content. To re-verify any of them: extract `resources.pak` and `grep` the cited
keywords.

---

## 2. Install layout — what every file is

`/opt/neo/neo/` after unpacking the `.deb`:

| File | Size | Role | Relevant to |
|---|---|---|---|
| `chrome` | 317 MB | Main Chromium-fork binary. Runs **all** process types: browser process, network service (`--type=utility`), renderer, GPU. Contains the whole Neo layer: `chrome/browser/navigator/**`, `services/network/navigator/**`, WebUI handlers, `components/adblock/**` (eyeo SDK) | F1–F5 |
| `libmimic.so` | 7.2 MB | The VPN tunnel engine. Go cgo shared library (Avast "Mimic" protocol core, `mimic-vpn-browser/export` C API), v7.0.21-5f3fe27. Loaded by the network service at runtime (`Failed to load required mimic symbol: …` error string in `chrome`) | F1, F4, F5 |
| `resources.pak` | 47.7 MB | All WebUI HTML/JS/CSS, icons, localized strings. Includes the VPNeo popup, privacy-protection panel, Neo settings page and the eyeo injected scripts (IDs cited below) | F1–F5 (UI layer) |
| `chrome-management-service` | 13.7 MB | Management/daemon executable. Contains **no** VPN/adblock strings — not part of the targeted functionality | — |
| `libqt5_shim.so` / `libqt6_shim.so` | 26/28 KB | Single export `CreateQtInterface` — desktop-integration shim (Qt host interop). Not VPN functionality | — |
| `libggml-base/cpu/vulkan.so.0`, `libllama.so` | 8–33 MB | llama.cpp stack for the browser's on-device AI ("magic chat"). Not VPN functionality | — |
| `chrome_crashpad_handler`, `chrome-sandbox`, `icudtl.dat`, `v8_context_snapshot.bin`, `locales/*.pak`, `MEIPreload/`, `*.pak` (100/200% scale) | — | Standard Chromium infrastructure | — |
| `default-app-block` | 453 B | GNOME "blocked default applications" XML (registration metadata) — **not** an adblock list | — |
| `neo-browser` | — | Bash wrapper (standard Chromium launcher); `exec -a "$0" "$HERE/chrome"` | — |
| `cron/neo-browser`, `apparmor.d/` | — | Autostart / AppArmor profile | — |

Neo's custom `chrome://` WebUI hosts found in the binary:
`chrome://vpneo.top-chrome/` (VPN popup), `chrome://vpn-auto-connect-consent.top-chrome/`,
`chrome://privacy-protection.top-chrome/`, `chrome://neo-preferences/`,
`chrome://neo-referral`, `chrome://neo-thank-you`, `chrome://neo-custom-feed`,
`chrome://neo-custom-auth`, `chrome://magicchat`, `chrome://magicbox`.

---

## 3. F1 — VPN tunnel

### 3.1 WebUI layer: the VPNeo popup

**`resources.pak` ID 28213 (HTML) + ID 28214 (JS)** — served at
`chrome://vpneo.top-chrome/`. A 374 px wide toolbar popup written with Lit
(`chrome://resources/lit/v3_0/lit.rollup.js`) + generated Mojo bindings
(`chrome://resources/mojo/mojo/public/js/bindings.js`).

Custom elements defined in ID 28214 (each is one panel/widget of the popup):

| Element | What it does |
|---|---|
| `vpneo-app` | popup root; owns the page handler proxy and top-level navigation |
| `vpneo-vpn` / `vpneo-connection` / `vpneo-connections` | the on/off control, a single connection card, and the list of **active per-tab/edge connections** |
| `vpneo-location` / `vpneo-locations` / `vpneo-country-flag` | server picker (location list, current location row, country flag art) |
| `vpneo-data-usage` | free-quota / data-used meter |
| `vpneo-error` | error states (incl. untrusted-WiFi warning, proxy detected, kill switch) |
| `vpneo-settings` | settings entry point (`openVpnSettingsPage`) |
| `vpneo-always-use-vpn` | the "Always use VPN" per-domain rule manager (see §5.3) |
| `vpneo-interface` | interface/summary strip |
| `vpneo-header`, `vpneo-reward`, `vpneo-feedback` | header, quota-reward promo (e.g. World Cup), feedback launcher |

### 3.2 Mojo control plane

Two interfaces, both bound from the popup JS (ID 28214):

**`navigator.vpn.mojom.PageHandler`** (WebUI → browser process). Full method set,
recovered from the generated bindings:

```
SetPage                        register the client page
ConnectOptimal | ConnectCity | ConnectCountry | ConnectIp   start a tunnel
Disconnect | DisconnectAll | DisconnectTab                    stop tunnels
GetVpnServersList | GetOptimalServer                          server selection
SetTabNodeCity | SetTabNodeOptimal | ClearTabNode            per-tab node control
GetVpnConnections                                            active connections
AddVpnDomainRule | RemoveVpnDomainRule | GetVpnDomainRules    per-domain rules
GetFreeQuotaInfo | GetLicenseData                           quota / licensing
OpenVpnSettingsPage | OpenProxySettings | OpenFeedbackUi
MakeDefaultBrowser | ShowUi | DismissWorldCupPromo
```

**`navigator.vpn.mojom.Page`** (browser → WebUI events):
`VpnConnectionsChanged`, `VpnLocationsChanged`, `VpnOptimalLocationChanged`,
`FreeQuotaInfoChanged`, `LicensingDataChanged`, `ShowVpnSettingsPage`.

**`network.mojom.VpnController` / `VpnControllerObserver`** — the bridge into the
**network service** (bound from the popup JS as well, so the WebUI can observe
network-process tunnel state directly). Observer methods include
`OnActiveVpnTunnelChanged` and `OnFastestServerProbed`; the JS also obtains a
`getConnectionErrorEventRouter()` for tunnel error events.

A third, smaller interface **`vpn.mojom.Page/PageHandler/PageHandlerFactory`**
also exists in the `chrome` binary — the settings-page bindings the popup's
`OpenVpnSettingsPage` deep-links into (its JS bundle is lazily loaded, so it was
not among the statically identified pak resources).

### 3.3 Browser-process services (inside `chrome`)

Original source paths (from `DCHECK` strings in the binary) and their roles:

| Source file (under `chrome/browser/navigator/vpn/`) | What it does |
|---|---|
| `vpn_service.cc` | implements `navigator.vpn.mojom.PageHandler` — the Mojo façade between the popup/settings UI and the manager |
| `vpn_manager.cc` | central state machine: owns tunnels, applies per-tab/domain rules, raises `ConnectionStatus`/`ErrorCode` to the UI, kill-switch and proxy-detection handling |
| `vpn_center_v2_client.cc` | HTTP client of the **VPN Center backend** (`https://vpncenter.neobrowser.ai`): device registration/auth, trial & paid certificate issuance, quota, license refresh. Caches auth state in `center.json` (`account_id`, `access_token`, `refresh_token`, `device_udid`, `device_password`, `client_cert`, `client_key`, `cert_expires_at`, plus `client_auth` / `pre_trial_client_auth` blobs). Log tag `[VpnCenterV2]` |
| `vpn_center_v2_locations_client.cc` | fetches and caches the server list (locations + Mimic nodes) that feeds server selection |
| `vpn_free_quota_service.cc` | tracks the 5 GB free tier. Consumes the *mimic snapshot* of transferred bytes from the tunnel statistics — log `[VPN Quota] Rejecting malformed mimic snapshot: used=…`; on exhaustion disconnects with reason string `Disconnect: free quota exhausted (mimic)` |
| `vpn_reward_and_quota_sync.cc` | quota bonus grants from the backend (`api/v1/rewards/bonus`, e.g. `browser_default`, `world_cup_2026_browser_default`) — log tag `[VPN Reward]` |
| `vpn_tab_node_manager.cc` | per-tab tunnel-node registry (the core of split tunneling, §5.1) |
| `detached_vpn_web_contents.cc` | creates **headless WebContents whose entire traffic goes through a specific tunnel** (used by the price comparer, §5.4) |
| `per_tab_vpn_navigation_redirect_throttle.cc` | `content::NavigationThrottle` that re-routes a tab's navigation into the tab's assigned VPN node |
| `sensitive_site_vpn_navigation_throttle.cc` | force-enables VPN on sensitive sites (banking etc.); telemetry counter `sensitive_site_vpn_blocked` |
| `streaming_vpn_auto_connect_coordinator.cc`, `streaming_vpn_navigation_throttle.cc`, `streaming_vpn_broadcaster_rules.cc` | auto-connect VPN when the user visits streaming services; the *broadcaster rules* file holds the per-broadcaster catalog (which sites count as "streaming" per region) |
| `category_vpn_auto_connect_coordinator.cc` | generalizes auto-connect to arbitrary site categories |

Licensing (paid tier): `vpn_center_v2_client.cc` talks to Avast **VAAR**
(`https://my-win.ff.avast.com/v1/query/get-exact-application-licenses`,
`{ "walletKeys": [ … ] }`, headers `Vaar-Header-App-Id/-Device-Id/-Version/…`).
The free entitlement is the license named **`Neo Browser Default Free`**
(state `PREAUTHTRIAL`); the pro tier is `NEO_BROWSER_PRO`. License JSON fields:
`subscriptionId`, `created`, `expires`, `schemaId`, `product.name/validity/familyCodes`,
`licenseUsage.maximum/current`, `isRevoked`.

### 3.4 Network-process side (inside `chrome`, network service)

| Source file (under `services/network/navigator/vpn/`) | What it does |
|---|---|
| `vpn_controller.cc` | implements `network.mojom.VpnController`. The piece that actually routes connections: coordinates with `vpn_manager` in the browser process, hands sockets to `libmimic.so` via its C ABI, and reports state changes upward (`OnActiveVpnTunnelChanged`, `OnFastestServerProbed`) |
| `vpn_statistics_aggregator.cc` | aggregates per-socket byte counters from the tunnel engine (the `Statistics` callback) into the quota service's "mimic snapshot" |

The tunnel engine is loaded dynamically: the error string
`Failed to load required mimic symbol: ` proves a `dlopen`/`dlsym`-style loader with
the symbol names resolved at runtime (which is why the export names do not appear as
plain strings in `chrome`).

### 3.5 Native tunnel engine: `libmimic.so`

Full export table (`nm -D`, stripped binary):

**12 C API functions**

| Export | Role |
|---|---|
| `SetLogLevel` / `SetLogFile` | engine diagnostics |
| `GetSharedLibVersion` | version query (returns `v7.0.21-5f3fe27` via `DispatchVersion`) |
| `CreateTunnel(feedbacks, ctx)` | create a tunnel handle; installs the 6-entry callback table `CgoMimicFeedBack` |
| `ConnectTunnelV2(host, port, id, settings, ech, ech_len)` | dial a node (TLS 1.3 + mTLS; `CgoTunnelSettings` carries CA/client certs, credentials, DNS config, timeouts, `StrictPQE`, ECH config list) |
| `DisconnectTunnel(id, reason)` / `ReleaseTunnel(id)` | teardown |
| `ConnectSocket(fd, af, net, dest, out, id)` / `DetachSocket(...)` | **per-socket tunneling** — bind a caller-owned fd to the loopback bridge inside the tunnel (see §5.2) |
| `SetDNSConfig(id, dns)` | per-tunnel DNS (IPs, hostnames, DNSSEC, DoT mode) |
| `GetFastestServer(probing_array, count)` | latency/score probing for server selection (§4) |

**8 callback dispatchers** (how the engine talks back into C):

`DispatchStatus` (tunnel state), `DispatchLogger`, `DispatchStatistics`
(bytes in/out + deltas → quota), `DispatchThrottleStatus`,
`DispatchQuotaStatus`, `DispatchOnDisconnectReason` — these six are the
`CgoMimicFeedBack` table — plus `DispatchProbingResult` (used by
`GetFastestServer`) and `DispatchVersion`.

Wire protocol, transport and crypto details (Mimic framing `Hello`/"Tango"
handshake, `Dial`/`Close`/`Ping`/`Credentials` messages, PQE MLKEM hybrid groups,
ECH, `frisky_port` 8989 front, `*.tentanetworks.com` server certs) are documented
in [ANALYSIS.md](ANALYSIS.md) §5–6.

### 3.6 Backend services

| Endpoint | Auth | Used for |
|---|---|---|
| `GET vpncenter.neobrowser.ai/api/mobile/v1/locations` | none | full server list (34 locations / 29 countries; `mimic[]` nodes with `ip_address`, `port` 443, `frisky_port`, `frisky_weight`, `score`) |
| `GET /api/desktop/v1/trial?uuid=&is_default_browser=&product_code=neo801&browser_state=` | none | 10-year mTLS client cert (CA `Fort-Funston CA`) |
| `GET /api/v1/quota/status?uuid=` | none | `used_bytes` / `limit_bytes` / `unlimited` / `period_end_utc` |
| `GET /api/v1/locations`, `GET /api/v1/nodes?location_key=` | Bearer | richer list; node handshake data (`handshake_data`, `ech_public_key`, `remote_identifier`, `signature`) |
| `GET /api/v1/cert`, `POST /api/v1/auth/refresh` | Bearer / refresh token | cert & token lifecycle |
| `GET /api/desktop/v1/paid?uuid=&wallet_key=` | wallet key | paid entitlement |
| `GET /api/v1/rewards/bonus` | — | quota bonuses |
| `my-win.ff.avast.com` (VAAR) | wallet keys | licensing (§3.3) |
| `ip-info.ff.avast.com/v1/info` | — | geo lookup (drives "optimal" location, untrusted-WiFi country checks) |
| `urlite.ff.avast.com/v3/urlinfo` | — | URL reputation / scam analyzer |

### 3.7 Consent & onboarding UI

- **ID 28201** (`chrome://vpn-auto-connect-consent.top-chrome/`): `vpn-consent-app`
  element; Mojo `vpn_auto_connect_consent.mojom.{Page,PageHandler,PageHandlerFactory}`
  with methods `Accept`, `Decline`, `DisableAutoConnectedBubble`, `DismissShareUpsell`,
  `ShareFromUpsell`, `ShowUi` — the OS-style "allow auto-connect" consent bubble,
  plus a share-to-earn upsell.
- **ID 28732**: first-run onboarding, security step contains
  `<image-text-row icon-id="onboarding:vpn" text-title="$i18n{securityvpntitle}"
  text-description="$i18n{securityvpndescription}">` — VPN promotion during setup.

### 3.8 State & error model (shared with F4/F5)

```text
enum ConnectionStatus { kDisconnecting=0, kDisconnected=1, kConnecting=2,
                        kConnected=3, kReconnecting=4, kUnknown=5 }

enum ErrorCode { kNone, kInvalidClientAuthenticate, kInvalidServer, kInvalidLicense,
                 kTunnelCreationFailed, kKillSwitchNetError, kUnknown,
                 kUntrustedWifiWarning, kVpnErrorDueToNetworkUnavailable,
                 kProxyDetected, kInvalidTrialClientAuthenticate, kFreeDataLimit }

enum LicenseStatus { kFreeLicense, kPaidLicense, kUnknown }
```

Note the operational semantics these encode: a **kill switch** (`kKillSwitchNetError`),
**system-proxy detection** (`kProxyDetected`, surfaced with `OpenProxySettings`),
**open-WiFi warning** (`kUntrustedWifiWarning`, string `Warning user connected to
untrusted wifi`), and quota-based disconnects (`kFreeDataLimit` / `Free quota limit
exceeded` / `PC offline`).

---

## 4. F5 — Server selection

Layers involved:

1. **Data sources** — `vpn_center_v2_locations_client.cc` pulls the locations list;
   authenticated `api/v1/nodes` adds per-node handshake material. The list is cached
   and pushed to the UI via `VpnLocationsChanged`.
2. **Model** — Mojo struct `VpnServer` as consumed by the UI:
   `{ port:int32, friskyPort:int32, score:int32, ipAddress:string, ipVersion:string,
   country:string, countryShort:string, city:string, fqdn:string }`; locations are
   keyed by `country/countryShort/city`; `VpnConnection` binds
   `{connectionId, server, optimal:bool, domain, status, error}`.
3. **Selection actions** (popup): `ConnectOptimal` (auto), `ConnectCity`,
   `ConnectCountry`, `ConnectIp` (direct node override). `GetOptimalServer` returns the
   current best; `VpnOptimalLocationChanged` updates it (the UI marks the optimal
   location row and `vpneo-country-flag` shows it on the button).
4. **Probing engine** — native `GetFastestServer(probing_info_array, count)`: the
   browser fills an array of candidate endpoints, the engine probes them and returns
   results through `DispatchProbingResult`; the browser-process observer event
   `OnFastestServerProbed` completes the flow.
5. **Score fields** — every node carries a server-side `score` and `frisky_weight`
   (weight of the `frisky_port` 8989 obfuscation front) used in candidate ordering.

---

## 5. F4 — Split tunneling

Neo Browser has **no system-level routing tables** for split tunneling. Its model is
granular and browser-internal, in four mechanisms:

### 5.1 Per-tab tunnels — `vpn_tab_node_manager.cc`

Each tab can be pinned to its own exit node: `SetTabNodeCity` / `SetTabNodeOptimal` /
`ClearTabNode` / `DisconnectTab` (Mojo), enforced by
`per_tab_vpn_navigation_redirect_throttle.cc` — navigations in a pinned tab are
redirected through that tab's tunnel. The popup's `vpneo-connections` panel lists the
tunnels created this way, and `GetVpnConnections` reads them
(`VpnConnection` carries the per-connection `domain`).

### 5.2 Per-socket tunneling — `ConnectSocket`/`DetachSocket` (libmimic)

The lowest-level mechanism: only the sockets the network service explicitly hands to
`ConnectSocket(fd, …)` enter a tunnel. Everything else in the process (and the whole
OS) is untouched. This is precisely why the browser VPN is "split" by construction —
and it is the boundary a system-level client must move into kernel routing.
The engine binds handed-over fds to an internal loopback bridge and dials the
destination inside the tunnel with `Dial` messages (details in
[ANALYSIS.md](ANALYSIS.md) §5).

### 5.3 Per-domain rules — `VpnDomainRule` + "Always use VPN"

Mojo struct `VpnDomainRule { host, country, city, countryShort }` — a routing table of
host → exit location, managed by the user from the `vpneo-always-use-vpn` panel
(`AddVpnDomainRule` / `RemoveVpnDomainRule` / `GetVpnDomainRules`). The remote config
(§7) can contribute rule-shaped entries of its own (keys `domain`, `matches`,
`routeScope`, `access`, `forceCleanup` around the config JSON parser).

### 5.4 Inverse split: auto-connect coordinators

The complement of "exclude sites from VPN" — force-connect specific traffic:

| Component | Trigger / behavior |
|---|---|
| `streaming_vpn_auto_connect_coordinator.cc` | connects VPN when the user opens a streaming service (to unlock region-locked catalogs) |
| `streaming_vpn_broadcaster_rules.cc` | the per-broadcaster rule set (which domains are "streaming", per region) |
| `sensitive_site_vpn_navigation_throttle.cc` | auto-VPN on sensitive sites (banking, identity…); event `sensitive_site_vpn_blocked` |
| `category_vpn_auto_connect_coordinator.cc` | generic category-driven auto-connect |
| `price_comparer/vpn_pinned_navigation.cc` | opens `detached_vpn_web_contents` through a chosen country's tunnel to scrape regional prices |
| `vpn-auto-connect-consent` UI (§3.7) | the user consent gate for all of the above |

---

## 6. F2 — Ad blocking

### 6.1 Engine: eyeo Chromium SDK (GPLv3, `components/adblock/**`)

The fork integrates the eyeo Chromium SDK (adblockpluscore 0.5.1) directly into the
network stack. Source paths found in `chrome`:

- **Request interception**: `components/adblock/content/browser/adblock_url_loader_factory.cc`
  (URL loader factory wrapper — inspects every request), `resource_classification_runner_impl.cc`
  (runs filter rules), `frame_hierarchy_builder.cc` (site/frame context for
  third-party rules)
- **Element hiding / cosmetic filtering**: `element_hider_impl.cc`; the injected page
  script is **`resources.pak` ID 46302** — a concatenated template of adblockpluscore
  0.5.1 `lib/common.js` + `lib/patterns.js` + `lib/content/elemHideEmulation.js`
  (GPLv3 header intact); **ID 46303** is `ElemHideLogger`, the diagnostic companion
- **CSP injection**: `content_security_policy_injector_impl.cc`
- **Filter lists / subscriptions**: `subscription_service_impl.cc`,
  `subscription_downloader_impl.cc`, `subscription_persistent_storage_impl.cc`,
  `subscription_validator_impl.cc`, `installed_subscription_impl.cc`,
  `preloaded_subscription_provider_impl.cc`, `recommended_subscription_installer_impl.cc`,
  `recommended_subscription_parser.cc`, `filtering_configuration_maintainer_impl.cc`,
  `regex_matcher.cc`
- **List compilation**: `converter/flatbuffer_converter.cc` + parser files
  (`url_filter.cc`, `url_filter_options.cc`, `content_filter.cc`, `domain_option.cc`,
  `snippet_filter.cc`, `metadata.cc`) + `serializer/flatbuffer_serializer.cc`,
  `common/flatbuffer_data.cc` — lists are converted to Flatbuffers at download time
- **Snippets**: `snippet/snippet_{downloader,service,storage}_impl.cc`
- **Telemetry**: `adblock_telemetry_service.cc`, `activeping_telemetry_topic_provider.cc`
- **Misc**: `common/adblock_prefs.cc`, `common/adblock_utils.cc`, `net/adblock_request_throttle_impl.cc`,
  `net/adblock_resource_request_impl.cc`, `sitekey_storage_impl.cc`,
  `content/browser/adblock_webcontents_observer_base.cc`,
  `content/browser/factories/subscription_service_factory.cc`

### 6.2 Browser glue & UI

- `chrome/browser/navigator/adblock/adblock_service.cc` — browser-process service
  wiring the SDK into profiles
- **`AdblockPageActionController`** (class name in `chrome`) — the toolbar adblock
  icon: per-site enable/disable and blocked-count badge (counter event `ads_blocked`)
- Settings UI: `chrome://neo-preferences` (`resources.pak` ID 28488) with
  `adblock-advanced` and `adblock-exceptions` panels; its Mojo interface is
  **`navigator.adblock.mojom.NeoAdblockPageHandler`** with the method
  `GetAvailableFilterLists()` returning `KnownSubscription { url, title, languages }`
- The privacy-protection panel (§7) exposes the per-site toggle for
  `FeatureId.kAdBlocking` and the combined blocked count.

### 6.3 Lists used

- eyeo **EasyList** + localized variants baked into the recommendation table:
  `easylistgermany`, `easylistitaly`, `easylistdutch`, `easylistpolish`,
  `easylistportuguese`, `easylistspanish`, `easylistlithuania`, `easylistczechslovak`,
  `easylistchina`, … (matching `KnownSubscription.languages`)
- Acceptable-ads analog: `https://assets.neotoday.ai/adblock/neo_non_intrusive_ads.txt`

### 6.4 Stream adblock (AI-chat ads)

A Neo-specific layer on top of eyeo for streaming/AI surfaces:

- `chrome/browser/navigator/stream_adblock/stream_adblock_host_impl.cc` —
  browser-side rule host
- `chrome/renderer/navigator/stream_adblock_injector.cc` — renderer-side injector
- Rules source: **`https://assets.neobrowser.ai/adblock/network-rules.json`**
  (fetched live; `schema_version:1`). Schema — per site (`site_id`):
  `origins[]`, `stream_path_regex` (which paths are "stream" responses),
  `predicates[]` (JSON-match rules on response payloads, e.g. `{"keys":["type"],
  "kind":"equals","expected_value":"ads"}`), `tracking_block_url_patterns[]`
  (Adblock-style domain patterns), `cosmetic_selectors[]` (CSS to hide ad cards).
  Current rules target ChatGPT (`chatgpt.com`, `chat.openai.com`,
  `||chatgpt.com/backend-anon/bazaar/`, `[data-sponsor="true"]`, …).

---

## 7. F3 — Tracker blocking

The umbrella UI is the **privacy-protection panel**:
`chrome://privacy-protection.top-chrome/` — `resources.pak` ID 28066 (HTML) + ID 28067
(JS), elements `privacy-protection-app`, `status-header`, `global-controls`,
`site-controls`, `site-info`, `disclosure-row`, `report-issue`.

Mojo interface `privacy_protection.mojom.{Page,PageHandler,PageHandlerFactory}`:

```
PageHandler: ShowUI, GetState, SetSiteProtectionState, SetFeatureState,
             OpenSecuritySettings, OpenAfpSettings, ReportIssue,
             RecordAdvancedControlsOpenedForGamification
Page events: OnStateChanged, OnBlockedCountChanged, OnFingerprintingDetected
```

Feature toggles (enum `FeatureId`, each with per-site and global state):
`kAdBlocking`, `kAntiFingerprinting`, `kCookieBanners`, `kForgetOnClose`,
`kSecureConnection`. The state struct pushed to the UI carries
`{ state, pageUrl, domain, isHttpOrHttps, features, adBlockDetails,
fingerprintingDetails }`; the cookie-banner feature maps to the
*i-dont-care-about-cookies* list (explicitly named in the JS).

Underlying implementations:

| Mechanism | Code / evidence |
|---|---|
| **URL tracking-parameter stripping** | `chrome/browser/navigator/privacy_protection/tracking_param_navigation_throttle.cc` — strips `utm_source`, `utm_medium`, `utm_campaign`, `utm_term`, `gclid`, `fbclid`, `msclkid`, `mc_eid` from navigations |
| **Anti-fingerprinting** | settings entry `OpenAfpSettings`; `OnFingerprintingDetected` events with `FingerprintingDetails` (per-site detections), UI string `privacyProtectionFingerprintDetected` |
| **Cookie banners** | `kCookieBanners` (i-dont-care-about-cookies rules) |
| **Forget-on-close** | `kForgetOnClose` — wipe site data at session end |
| **Secure connection** | `kSecureConnection` + `OpenSecuritySettings` (HTTPS-first/upgraded-state reporting) |
| Counters | telemetry `trackers_blocked`, `ads_blocked`, `cookie_consents_blocked` |
| URL reputation feed | `urlite.ff.avast.com/v3/urlinfo` (scam analyzer service called from the browser) |

Related but separate: `navigator/tracking/heartbeat_service.cc` is usage/heartbeat
telemetry — **not** tracker blocking (listed to avoid confusion).

---

## 8. Cross-cutting: remote config, lifecycle, telemetry

- **Remote config** (`config.neobrowser.ai/configuration`): JSON with `regions`,
  `version`, `updatedAt`, `cadenceMinutes`, `longWatchMinutes`, `domain`, `matches`,
  `access`, `forceCleanup`, `routeScope`, `upsell-vpn-banner-debug`,
  `vpn-connection-throttle`, `force-licensing-update-interval`,
  `is_preauthtrial_available`, `Vaar-Status` — this is what remote-drives streaming
  catalogs, rule scopes and banner experiments.
- **Quota metering** is tunnel-derived (libmimic `DispatchStatistics` →
  `vpn_statistics_aggregator.cc` → `vpn_free_quota_service.cc` →
  `GetFreeQuotaInfo` / `FreeQuotaInfoChanged`).
- **Telemetry**: histogram `vpneo_feedback`; log tags `[VpnCenterV2]`, `[VPN Quota]`,
  `[VPN Reward]`; `eyeo` SDK logs with `[eyeo] page url: …`.
- **Default-browser interlock**: quota/locations requests carry
  `is_default_browser=true&product_code=neo801&browser_state=default`;
  `MakeDefaultBrowser` from the popup; unlimited tier is tied to Neo being the
  default browser.

---

## 9. End-to-end call chains

**Connect (user picks a city):**

```
vpneo popup (ID 28214)               chrome://vpneo.top-chrome/
  │ ConnectCity(country, city)
  ▼
navigator.vpn.mojom.PageHandler      implemented by chrome/browser/navigator/vpn/vpn_service.cc
  ▼
vpn_manager.cc                       resolve node from vpn_center_v2_locations_client cache;
                                      auth material from vpn_center_v2_client (center.json / VAAR)
  ▼
network.mojom.VpnController          browser ↔ network service
  ▼
services/network/navigator/vpn/vpn_controller.cc
  │ dlopen libmimic.so + dlsym
  ▼
libmimic.so                          CreateTunnel(...) → ConnectTunnelV2(host, 443,
                                      id, CgoTunnelSettings{certs, creds, DNS, PQE, ECH})
  ▼ TLS 1.3 + mTLS to *.tentanetworks.com   (Mimic "Tango" handshake → OPEN)
  ▼
network.mojom.VpnControllerObserver.OnActiveVpnTunnelChanged
  ▼
navigator.vpn.mojom.Page.VpnConnectionsChanged → popup updates (status kConnected)
```

**Per-tab split tunneling (tab pinned to node X):**

```
SetTabNodeCity(tab, city) → vpn_tab_node_manager.cc registers tab→node
navigation in tab ─► per_tab_vpn_navigation_redirect_throttle.cc
   network service resolves the connection ─► vpn_controller.cc
   ─► libmimic ConnectSocket(fd, af, net, "host:port", …)  (only this fd is tunneled)
   ─► remote Dial inside the Mimic tunnel
```

**AdBlock request path:**

```
resource request ─► adblock_url_loader_factory.cc (eyeo SDK)
   ─► resource_classification_runner_impl.cc  (Flatbuffer rules from
       subscription_service: EasyList + network rules)
     ├─ network rule hit  → request blocked (ads_blocked++)
     └─ page loaded → element_hider_impl.cc injects ID 46302 script
                       (elemHideEmulation) → cosmetic hides
```

---

## 10. Quick reference — functionality → components

| Functionality | Browser process (chrome) | Network process (chrome) | Native (libmimic.so) | WebUI (resources.pak) | Mojo interfaces |
|---|---|---|---|---|---|
| VPN tunnel (F1) | `navigator/vpn/{vpn_service,vpn_manager,vpn_center_v2_client,vpn_free_quota_service,vpn_reward_and_quota_sync,detached_vpn_web_contents}.cc` | `services/network/navigator/vpn/{vpn_controller,vpn_statistics_aggregator}.cc` | `CreateTunnel`, `ConnectTunnelV2`, `DisconnectTunnel`, `ReleaseTunnel`, `SetDNSConfig`, `Dispatch*` | IDs 28213/28214 (vpneo), 28201 (consent), 28732 (onboarding) | `navigator.vpn.mojom.*`, `network.mojom.VpnController(Observer)`, `vpn.mojom.*`, `vpn_auto_connect_consent.mojom.*` |
| Server selection (F5) | `vpn_center_v2_locations_client.cc` | — | `GetFastestServer`, `DispatchProbingResult` | `vpneo-location(s)`, `vpneo-country-flag` | `GetVpnServersList`, `GetOptimalServer`, `Connect{Optimal,City,Country,Ip}` |
| Split tunneling (F4) | `vpn_tab_node_manager.cc`, `per_tab_vpn_navigation_redirect_throttle.cc`, `{streaming,category}_vpn_auto_connect_coordinator.cc`, `streaming_vpn_broadcaster_rules.cc`, `sensitive_site_vpn_navigation_throttle.cc`, `price_comparer/vpn_pinned_navigation.cc` | `vpn_controller.cc` | `ConnectSocket`, `DetachSocket` | `vpneo-connections`, `vpneo-always-use-vpn` | `SetTabNode*`, `DisconnectTab`, `Add/Remove/GetVpnDomainRules` |
| AdBlock (F2) | `navigator/adblock/adblock_service.cc`, `navigator/stream_adblock/stream_adblock_host_impl.cc`, `AdblockPageActionController` | eyeo SDK `components/adblock/**` (incl. `adblock_url_loader_factory.cc`) | — | IDs 46302/46303 (inject), 28488 (settings), 28066/28067 (panel) | `navigator.adblock.mojom.NeoAdblockPageHandler`, `adblock.mojom.ElementHideApi` |
| Tracker blocking (F3) | `navigator/privacy_protection/tracking_param_navigation_throttle.cc` | (HTTPS-first, URL reputation via `urlite`) | — | IDs 28066/28067 | `privacy_protection.mojom.*` |

---

## Appendix A — Reproducing the extraction

```bash
# 1. unpack the deb
dpkg-deb -x NeoInstaller-amd64.deb neo-extracted/

# 2. resources.pak → individual files (pak v5 format, per Chromium data_pack.cc)
#    tools/pak_extract.py parses: header u32 ver, u8 enc, 3 pad, u16 count@8,
#    u16 aliases@10; index (count+1) × {u16 id, u32 offset}; then alias table.
#    ~4583 of 7234 resources are gzip members (magic 1f 8b)
python3 tools/pak_extract.py neo-extracted/opt/neo/neo/resources.pak out/

# 3. source-path map inside the stripped chrome binary
rg -a -o 'chrome/browser/navigator/[A-Za-z0-9_/]+\.cc' neo-extracted/opt/neo/neo/chrome | sort -u
rg -a -o 'components/adblock/[A-Za-z0-9_/]+\.cc'      neo-extracted/opt/neo/neo/chrome | sort -u
rg -a -o 'services/network/[A-Za-z0-9_/]+\.cc'        neo-extracted/opt/neo/neo/chrome | sort -u

# 4. libmimic exports
nm -D --defined-only neo-extracted/opt/neo/neo/libmimic.so | grep ' T '

# 5. public backends (no auth)
curl -s https://vpncenter.neobrowser.ai/api/mobile/v1/locations
curl -s 'https://vpncenter.neobrowser.ai/api/desktop/v1/trial?uuid=<uuid>&is_default_browser=true&product_code=neo801&browser_state=default'
curl -s https://vpncenter.neobrowser.ai/api/v1/quota/status?uuid=<uuid>
curl -s https://assets.neobrowser.ai/adblock/network-rules.json
```

## Appendix B — Components that are *not* part of the targeted functionality

To prevent false leads: `chrome-management-service` (management daemon, no VPN
strings), `libqt5_shim.so`/`libqt6_shim.so` (single export `CreateQtInterface`,
desktop interop), `libggml-*.so`/`libllama.so` (llama.cpp on-device AI),
`default-app-block` (GNOME default-apps XML), `MEIPreload/`, `navigator/tracking/heartbeat_service.cc`
(usage telemetry, not tracker blocking), and the price comparer / gamification /
magic-chat features except where they explicitly consume the VPN (`vpn_pinned_navigation.cc`).
