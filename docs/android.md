# Android integration

## What this repository ships

- `pkg/api` is the Go engine boundary. It is bound with **gomobile** into
  `app/libs/dnstt.aar` targeting `android/arm64` (API 24+), package
  `com.dnsttgo.api` (class `Api` with `Api.newHandle()` and class `Handle`).
- `internal/vpn` is a user-space TUN data plane: IPv4/IPv6 packet parsing,
  a minimal outbound TCP state machine, TCP-to-smux stream mapping with SOCKS5
  CONNECT (`internal/socks5`), and UDP/TCP DNS service backed by the shared
  resolver pool. No new Go module dependencies were added.
- `app/` is a Kotlin + Jetpack Compose + Material 3 + MVVM Android application
  named **dnstt VPN** (`com.example.dnstt`). It targets SDK 35, min SDK 24, and
  initial ABI `arm64-v8a`.
- Screens: **Home** (connection dashboard, connect/disconnect/reconnect,
  uptime, active connections, DNS latency, connection summary), **Profiles**
  (activate/save/clone/rename/delete), **Settings** (Server, DNS, Routing,
  Engine), and **Status** (statistics, resolver health, diagnostic logs).
- Build and packaging are CI-verifiable: `.github/workflows/build-android.yml`
  builds the ARM64 AAR with gomobile **before** Gradle packages debug and
  release APKs, then unzips each APK and asserts
  `lib/arm64-v8a/libgojni.so` is present.

## Architecture: full-device VPN, not proxy mode

Kotlin owns Android VPN consent, foreground service lifecycle, TUN creation
and routing policy; Go owns the dnstt protocol session and the packet data
plane.

1. **UI requests VPN permission.** `MainActivity` always calls
   `VpnService.prepare(this)` before starting `DnsttVpnService`. There is no
   proxy-mode fallback.
2. **Foreground service starts first.** `DnsttVpnService` starts foreground
   immediately (type `specialUse`, notification channel `dnstt_tunnel`,
   Disconnect action), then calls `TunnelManager.startSession(this)`.
3. **Handshake happens before the TUN exists.** `TunnelManager` creates a Go
   `Handle`, configures domain, public key, resolvers, timeouts/pacing,
   stream auth `none` (unmodified server compatibility), and optional
   `SetVpnSocks5Auth(username, password)`, then calls `Start()`. The Android
   TUN interface is **not** established until the Noise handshake succeeds.
4. **TUN established on the main thread.** After `Start()`, `TunnelManager`
   invokes `DnsttVpnService.establishTun(settings)` through
   `Dispatchers.Main.immediate`. The service builds:
   - session name `dnstt VPN`, MTU `1280`, non-blocking TUN fd;
   - IPv4 address `10.89.0.2/32`, IPv6 address `fd00:2::2/128`;
   - DNS servers `10.89.0.1` and `fd00:2::1`, with explicit routes to both;
   - `addDisallowedApplication(packageName)` so the app's own resolver
     bootstrap traffic (UDP/TCP/DoT/DoH) never enters the TUN;
   - full routes (`0.0.0.0/0`, `::/0`) or non-LAN public routes when LAN
     bypass is enabled, or split app/CIDR policy.
5. **Descriptor ownership transfer.** The service returns the
   `ParcelFileDescriptor`; `TunnelManager` detaches it with `detachFd()` and
   calls `Handle.startTun(fd, 1280)` (Go `int` parameters are mapped to Java
   `long` by gomobile, so Kotlin passes `Long` values). The Go handle owns and
   closes `fd` on every return path, on `Stop`/`Close`, and when the service is
   destroyed or revoked. Only after `StartTun` succeeds does the UI report
   `connected` and `vpnActive=true`.
6. **Shutdown.** UI Disconnect, notification Disconnect, `onRevoke`,
   `onDestroy`, or service stop sets desired state off, cancels the session
   job, stops the VPN engine (closing the TUN fd and active sockets), closes
   the Go handle, removes the foreground notification, and stops the service.
   `TunnelManager.stop()` is idempotent and safe to call from multiple paths.

`TunnelManager` polls `State()`, `StatsJSON()`, `ResolverHealthJSON()`, and
`LogsJSON()` every 500 ms. `State()` exposes `vpnActive`; while the Go tunnel
is connected but the TUN is not active yet, the UI phase stays `connecting`.

## Go data plane behavior

- **TUN reader** parses IPv4 and IPv6 packets. Fragmented IPv4 packets and
  IPv6 fragment/AH/ESP headers are dropped (no reassembly).
- **TCP** (`internal/vpn/tcp.go`): each new SYN opens a connection entry, sends
  SYN-ACK with an MSS option, and starts a goroutine that opens one smux stream
  via the connected dnstt session and performs a SOCKS5 CONNECT to the original
  destination IPv4/IPv6 address and port. Optional RFC 1929 username/password
  authentication is offered only when both credentials are configured.
  Application payload flows through a bounded buffer with TCP sequencing,
  receive-window pacing, retransmission/backoff, FIN handling, RST on upstream
  failure, and idle cleanup. A connect failure returns a TCP RST to the app.
- **DNS**: UDP packets to destination port 53 are answered via the configured
  resolver pool (`Client.ExchangeDNS`), preserving the query ID; replies larger
  than the tunnel-safe payload are returned as a question-only TC=1 reply so
  the app retries over TCP. TCP DNS to the virtual DNS servers
  (`10.89.0.1:53`, `fd00:2::1:53`) is served locally with RFC 1035 two-byte
  length framing. Other TCP destinations, including remote port 53, go through
  SOCKS5 CONNECT.
- **Other UDP and ICMP** are dropped because dnstt's smux transport carries
  TCP streams only.
- The data plane logs only lifecycle/error messages; it never logs payloads,
  credentials, or DNS message contents.

## Server requirement: SOCKS5 upstream

An unmodified `dnstt-server` forwards every smux stream to the single TCP
upstream address given on its command line. For full-device VPN use, that
upstream must be a SOCKS5 proxy (supporting CONNECT for IPv4 and/or IPv6):

```bash
dnstt-server -udp :5300 -privkey-file server.key t.example.com 127.0.0.1:1080
```

The app performs a SOCKS5 greeting, optional RFC 1929 authentication, and a
CONNECT request for each app TCP connection. The dnstt wire protocol, Noise
handshake, KCP, and smux behavior are unchanged. `dnstt-server` itself is not
modified.

## Virtual network and routing policy

| Setting | Value |
| --- | --- |
| MTU | 1280 |
| IPv4 address / DNS | `10.89.0.2/32` / `10.89.0.1` |
| IPv6 address / DNS | `fd00:2::2/128` / `fd00:2::1` |
| Self exclusion | `addDisallowedApplication(packageName)` always |
| Full route, LAN bypass off | `0.0.0.0/0`, `::/0` |
| Full route, LAN bypass on | static public IPv4 ranges + `2000::/3` |
| Split tunnel apps | installed package names; `exclude` or `include` (`include` with empty list means all apps) |
| Split tunnel CIDRs | optional IPv4/IPv6 CIDR routes; if set, these replace the default full/non-LAN routes while virtual DNS routes remain |

Routing decisions are applied when the TUN is created; changing settings while
connected shows a reconnect hint in the UI.

## gomobile vs JNI decision

**Decision: gomobile bind for the Go library; Kotlin owns `VpnService` and UI.**

- The engine surface uses scalars, strings, byte slices, JSON strings, and
  errors only. gomobile maps `Handle.Configure`, `Start`, `StartTun(fd, mtu)`,
  `SetVpnSocks5Auth`, `Stop`, `Close`, `StatsJSON`, `ResolverHealthJSON`,
  `LogsJSON`, resolver management, and bridge stream methods directly without a
  handwritten JNI layer.
- Passing an integer TUN fd across gomobile is sufficient with a clear
  ownership contract: Kotlin detaches the fd and never closes it afterward; Go
  wraps it with `os.NewFile`, uses the non-blocking fd with Go's poller, and
  closes it deterministically on stop/error.
- Android VPN consent, foreground service notification, routing, app
  lifecycle, and certificate/TLS setup stay in Kotlin.

## Android build

Prerequisites on Linux/macOS (Windows works with WSL or equivalent tools):

- Go 1.27.x (the pinned gomobile version in `scripts/build-android-lib.sh`
  requires Go 1.26+ and is pinned in the separate `tools/gomobile` tool module;
  the script installs the pinned `gobind`/`gomobile` binaries and creates
  `$GOPATH/pkg/gomobile` without running `gomobile init`, which would upgrade
  `gobind` to `@latest`).
- JDK 17 and Gradle 8.9 (compatible with AGP 8.7.3).
- Android SDK with platform 35, build-tools 35.0.0, platform-tools, and NDK
  (CI uses the SDK's latest NDK or installs `ndk;28.2.13676358`, and exports
  `ANDROID_NDK_HOME`). Set `ANDROID_HOME` (or `ANDROID_SDK_ROOT`); the script
  auto-selects the newest NDK under `$ANDROID_HOME/ndk` if
  `ANDROID_NDK_HOME` is unset.
- The workflows pass `packages: 'platform-tools'` to
  `android-actions/setup-android@v3` because newer SDK repositories no longer
  publish the legacy `tools` package that the action otherwise tries to
  install.

Commands:

```bash
# 1. Build the ARM64 Go AAR (gomobile bind on ./pkg/api)
bash scripts/build-android-lib.sh

# 2. Build debug and (debug-fallback-signed unless release env is set) release APKs
gradle --no-daemon :app:assembleDebug :app:assembleRelease

# 3. Verify the native library is packaged
unzip -l app/build/outputs/apk/debug/app-debug.apk | grep lib/arm64-v8a/libgojni.so
```

Outputs:

- `app/build/outputs/apk/debug/app-debug.apk`
- `app/build/outputs/apk/release/app-release.apk` (signed with the release
  keystore when `ANDROID_KEYSTORE_FILE` and signing passwords are set; otherwise
  debug-signed as a local/PR fallback).

No build/test commands are run on the developer's Android device for this
project; GitHub Actions installs the toolchain and runs the full AAR + Gradle +
APK verification pipeline.

## Signing and release secrets

Release signing reads environment variables in `app/build.gradle.kts`:

- `ANDROID_KEYSTORE_FILE`: path to a temporary keystore file written by CI
  from the secret (never committed).
- `KEYSTORE_PASSWORD`: keystore password.
- `KEY_ALIAS`: signing key alias.
- `KEY_PASSWORD`: key password.

Configure these GitHub **repository secrets**:

| Secret | Content |
| --- | --- |
| `ANDROID_KEYSTORE_BASE64` | Base64-encoded PKCS12/JKS release keystore. |
| `KEYSTORE_PASSWORD` | Keystore password. |
| `KEY_ALIAS` | Key alias inside the keystore. |
| `KEY_PASSWORD` | Key password. |

`.github/workflows/release.yml` runs on `v*` tags, validates all four secrets,
decodes the keystore to `$RUNNER_TEMP/release.keystore` with restrictive
permissions, builds the AAR and signed release APK, verifies the APK with
`apksigner verify`, checks `lib/arm64-v8a/libgojni.so`, deletes the temporary
keystore, and publishes the signed APK plus SHA-256 checksum to the GitHub
Release. No signing key is committed to the repository.

## GitHub Actions workflows

- `.github/workflows/test-go.yml`: on pushes/PRs; installs Go 1.27.x, checks
  `gofmt`, `go mod tidy` diff, runs `go vet ./...`, `go test ./...`, and
  `go test -race ./...` (including the unmodified-server interoperability
  tests).
- `.github/workflows/build-android.yml`: on pushes/PRs/manual dispatch;
  installs Go, JDK 17, Android SDK/NDK and Gradle; builds `app/libs/dnstt.aar`
  with gomobile ARM64; verifies the AAR contains
  `jni/arm64-v8a/libgojni.so`; runs Gradle debug + release APK builds; unzips
  every APK to assert `lib/arm64-v8a/libgojni.so`; uploads
  `dnstt-android-apks`.
- `.github/workflows/release.yml`: on `v*` tags; signed release pipeline
  described above.

## Operational notes and limitations

- Initial ABI is `arm64-v8a` only. x86/x86_64 emulator builds would need
  adding gomobile targets (`android/arm64,android/amd64` or an x86_64 target)
  and `abiFilters`.
- Full-device tunneling carries TCP and DNS only. Non-DNS UDP (QUIC, WebRTC,
  VoIP, games) and ICMP are dropped, IPv4 fragments are not reassembled, and
  the TCP stack is intentionally minimal (no SACK, timestamps, window scaling
  negotiation, or congestion control beyond peer-window pacing and
  retransmission backoff).
- The `dnstt-server` upstream must be a SOCKS5 proxy for full VPN usage; a
  server pointed at a fixed TCP service only works for connections to that
  service (the CLI local-forwarder mode remains the right tool for that
  case).
- App DNS queries are answered through the configured recursive/DoT/DoH
  resolvers, not sent through the tunnel as DNS-over-SOCKS. The tunnel's own
  resolver bootstrap traffic is kept outside the VPN by excluding this app.
- Split app selection uses package names manually; there is no installed-app
  picker. Unknown packages are ignored for exclude mode; include mode fails
  with a clear error if none of the listed packages are installed.
- Resolver failover is sequential with cooldown; it is not multipath, and the
  app does not advertise 72 lanes, 0-RTT, FEC, BBR, or new crypto.
- Connection loss after a successful handshake is not auto-detected by the
  engine; the UI offers Reconnect. Auto-retry covers failed connection/TUN
  attempts (every 5 seconds while the service is active and enabled).
- SOCKS5 credentials and other settings are stored in app-private
  `SharedPreferences` (not hardware-backed encrypted storage).
- The app uses standard Go TLS/HTTP transports for DoT/DoH and UDP/TCP DNS; it
  does not use the upstream CLI's uTLS camouflage. All DNS transports connect
  directly (no HTTP proxy support).
- Compression is unsupported by the dnstt wire protocol and rejected by the
  Go config.
- Logs are bounded to 256 entries and never include payloads, keys,
  credentials, or DNS message contents.
