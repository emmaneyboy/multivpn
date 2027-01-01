# Android integration

## What this repository ships

- `pkg/api` is the Go engine boundary. It is bound with **gomobile** into
  `app/libs/dnstt.aar` targeting `android/arm64` (API 24+), package
  `com.dnsttgo.api` (class `Api` with `Api.newHandle()` and class `Handle`).
- `app/` is a Kotlin + Jetpack Compose + Material 3 + MVVM Android application
  named **dnstt tunnel** (`com.example.dnstt`). It targets SDK 35, min SDK 24,
  and initial ABI `arm64-v8a`.
- Screens: Dashboard, Connection controls, Server configuration, DNS resolver
  management, Connection statistics, Logs, and Settings.
- `DnsttVpnService` is the Android-owned `VpnService` foreground lifecycle
  host. `TunnelManager` owns the Go `Handle` for the process, configures it,
  starts/stops it, discovers bridge streams, polls JSON state/stats/health/logs,
  and manages the loopback TCP forwarder.
- Build and packaging are CI-verifiable: `.github/workflows/build-android.yml`
  builds the ARM64 AAR with gomobile **before** Gradle packages debug and
  release APKs, then unzips each APK and asserts
  `lib/arm64-v8a/libgojni.so` is present.

## gomobile vs JNI decision

**Decision: gomobile bind for the Go library; Kotlin owns `VpnService` and UI.**

Rationale:

- The current engine surface needs only scalar/string/byte-slice methods,
  JSON snapshots, and a local TCP listener managed in Go. gomobile exposes
  `Handle.Configure(...)`, `Start()`, `Stop()`, `Close()`, `StatsJSON()`,
  `ResolverHealthJSON()`, `LogsJSON()`, `AddResolver/RemoveResolver`,
  `StartLocalListener/StopLocalListener`, and bridge stream methods directly
  without a handwritten JNI layer.
- Android `VpnService` consent, foreground service notification, route
  policy, app lifecycle, and any future TUN file descriptor ownership belong
  in Kotlin. A Go library alone does **not** provide Android full-device VPN.
- A full-device data plane needs a userspace TCP/IP stack to read/write IP
  packets on a TUN descriptor (`ParcelFileDescriptor.detachFd()` or a JNI/syscall
  wrapper). If that stack is added later, the descriptor transfer boundary
  should be a small dedicated JNI bridge or a separate Go package accepting the
  fd; it does not require changing the protocol adapter. gomobile is therefore
  sufficient for the tunnel control/proxy API in this release.

## Current runtime mode: local TCP forwarder (proxy mode)

This release is deliberately honest about its VPN scope:

- `DnsttVpnService` extends `VpnService` and runs as a foreground service
  (`foregroundServiceType="specialUse"`, notification channel
  `dnstt tunnel`), owns tunnel lifecycle, and is started/stopped by the UI.
- It does **not** call `VpnService.Builder.establish()` yet. Doing so without a
  userspace TCP/IP stack would blackhole the device's traffic. Therefore the
  Android app currently runs in **proxy mode**: after connecting, the Go engine
  listens on `127.0.0.1:<listen port>` (default `7000`), and every accepted TCP
  connection opens a new smux stream through the dnstt tunnel to the upstream
  TCP address configured on `dnstt-server`.
- Use `adb forward tcp:7000 tcp:7000` to expose the device loopback listener to
  a desktop, or point a local app at `127.0.0.1:7000`. All forwarded TCP
  connections share one Noise/KCP session and multiplex over smux.
- A server configured to forward to a single TCP service will send all local
  connections to that service. To browse arbitrary destinations, the server's
  upstream would need to be a proxy (for example an HTTP/SOCKS proxy) and the
  client side would need a matching local proxy; that is not bundled here.
- The UI clearly labels this as "Proxy mode (not full-device VPN)" and does
  not claim VPN protection.

## Future TUN data-plane design (not implemented)

When full-device VPN is added:

1. **Consent and builder (Kotlin)**: call `VpnService.prepare(context)` from the
   Activity, then in the service build a TUN with
   `Builder().addAddress(...).addRoute(...).setMtu(...).setSession(...)` and
   call `establish()`. Only report connected after both TUN and tunnel succeed.
2. **MTU**: set the TUN MTU conservatively (e.g. 1280 or lower) so inner
   packets fit the dnstt effective payload MTU. Upstream computes effective
   MTU from the tunnel domain; `internal/protocol.Config.Validate` rejects
   domains leaving less than 80 bytes. Compute the available payload with the
   same upstream formula and account for TCP/IP + Noise/KCP/smux overhead.
3. **Route split and bootstrap bypass**: add IPv4/IPv6 routes only for intended
   traffic and exclude the recursive resolver traffic used by the tunnel from
   entering the TUN (using `addDisallowedApplication` for the VPN app itself, or
   a protected socket bound to the underlying network with
   `VpnService.protect(fd)`). Bootstrap DNS/DoH/DoT traffic must not loop into
   the tunnel.
4. **DNS routing**: either expose a local DNS proxy on a loopback address and
   add it via `Builder.addDnsServer(...)`, or document that apps use private
   DNS through the tunnel. System DNS queries must be handled by a resolver
   that forwards to the configured recursive resolvers without recursion
   loops. The current Kotlin app has no local DNS responder.
5. **Descriptor transfer**: detach the TUN `ParcelFileDescriptor` and pass the
   fd to a Go userspace netstack or keep netstack in Kotlin/Java with a
   separate protocol bridge. Never pass an fd across gomobile calls without a
   clear ownership rule; close it deterministically on `onRevoke`/`onDestroy`.
6. **Foreground service**: call `startForeground` within the Android timeout,
   use the declared foreground service type, and post a notification with a
   stop action. Pause/reconnect on network changes; re-establish TUN and
   session on `onRevoke`.
7. **Clean shutdown and reconnect**: `onDestroy`/`onRevoke` must cancel the
   session, close the local listener and any TUN descriptor, and close the Go
   `Handle`. The app provides Reconnect (stop then start) and optional
   auto-retry every 5 seconds for failed handshakes.

## Building the Android app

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
  auto-selects the newest NDK under `$ANDROID_HOME/ndk` if `ANDROID_NDK_HOME`
  is unset.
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

The local development environment used for the Go tests did not have
JDK/Gradle/Android SDK installed, so the Gradle build itself was not run
locally; the GitHub Actions workflow installs the toolchain and runs the full
AAR + Gradle + APK verification pipeline.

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
- The app uses standard Go TLS/HTTP transports for DoT/DoH and UDP/TCP DNS; it
  does not use the upstream CLI's uTLS camouflage.
- All DNS transports connect directly (no HTTP proxy support). DNS resolver
  addresses may be `host[:port]`, `udp://`, `tcp://`, `tls://`/`dot://`, or
  `https://.../dns-query`.
- Compression is unsupported by the dnstt wire protocol and rejected by the
  Go config; the UI keeps it disabled.
- Resolver failover is sequential with cooldown; it is not multipath, and the
  app does not advertise 72 lanes, 0-RTT, FEC, BBR, or new crypto.
- Connection loss after a successful handshake is not auto-detected by the
  engine; the UI offers Reconnect. Auto-retry covers failed connection attempts
  (every 5 seconds while the service is running and enabled).
- The bridge stream API (`OpenStream`/`ReadStream`/`WriteStream`/`CloseStream`)
  is exposed for future JNI/netstack integrations, bounded to 256 streams and
  64 KiB per read; the current UI uses the Go local TCP forwarder.
- Logs are bounded to 256 entries, redact no payloads because no payloads/keys
  are ever logged, and are cleared when the service handle is recreated.
