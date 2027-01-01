# dnstt-go: Android-oriented dnstt client

A production-oriented Go dnstt client and Android application that keeps the
**exact dnstt wire protocol** and interoperates with an **unmodified**
traditional Linux `dnstt-server`. The protocol implementation is not
reimplemented: it wraps the pinned upstream dnstt client extracted from
`third_party/dnstt` (commit `0c5c52a57d899c05428c116898941761a2ed83c2`, tag
`v1.20260501.0`, license **CC0 1.0 Universal**).

See [`docs/upstream-integration.md`](docs/upstream-integration.md) for the pin,
patches, API, dependencies, and compatibility details, and
[`docs/android.md`](docs/android.md) for Android build/signing/VPN design.

## Implemented and tested

- **Pinned upstream protocol adapter** (`internal/protocol`,
  `internal/upstreamclient`): upstream DNS QNAME/TXT framing, padding,
  polling, KCP, Noise NK handshake, and smux v2 stream multiplexing are reused
  verbatim. Compression is rejected by config (`EnableCompress` must be false).
- **Resolver pool with sequential failover and health tracking**
  (`internal/dns`): rotating order, per-resolver timeout, exponential
  cooldown/backoff capped, recovery probes, success/failure/timeout counts,
  RTT/EWMA, success rate, and live add/remove/reset.
- **Managed DNS transports** (`internal/dns/transport.go`): UDP with
  persistent socket and request-ID demultiplexing plus automatic TCP fallback
  on TC, DNS over TCP, DoT (persistent TLS connection), and DoH (HTTP POST
  `application/dns-message`, strict status/Content-Type/size checks). Opaque
  DNS wire messages are never rewritten.
- **Bounded asynchronous transport and pacing** (`internal/protocol/packetconn.go`,
  `internal/scheduler`): configurable `MaxOutstanding` worker pool (1..1024),
  bounded send/response queues with drop counters, per-exchange timeouts,
  optional fixed interval pacing, and optional client-side AIMD adaptive
  pacing. No claim of multipath, 72 lanes, 0-RTT, FEC, BBR, or new crypto.
- **Userspace VPN data plane** (`internal/vpn`, `internal/socks5`): reads
  IPv4/IPv6 packets from the Android TUN descriptor, terminates outbound TCP
  connections, opens one smux stream per connection with a SOCKS5 CONNECT
  request (optional RFC 1929 username/password), and serves IPv4/IPv6 DNS over
  UDP and TCP through the configured resolver pool. TUN ownership and shutdown
  are explicit and idempotent.
- **Embedding API and CLI** (`pkg/api`, `cmd/dnstt-go`): `Handle` with
  configure/start/stop/close, state/stats/resolver-health/log JSON, bounded
  log ring, bridge streams, `StartTun(fd, mtu)` + `SetVpnSocks5Auth`, and a
  bounded local TCP forwarder; CLI diagnostic and forwarding client with
  upstream-compatible `-udp`, `-doh`, `-dot`, `-pubkey`, `-pubkey-file`, domain
  and local-listener usage.
- **Android full-device VPN app** (`app/`): Kotlin + Jetpack Compose + Material
  3 + MVVM + `VpnService`. The foreground service establishes a TUN interface
  only after the dnstt handshake succeeds, with virtual DNS servers, full or
  split routing, LAN bypass, per-app split policy, and SOCKS5 upstream auth.
  Screens: Home connection dashboard, Profiles, Settings (Server/DNS/Routing/
  Engine), and Status (statistics/resolver health/logs). Debug and release APK
  builds; release signing via GitHub secrets.
- **Tests, fuzz targets, benchmarks** (`internal/**`, `integration/`):
  deterministic fake UDP/TCP/DoT/DoH servers, malformed/truncated response tests,
  timeout/cancellation/reconnect/clean shutdown tests, fuzz functions for
  project-owned resolver parsing and TC-flag helper, packet-conn/scheduler
  benchmarks, and live interoperability tests plus benchmarks against an
  unmodified upstream server and client.
- **CI workflows**: `.github/workflows/test-go.yml`,
  `.github/workflows/build-android.yml`, `.github/workflows/release.yml`.

## Known limitations / not implemented

- **VPN data plane carries TCP and DNS only.** Because dnstt multiplexes TCP
  streams, the Android VPN forwards TCP connections (through SOCKS5 CONNECT)
  and answers UDP/TCP DNS queries through the configured resolver pool. Other
  UDP traffic (QUIC/HTTP3, VoIP, games, etc.) and ICMP are dropped, and
  fragmented IPv4 packets are not reassembled.
- **Unmodified dnstt-server needs a SOCKS5 upstream for full-device VPN.**
  `dnstt-server` forwards every smux stream to its single configured TCP
  upstream address. Point it at a SOCKS5 proxy (for example
  `127.0.0.1:1080`); the app sends SOCKS5 CONNECT for each app connection.
  The CLI local-forwarder mode remains available for forwarding to a single
  fixed TCP service without SOCKS5.
- **DNS is resolved locally by the app engine, not forwarded through the
  tunnel.** App DNS queries sent to the VPN's virtual DNS servers (or any UDP
  port 53) use the same configured recursive/DoT/DoH resolver pool that
  carries dnstt. TCP DNS to the virtual DNS server is served locally; TCP to
  other destinations (including port 53) is proxied via SOCKS5.
- **Android ABI is `arm64-v8a` only** initially.
- **Embedded client does not use uTLS ClientHello camouflage** for DoT/DoH
  (standard Go TLS/HTTP is used); wire-level dnstt compatibility is unchanged.
- **No HTTP(S) proxy support** in embedding/Android transport setup.
- **No silent reconnection after a dropped established session**; failed
  connection attempts can auto-retry every 5 seconds when enabled, and the UI
  offers Reconnect. Changing settings or routing while connected requires a
  reconnect.
- **Split app selection uses package names** typed as a comma/newline list; no
  installed-app picker yet. Android excludes this app from the VPN so resolver
  bootstrap traffic never loops.
- The Android Gradle/APK/Go builds are validated in GitHub Actions; local
  device code execution/builds were not used for this change.
- Upstream itself only supports UDP, DoT, and DoH resolver modes; DNS over TCP
  is an additional managed transport in this client but does not change any
  dnstt wire message.
- No server changes, multipath, 0-RTT, FEC, BBR, compression, or new
  encryption are claimed or implemented.

## Repository layout

| Path | Purpose |
| --- | --- |
| `third_party/dnstt/` | Pristine upstream dnstt tree at the pinned commit (CC0 1.0); used to build unmodified `dnstt-server`/`dnstt-client` in tests. |
| `internal/upstreamclient/` | Minimal extraction of upstream `dnstt-client/dns.go` and session setup from `main.go` (see patch list in docs). |
| `internal/protocol/` | `Adapter`, `SessionAdapter`, `UpstreamAdapter`, bounded async `packetConn`, stats, validation. |
| `internal/dns/` | Resolver pool health/failover and UDP/TCP/DoT/DoH managed transports. |
| `internal/scheduler/` | Fixed pacer, bounded concurrency queue, AIMD adaptive pacer. |
| `internal/client/` | Client orchestration and resolver management, plus shared DNS exchange for the VPN data plane. |
| `internal/vpn/` | Userspace TUN data plane: IPv4/IPv6 packet parsing, TCP state machine, TCP-to-SOCKS5 stream mapping, DNS over UDP/TCP. |
| `internal/socks5/` | RFC 1928/1929 SOCKS5 CONNECT client used per tunneled TCP stream. |
| `pkg/api/` | gomobile-compatible `Handle` API, log ring, bridge streams, TUN attachment (`StartTun`), and local TCP forwarder. |
| `cmd/dnstt-go/` | Diagnostic/forwarding CLI. |
| `integration/` | Unmodified-server interoperability tests and Go/upstream comparison benchmarks. |
| `app/` | Android Kotlin/Compose project and native AAR integration point (`app/libs/dnstt.aar`, generated). |
| `scripts/build-android-lib.sh` | Builds the ARM64 gomobile AAR. |
| `tools/gomobile/` | Separate Go module pinning the gomobile/gobind toolchain and keeping its deps out of the root module. |
| `.github/workflows/` | Go tests, Android APK build/verify, signed release pipeline. |
| `docs/` | Upstream integration and Android design/limitations. |

## Quick start (Go CLI)

The CLI shares the exact library path used by Android.

```bash
# Show pinned upstream revision
go run ./cmd/dnstt-go -version

# Forward local TCP port 127.0.0.1:7000 through tunnel domain t.example.com
# using a server public key, with two resolvers and bounded concurrency.
go run ./cmd/dnstt-go \
  -resolver 1.1.1.1 \
  -resolver tls://dns.example:853 \
  -pubkey-file server.pub \
  -max-outstanding 16 \
  -query-timeout-ms 20000 \
  t.example.com 127.0.0.1:7000

# Compatible resolver flags with upstream dnstt-client:
go run ./cmd/dnstt-go -udp 8.8.8.8 -pubkey 0000...ffff t.example.com 127.0.0.1:7000
go run ./cmd/dnstt-go -doh https://resolver.example/dns-query -pubkey-file server.pub t.example.com 127.0.0.1:7000
go run ./cmd/dnstt-go -dot resolver.example:53 -pubkey-file server.pub t.example.com 127.0.0.1:7000
```

Additional CLI options:

- `-resolver ADDR` repeatable/comma-separated; supports `host[:port]`,
  `udp://`, `tcp://`, `tls://`/`dot://`, `https://.../dns-query`.
- `-max-outstanding N` concurrent DNS exchanges (1..1024, default 16).
- `-query-interval-ms N` fixed minimum spacing between exchanges (0 off).
- `-adaptive-pacing` enable AIMD-style client-side spacing.
- `-query-timeout-ms N` per-exchange timeout (default 20000).
- `-connect-timeout-ms N` handshake timeout (default 30000).
- `-listen ADDR` local forwarder address (default `127.0.0.1:7000`).

The server corresponding to the pinned upstream revision is built from
`third_party/dnstt/dnstt-server` without modification. Example key/domain
setup follows upstream dnstt documentation (run `dnstt-server -gen-key` and
delegate the tunnel zone to the server).

## Go embedding API

```go
h, err := api.New(api.Options{
    Domain:           "t.example.com",
    PublicKey:        "<64 hex chars>",
    Resolvers:        []string{"1.1.1.1", "tls://dns.example:853"},
    MaxOutstanding:   16,
    QueryTimeoutMs:   20000,
    ConnectTimeoutMs: 30000,
})
if err != nil { /* config error */ }
defer h.Close()
if err := h.Start(); err != nil { /* connect error */ }
addr, err := h.StartLocalListener("127.0.0.1:7000")
_ = addr
```

`Handle` methods are gomobile-compatible (scalars/strings/bools/byte slices,
JSON strings, errors); `NewHandle()` + `Configure(...)` +
`SetConnectTimeoutMs(...)` + `SetVpnSocks5Auth(...)` are used by Android
instead of the Go-only `Options` struct. After `Start()` succeeds, Android
detaches the `VpnService` TUN descriptor and calls `StartTun(fd, mtu)`; the
handle takes ownership of `fd` on every return path and closes it on `Stop` or
`Close`. `StartLocalListener`/`StopLocalListener` remain available for the CLI
and desktop use. `StatsJSON()`, `ResolverHealthJSON()`, and `LogsJSON()`
expose counters/health/logs; `AddResolver`, `RemoveResolver`, and
`ResetResolverHealth` manage the live pool; `OpenStream`/`ReadStream`/
`WriteStream`/`CloseStream` expose bounded bridge streams for JNI/custom
integrations. Logs never contain private keys, payloads, credentials, or DNS
message contents.

## Android build and usage

The app requires the ARM64 gomobile AAR:

```bash
export ANDROID_HOME=/path/to/android-sdk
# optional: export ANDROID_NDK_HOME=/path/to/android-sdk/ndk/28.2.13676358
bash scripts/build-android-lib.sh
gradle --no-daemon :app:assembleDebug :app:assembleRelease
adb install -r app/build/outputs/apk/debug/app-debug.apk
```

On the server, run `dnstt-server` with its final upstream argument pointing at
a SOCKS5 proxy, for example:

```bash
# SOCKS5 proxy listening on 127.0.0.1:1080 (unmodified dnstt-server)
dnstt-server -udp :5300 -privkey-file server.key t.example.com 127.0.0.1:1080
```

On the device:

1. Open **dnstt VPN**.
2. On **Settings → Server**, enter the tunnel domain, the 64-hex server public
   key, and optional SOCKS5 username/password if the proxy requires RFC 1929
   authentication.
3. On **Settings → DNS**, add one or more recursive resolvers (host[:port],
   UDP/TCP/DoT/DoH).
4. Optionally configure **Settings → Routing** (all traffic, or split tunnel
   with app/CIDR policy and LAN bypass) and **Settings → Engine** (concurrency,
   timeouts, pacing, auto-retry).
5. On **Home**, press **Connect** and grant Android's VPN permission. The TUN
   interface is established only after the dnstt handshake succeeds.
6. Use the device normally: TCP connections are carried as SOCKS5 CONNECT
   streams through the tunnel, and DNS queries are answered through the
   configured resolver pool. **Profiles** saves/loads configurations, and
   **Status** shows statistics, resolver health, and logs.

The UI reports phase, errors, VPN interface state, statistics, resolver
health, and bounded diagnostic logs. Non-DNS UDP is dropped; see
`docs/android.md` for the full data-plane design and limitations.

### GitHub repository configuration

Add these secrets under **Settings → Secrets and variables → Actions** for
signed tag releases:

- `ANDROID_KEYSTORE_BASE64`: base64 of your release keystore file, e.g.
  `base64 -w0 release.jks` (macOS: `base64 -i release.jks`).
- `KEYSTORE_PASSWORD`: keystore password.
- `KEY_ALIAS`: signing key alias.
- `KEY_PASSWORD`: key password.

Never commit keystore files or passwords (`.gitignore` excludes `*.jks` and
`*.keystore`). `release.yml` builds and verifies the ARM64 AAR and signed APK
on any `v*` tag and publishes `dnstt-<tag>-arm64-v8a.apk` plus its SHA-256 to
the GitHub Release. `build-android.yml` builds debug + release APKs on every
push/PR and uploads artifacts after asserting the APK contains
`lib/arm64-v8a/libgojni.so`.

## Build and test commands

```bash
gofmt -l cmd internal pkg integration   # must be empty
go mod tidy
go vet ./...
go test ./... -count=1
go test -race ./... -count=1
go test ./integration -run '^$' -bench BenchmarkTunnelEcho -benchtime=10x
```

The integration tests build the unmodified upstream `dnstt-server` and
`dnstt-client` from `third_party/dnstt` and start local echo/upstream
processes; they require only a Go toolchain and localhost networking.

### Validation workflow

No build/test commands were run on the local device for this change. GitHub
Actions is the source of truth:

- `.github/workflows/test-go.yml` runs `gofmt` checks, verifies
  `go mod tidy` produces no `go.mod`/`go.sum` diff, runs `go vet ./...`,
  `go test ./...`, and `go test -race ./...` on Go 1.27.x.
- `.github/workflows/build-android.yml` builds `app/libs/dnstt.aar` with the
  pinned gomobile toolchain for `android/arm64`, then runs Gradle for debug and
  release APKs and asserts `lib/arm64-v8a/libgojni.so` is packaged.
- `.github/workflows/release.yml` builds and signs tagged releases from the
  same AAR/APK pipeline.

No new Go module dependencies were added for the VPN data plane (standard
library only), so `go.mod`/`go.sum` execution requirements are unchanged.

## License notes

- Upstream dnstt files under `third_party/dnstt/` and the extracted code in
  `internal/upstreamclient/` are CC0 1.0 Universal; see
  `third_party/dnstt/COPYING`.
- Third-party Go dependencies retain their own licenses (see module cache;
  KCP/smux and Noise are pinned to the upstream versions listed in
  `docs/upstream-integration.md`).
