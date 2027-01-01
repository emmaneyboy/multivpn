# Coding-agent task: complete dnstt-go scaffold

You are a senior Go networking engineer. Complete this repository into a
production-quality Android-oriented client that remains interoperable with a
traditional, unmodified Linux dnstt server.

## Non-negotiable requirements

1. First inspect the entire repository and identify the canonical upstream
   dnstt implementation. Do not assume protocol details from memory.
2. Pin an exact upstream revision and document its URL, revision, license,
   protocol behavior, and Go API in `docs/upstream-integration.md`.
3. Preserve the upstream dnstt wire protocol exactly. Reuse or wrap upstream
   code wherever possible. Do not invent DNS QNAME encoding, packet framing,
   cryptographic handshakes, key derivation, replay protection, or reliability
   behavior.
4. Do not change the traditional Linux server. The first acceptance target is
   interoperability with an unmodified server built from the pinned upstream
   revision.
5. Do not advertise 72 server-side lanes, true multipath, 0-RTT, FEC, new
   encryption, Argon2id accounts, or BBR unless the existing protocol and server
   actually implement them. Treat these as out of scope for Approach A.
6. Never silently add a second encryption layer or change cryptographic
   parameters.
7. Keep all queues and buffers bounded. Handle cancellation and shutdown
   deterministically. Avoid goroutine leaks.
8. Do not log private keys, tunnel payloads, credentials, or sensitive DNS
   contents.

## Implementation objectives

### Phase 1 — protocol adapter
- Implement `internal/protocol.Adapter` using the pinned upstream client.
- If direct reuse is impossible, explain the blocker and propose the smallest
  upstream extraction or adapter patch. Do not write a speculative replacement.
- Preserve upstream handshake, DNS encoding/decoding, framing, crypto, retry,
  and flow-control semantics.
- Add configuration validation and clear error propagation.

### Phase 2 — DNS transport and resolver management
- Verify whether upstream accepts an injected DNS exchange/transport. If not,
  integrate resolver selection at the narrowest safe seam.
- Support multiple configured recursive resolvers with sequential failover.
- Track latency, success rate, timeouts, and consecutive failures.
- Add backoff/cooldown and recovery probes without starving a recovered
  resolver.
- Respect DNS message limits, truncation, EDNS negotiation, and TCP fallback
  as supported by upstream and the resolver.
- Do not rewrite opaque DNS wire messages.
- Add tests using deterministic fake resolvers and a local test DNS server.

### Phase 3 — scheduling and performance
- Bound outstanding exchanges and all queues.
- Add cancellation-aware pacing and configurable concurrency.
- Measure useful tunnel throughput, DNS RTT, timeout rate, retransmissions
  (where observable), CPU, and memory.
- Only implement scheduling that is safe with the upstream protocol's session
  ordering and acknowledgment semantics.
- Do not call a simple token bucket or fixed interval controller “BBR”.
- Keep compression disabled by default. Only enable it if both endpoints
  already support the same compression semantics without breaking wire
  compatibility.

### Phase 4 — Android integration boundary
- Make the Go API suitable for an Android bridge.
- Decide between gomobile and JNI based on actual TUN file-descriptor and
  lifecycle requirements; document the decision.
- Keep `VpnService` ownership in the Android application.
- Document TUN descriptor transfer, MTU, IPv4/IPv6 routes, DNS routing,
  bootstrap resolver bypass, foreground service, reconnect, and shutdown.
- Do not pretend a Go library alone provides Android full-device VPN.

### Phase 5 — validation
- Add unit tests, race tests, fuzz tests for any parsing code owned by this
  project, and integration tests.
- Required commands: `go test ./...`, `go test -race ./...`, `go vet ./...`.
- Add a reproducible interoperability test against an unmodified matching
  `dnstt-server`.
- Test invalid keys, malformed and truncated responses, timeout, resolver
  failure/recovery, cancellation, reconnect, and clean shutdown.
- Add benchmarks and compare against the pinned upstream client under the
  same resolver, server, and network conditions.

## Engineering standards

- Use idiomatic Go, context propagation, structured logging, and explicit
  resource ownership.
- Avoid unnecessary dependencies. Pin versions and explain each dependency.
- Keep public APIs small and document exported identifiers.
- Do not swallow errors or use panic for ordinary runtime failures.
- Add configuration examples and operational documentation.
- Maintain license notices for all reused upstream code.
- Update README with features that are actually implemented and tested only.

## Delivery format

Work in small, reviewable steps. At completion provide:
1. Architecture summary.
2. Exact upstream revision and license.
3. Files changed and rationale.
4. Commands run and their results.
5. Interoperability evidence, including server version and test setup.
6. Known limitations and unimplemented features.
7. Android integration instructions.

If an upstream protocol detail is uncertain, inspect source and tests; do not
guess. If the desired behavior requires server changes, clearly classify it
as incompatible with Approach A and leave it out.
