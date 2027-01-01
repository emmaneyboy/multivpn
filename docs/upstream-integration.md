# Upstream dnstt integration

This repository implements its protocol adapter by wrapping the **pinned
upstream dnstt client** rather than reimplementing any wire format,
cryptography, or reliability behavior. All acceptance tests run against an
**unmodified** `dnstt-server` built from the same revision.

## Canonical upstream source and pin

| Item | Value |
| --- | --- |
| Upstream URL | `https://www.bamsoftware.com/git/dnstt.git` |
| Note | The GitHub repository `bamsoftware/dnstt` does not exist (404); the canonical repository is hosted at `www.bamsoftware.com`. |
| Pinned commit | `0c5c52a57d899c05428c116898941761a2ed83c2` |
| Pinned tag | `v1.20260501.0` |
| Commit date | `2026-05-01T01:13:58Z` |
| License | **CC0 1.0 Universal** (`third_party/dnstt/COPYING`, added upstream in `v1.20241021.0`) |
| Upstream Go module | `www.bamsoftware.com/git/dnstt.git` (Go 1.21 declared in upstream `go.mod`) |
| Vendored tree | `third_party/dnstt/` (pristine copy of the pinned tree with `.git` removed) |

The complete pristine upstream tree is kept under `third_party/dnstt/` and is
used directly to build the unmodified `dnstt-server` and upstream
`dnstt-client` binaries for interoperability tests. No upstream file in
`third_party/dnstt/` is modified. The root `go.mod` requires the upstream
module at `v0.0.0` and replaces it with `./third_party/dnstt` so the committed
source tree is the only upstream code used.

## Which upstream files are used

### Directly imported, unmodified upstream packages

The project imports these packages directly from `third_party/dnstt` via the
`www.bamsoftware.com/git/dnstt.git` module path:

- `www.bamsoftware.com/git/dnstt.git/dns`: DNS wire message
  marshal/unmarshal and `ParseName` used for the tunnel domain. The project's
  DNS transports never rewrite the opaque DNS wire messages produced by this
  package.
- `www.bamsoftware.com/git/dnstt.git/noise`: Noise handshake wrapper
  (`Noise_NK_25519_ChaChaPoly_BLAKE2s`) and key encode/decode helpers.
- `www.bamsoftware.com/git/dnstt.git/turbotunnel`: `ClientID`,
  `QueuePacketConn`, and `QueueSize` used by the extracted upstream DNS packet
  connection.

### Extracted upstream client files (minimal documented patches)

Upstream `dnstt-client` is a `package main` that combines DNS packet framing,
KCP, Noise, smux, and a local TCP listener. To reuse the exact protocol code
inside a library while allowing multiple smux streams and deterministic
shutdown, two upstream files were extracted into
`internal/upstreamclient/`:

| Extracted file | Upstream source | Changes |
| --- | --- | --- |
| `internal/upstreamclient/dns.go` | `dnstt-client/dns.go` | Package renamed to `upstreamclient`; standard `log.Printf` replaced by a pluggable logger (`SetLogger`, default no-op) so a library never writes to global stderr; added `Close()` and a `closed` channel so `sendLoop`/`recvLoop` stop deterministically and do not log expected shutdown errors; stopped the poll timer on exit and made timer-drain non-blocking; gofmt/comment formatting only. The DNS name encoding, base32 encoding, padding generation, TXT response parsing, polling schedule, and packet queues are unchanged. |
| `internal/upstreamclient/session.go` | `dnstt-client/main.go` (`run()` and MTU helpers) | Package renamed; `run()`'s local TCP listener loop removed and replaced with an exported `Session` that exposes smux `OpenStream`/`OpenStreamContext`, `Close`, and session metadata; `DialSession` accepts a `context.Context` so a blocked Noise handshake can be cancelled by closing the KCP connection; the KCP options, `SetStreamMode(true)`, `SetNoDelay(0,0,0,1)`, `SetWindowSize(turbotunnel.QueueSize/2, turbotunnel.QueueSize/2)`, MTU calculation (`EffectiveMTU`), `noise.NewClient`, and smux configuration (`Version=2`, `KeepAliveTimeout=2m`, `MaxStreamBuffer=1MiB`) are copied verbatim from upstream `run()`. |

The client's upstream `utls` DoH/DoT transport code in `dnstt-client/main.go`
is **not** used by the library: the project supplies its own managed DNS
transports (UDP with TCP fallback, TCP, DoT, DoH) underneath the unmodified
upstream `DNSPacketConn`. The dnstt DNS wire protocol on the wire is identical;
the TLS ClientHello fingerprint camouflage of the upstream CLI is not applied
by the embedded client (see Known limitations).

### Project-owned adapter and transport code

- `internal/protocol/adapter_upstream.go`: `UpstreamAdapter`, implementing the
  original `protocol.Adapter` and the session-oriented
  `protocol.SessionAdapter`. It validates configuration, calls
  `upstreamclient.DialSession`, and tracks sessions for adapter close.
- `internal/protocol/packetconn.go`: a bounded, asynchronous `net.PacketConn`
  placed at upstream's documented injection seam. Upstream's
  `DNSPacketConn` already accepts any `net.PacketConn`; this implementation
  enqueues opaque packets from `WriteTo`, runs `MaxOutstanding` worker
  exchanges, and returns responses from `ReadFrom`. No DNS bytes are modified.
- `internal/protocol/adapter.go`: original `Adapter` interface
  (`Dial(ctx, DNSExchanger, Config) (net.Conn, error)`), `Close`, `Config`
  validation, `Stats`, and the `Session`/`SessionAdapter` extension.
- `internal/dns/`: resolver pool (`resolver.go`) and managed standard DNS
  transports (`transport.go`).
- `internal/scheduler/`: fixed-interval pacer, bounded concurrency queue, and
  client-side AIMD adaptive pacer.
- `internal/client/`: lifecycle wrapper combining validation, resolver pool,
  and adapter.
- `pkg/api/`: gomobile-compatible embedding API (`Handle`), bounded bridge
  streams, log ring, stats/health JSON, and local TCP forwarder.
- `cmd/dnstt-go/`: diagnostic/forwarding CLI compatible with upstream
  `dnstt-client` flag names for resolver/key/domain/local address, plus
  project-specific flags.

## Upstream protocol behavior preserved

The project does not invent or alter:

- DNS QNAME encoding of `ClientID` + length-prefixed/padded protocol packets.
- Downstream TXT record parsing and validation (domain suffix check, format
  checks).
- EDNS OPT handling: the upstream client advertises a 4096-byte UDP payload
  size; the upstream server requires an EDNS payload of at least the effective
  MTU (`1280 - 40 - 8 = 1232` by default). The project passes upstream's exact
  messages through unchanged.
- KCP reliability, retransmission, polling schedule, queue sizes, and stream
  mode.
- Noise NK handshake, key handling, replay protection, and the single
  application encryption layer.
- smux v2 multiplexing over the Noise channel: each smux stream is a TCP
  connection opened by the unmodified server to its configured upstream
  address.
- Server compatibility: `dnstt-server` is not modified or patched.

### Compression

Compression is **not** part of the dnstt wire protocol. `client.Config` rejects
`EnableCompress=true` with an error and the default is disabled. No
compression algorithm is advertised or applied.

### Resolver and transport seam

Upstream `DNSPacketConn` accepts an injected `net.PacketConn` (`NewDNSPacketConn(transport,
addr, domain)`). This is the narrowest safe integration seam:

1. `dns.Pool` selects a resolver with sequential rotating failover, per-resolver
   timeouts, exponential cooldown/backoff, health metrics, and recovery probes.
2. Managed transports send the opaque query over UDP (with request-ID
   demultiplexing on a persistent socket and automatic TCP fallback on TC),
   TCP (2-byte length framing), DoT (TLS, persistent serialized connection),
   or DoH (HTTP POST `application/dns-message` with empty `User-Agent` as in
   upstream, hardened Content-Type/status/size checks).
3. `packetConn` bounds concurrency, queues, and pacing, then hands responses
   back to upstream `DNSPacketConn`, which performs all protocol parsing.

Sequential failover attempts one resolver at a time. It is **not** multipath
and never duplicates a query across resolvers simultaneously.

## Upstream Go API used

- `dns.ParseName(name string) (Name, error)`
- `dns.MessageFromWireFormat` / `dns.Message.ToWireFormat` (inside extracted
  upstream `upstreamclient/dns.go`)
- `noise.DecodeKey`, `noise.NewClient`, `noise.KeyLen`
- `turbotunnel.QueueSize`, `turbotunnel.NewQueuePacketConn`,
  `turbotunnel.ClientID`
- `kcp.NewConn2`, `kcp.UDPSession` options/methods
- `smux.Client`, `smux.Config`, `smux.Session.OpenStream`
- Upstream server/client command line used by tests and benchmarks:
  `dnstt-server -udp ADDR -privkey HEX DOMAIN UPSTREAM` and
  `dnstt-client -udp ADDR -pubkey HEX DOMAIN LOCALADDR`.

## Dependencies and why they are pinned

Root `go.mod` pins the exact upstream dependency versions used by the pinned
dnstt tree:

| Dependency | Version | Rationale |
| --- | --- | --- |
| `www.bamsoftware.com/git/dnstt.git` | local replace of commit `0c5c52a5...` | Pinned upstream protocol code (CC0 1.0). |
| `github.com/xtaci/kcp-go/v5` | `v5.6.8` | Upstream KCP transport. |
| `github.com/xtaci/smux` | `v1.5.24` | Upstream stream multiplexer. |
| `github.com/flynn/noise` | `v1.0.0` (indirect) | Noise implementation used by upstream `noise` package. |
| `github.com/klauspost/cpuid/v2`, `reedsolomon`; `github.com/pkg/errors`; `github.com/templexxx/cpu`, `xorsimd`; `github.com/tjfoc/gmsm`; `golang.org/x/crypto`, `x/net`, `x/sys` | versions from upstream `go.mod` (`x/crypto v0.21.0`, `x/net v0.23.0`, `x/sys v0.18.0`) | Transitive dependencies of kcp-go/smux/upstream; kept at upstream's pinned versions. |

The unmodified upstream CLI also uses `github.com/refraction-networking/utls`
for DoH/DoT ClientHello camouflage. It remains in `third_party/dnstt/go.mod`
for building the pristine upstream binaries in tests/benchmarks, but is not a
dependency of the root module because the embedded client uses standard
`crypto/tls`/`net/http` transports and the Noise/KCP/smux protocol layers.

### Android gomobile tool module

Current `golang.org/x/mobile` (pinned in `scripts/build-android-lib.sh` and
`tools/gomobile/go.mod` at pseudo-version
`v0.0.0-20261210021432-8278c22f72ca`) requires `golang.org/x/mobile` to be in
the dependency graph of the module used to run `gomobile bind`. To keep the
root client module and all Go tests pinned to upstream's exact dependency
versions, the gomobile toolchain lives in a separate `tools/gomobile` module
(with a `replace` to the root module and to `third_party/dnstt`). Running
`gomobile bind` from that module selects newer transitive
`golang.org/x/crypto`, `golang.org/x/net`, and `golang.org/x/sys` versions for
the Android AAR build only (recorded in `tools/gomobile/go.sum`); the Go
CLI/API/tests and the unmodified upstream binaries continue to build with
upstream's pinned versions from root `go.mod` and `third_party/dnstt/go.mod`.
The gomobile execution path itself is scripted in `.github/workflows/`
(`build-android.yml` and `release.yml`) because the local validation host had
no Android SDK/NDK.

## Interoperability tests

`integration/` builds the unmodified upstream `dnstt-server` and
`dnstt-client` from `third_party/dnstt` with `go build` exactly in their own
module directories, starts a local TCP echo upstream, and runs:

- `TestInteropUnmodifiedServerSession`: valid handshake, two concurrent smux
  streams over one session, bidirectional echo, DNS stats and resolver health,
  session close.
- `TestInteropAPIHandleLocalForwarder`: gomobile-facing `Handle`, local TCP
  forwarder, bridge stream API, stats/logs JSON, stop/reconnect, close.
- `TestInteropWrongKeyThenGoodKey`: wrong key fails via timeout/cancellation
  and a subsequent valid session works on the same server.
- `TestInteropResolverFailoverLive`: dead UDP resolver ahead of the live
  server; sequential failover connects and passes data, with failures and
  successes recorded.
- `TestInteropCancelDuringHandshake`: context cancellation aborts a stalled
  handshake promptly and a later valid session succeeds.
- `TestInteropUpstreamClientBaseline`: the unmodified upstream `dnstt-client`
  binary connects to the same unmodified server and echoes data, proving the
  harness and pinned baseline on the test platform.
- `BenchmarkTunnelEchoGo` / `BenchmarkTunnelEchoUpstreamClient`: same local
  server, echo upstream, UDP resolver, and 512-byte connection/echo workload
  for comparing the project against the pinned upstream client.

Additional unit tests cover DNS transports (fake UDP server with out-of-order
responses, TCP fallback on truncation, malformed/truncated responses, DoT
connection reuse, DoH headers/errors), resolver cooldown/recovery,
cancellation, protocol config validation, bounded concurrency/queue drops,
adaptive pacing, bridge/API, and fuzz targets for project-owned parsing
helpers.

## Known limitations related to upstream

- The upstream CLI's `-doh`/`-dot` uTLS fingerprint camouflage is not used by
  the embedded client; it uses Go standard TLS/HTTP transports. Wire-level
  dnstt compatibility is unchanged.
- The upstream CLI supports HTTP(S) proxy environment variables for some
  transports; the embedded managed transports intentionally ignore proxy
  environment variables and connect directly (no proxy support in the Android
  app).
- Upstream's DNS-over-HTTPS verification behavior and certificate roots use
  Go standard verification; a custom `TLSConfig` can be supplied to
  `dns.PoolOptions` by Go embedders, but not from the current Android UI.
- No server-side changes are made, so any feature requiring a server change
  (multipath, 0-RTT, FEC, server-side lanes, compression, new crypto) is out
  of scope and not claimed.
