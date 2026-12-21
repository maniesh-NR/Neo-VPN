# NeoVPN for Android (skeleton)

Status: scaffold. The app builds with a MainActivity and VpnService
skeleton; the WireGuard tunnel wiring arrives in phase P3 of
[../docs/ROADMAP.md](../docs/ROADMAP.md).

Plan:

- `VpnService` (BIND_VPN_SERVICE) hosting the official WireGuard tunnel
  library (`com.wireguard.android:tunnel`)
- Same `config.toml` profiles, blocklists and split rules as the CLI
  (shared formats)
- Per-app split tunneling via `VpnService.addAllowedApplication` /
  `addDisallowedApplication`
- Foreground service with connection status and blocked-domain counters

## Build

1. Open this directory in Android Studio (JDK 17, AGP 8.x).
2. When phase P3 lands, add the tunnel dependency:
   `implementation("com.wireguard.android:tunnel:1.0.20230706")`
3. `./gradlew assembleDebug`

## Layout

```
app/src/main/
├── AndroidManifest.xml
├── java/ai/neovpn/app/
│   ├── MainActivity.kt        # connect/disconnect UI
│   └── NeoVpnService.kt       # VpnService: TUN fd + per-app split tunneling
└── res/values/
    ├── strings.xml
    └── themes.xml
```

The `VpnService.Builder` gives us native per-app split tunneling:

```kotlin
builder.addDisallowedApplication("com.android.chrome")  // exclude an app
builder.setMtu(1500)
builder.addAddress("10.111.0.2", 32)
builder.addRoute("0.0.0.0", 0)     // or selective routes
builder.addDnsServer("1.1.1.1")
```
