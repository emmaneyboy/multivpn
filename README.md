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
- **Embedding API and CLI** (`pkg/api`, `cmd/dnstt-go`): `Handle` with
  configure/start/stop/close, state/stats/resolver-health/log JSON, bounded
  log ring, bridge streams, and a bounded local TCP forwarder; CLI diagnostic
  and forwarding client with upstream-compatible `-udp`, `-doh`, `-dot`,
  `-pubkey`, `-pubkey-file`, domain and local-listener usage.
- **Android app** (`app/`): Kotlin + Jetpack Compose + Material 3 + MVVM +
  `VpnService` foreground lifecycle host, gomobile ARM64 AAR integration, and
  screens for Dashboard, Connection controls, Server configuration, DNS
  resolver management, Connection statistics, Logs, and Settings. Debug and
  release APK builds; release signing via GitHub secrets.
- **Tests, fuzz targets, benchmarks** (`internal/**`, `integration/`):
  deterministic fake UDP/TCP/DoT/DoH servers, malformed/truncated response tests,
  timeout/cancellation/reconnect/clean shutdown tests, fuzz functions for
  project-owned resolver parsing and TC-flag helper, packet-conn/scheduler
  benchmarks, and live interoperability tests plus benchmarks against an
  unmodified upstream server and client.
- **CI workflows**: `.github/workflows/test-go.yml`,
  `.github/workflows/build-android.yml`, `.github/workflows/release.yml`.

## Known limitations / not implemented

- **No full-device Android VPN data plane.** The Android app runs in **local
  TCP forwarder (proxy) mode**: `DnsttVpnService` owns foreground lifecycle but
  does not call `VpnService.Builder.establish()` because no userspace TCP/IP
  stack is bundled yet. Connections to `127.0.0.1:<listen port>` are forwarded
  through the tunnel to the upstream TCP service configured on
  `dnstt-server`. The UI states this explicitly and does not claim VPN
  protection. See `docs/android.md` for the future TUN/fd/routes/DNS design.
- **Android ABI is `arm64-v8a` only** initially.
- **Embedded client does not use uTLS ClientHello camouflage** for DoT/DoH
  (standard Go TLS/HTTP is used); wire-level dnstt compatibility is unchanged.
- **No HTTP(S) proxy support** in embedding/Android transports.
- **No silent reconnection after a dropped established session**; failed
  connection attempts can auto-retry every 5 seconds when enabled, and the UI
  offers Reconnect. This is documented rather than hidden.
- The Android Gradle/APK build was not run in the local environment (no
  JDK/Gradle/Android SDK installed there); it is fully scripted in GitHub
  Actions, which verifies `lib/arm64-v8a/libgojni.so` inside the AAR and APKs.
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
| `internal/client/` | Client orchestration and resolver management. |
| `pkg/api/` | gomobile-compatible `Handle` API, log ring, bridge streams, local TCP forwarder. |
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
`SetConnectTimeoutMs(...)` are used by Android instead of the Go-only
`Options` struct. `StatsJSON()`, `ResolverHealthJSON()`, and `LogsJSON()`
expose counters/health/logs; `AddResolver`, `RemoveResolver`, and
`ResetResolverHealth` manage the live pool; `OpenStream`/`ReadStream`/
`WriteStream`/`CloseStream` expose bounded bridge streams for future JNI/netstack
integration. Logs never contain private keys, payloads, credentials, or DNS
message contents.

## Android build and usage

The app requires the ARM64 gomobile AAR:

```bash
export ANDROID_HOME=/path/to/android-sdk
# optional: export ANDROID_NDK_HOME=/path/to/android-sdk/ndk/27.2.12479018
bash scripts/build-android-lib.sh
gradle --no-daemon :app:assembleDebug :app:assembleRelease
adb install -r app/build/outputs/apk/debug/app-debug.apk
```

On the device:

1. Open **dnstt tunnel**.
2. On **Server**, enter the tunnel domain and server public key (64 hex).
3. On **DNS**, add one or more recursive resolvers (UDP/TCP/DoT/DoH).
4. Adjust **Settings** (listen port, concurrency, timeouts, pacing, auto-retry).
5. On **Dashboard** or **Connection**, press **Start tunnel** / **Reconnect**.
6. Forward traffic: `adb forward tcp:7000 tcp:7000` from a desktop, then
   connect to the forwarded local port; the connection is carried through the
   tunnel to the server's configured upstream TCP service. Or connect an
   on-device app to `127.0.0.1:7000`.

The UI reports phase, errors, local listener address, statistics, resolver
health, and bounded diagnostic logs. **This is proxy mode, not full-device TUN
VPN**; see `docs/android.md`.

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

### Local validation results in this environment

Local environment: Windows, Go 1.27.1; no JDK/Gradle/Android SDK and no C
compiler (`gcc`/`clang` missing).

- `go build ./...` — pass.
- `go test ./... -count=1` — pass across all packages including `integration`
  (unmodified upstream server interop).
- `go vet ./...` — pass.
- `gofmt -l cmd internal pkg integration` — empty.
- `go test -race ./...` — **not runnable locally** because `-race` requires
  cgo and no C compiler is installed on this Windows host; the CI workflow
  runs it on Linux (`ubuntu-latest`, default cgo enabled).
- `gobind -lang=java -javapkg=com.dnsttgo ./pkg/api` — generated the Java
  binding layout used by Kotlin (`com.dnsttgo.api.Api` and
  `com.dnsttgo.api.Handle` with the expected lower-camel method names and
  `long` numeric parameters).
- `GOOS=android GOARCH=arm64 CGO_ENABLED=0 go build example.com/dnstt-go/pkg/api`
  (from `tools/gomobile`) — pass, verifying the bound package and its
  dependencies compile for Android/ARM64.
- `go test ./internal/dns -run '^$' -fuzz ... -fuzztime=3s` for
  `FuzzNormalizeResolver` and `FuzzIsTruncated` — pass.
- Short comparison benchmark (`-benchtime=10x`) against the unmodified upstream
  client under identical local server/echo/UDP conditions (one new forwarded
  TCP connection + 512-byte echo round trip):
  `BenchmarkTunnelEchoGo-4 ≈ 162 ms/op` vs
  `BenchmarkTunnelEchoUpstreamClient-4 ≈ 52 ms/op` (10 samples, cold build
  included in total wall time; measure longer with `-benchtime=1s` for stable
  figures). The upstream client has less per-connection overhead; both use the
  same unmodified server and wire protocol.
- Android/Gradle APK build was not run locally (no JDK/Gradle/Android SDK);
  CI workflows install the toolchain, build the ARM64 AAR, run Gradle, and
  verify `lib/arm64-v8a/libgojni.so` inside the APK.

## License notes

- Upstream dnstt files under `third_party/dnstt/` and the extracted code in
  `internal/upstreamclient/` are CC0 1.0 Universal; see
  `third_party/dnstt/COPYING`.
- Third-party Go dependencies retain their own licenses (see module cache;
  KCP/smux and Noise are pinned to the upstream versions listed in
  `docs/upstream-integration.md`).
