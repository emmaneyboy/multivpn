module example.com/dnstt-go/tools/gomobile

go 1.26.0

tool (
	golang.org/x/mobile/cmd/gobind
	golang.org/x/mobile/cmd/gomobile
)

require example.com/dnstt-go v0.0.0-00010101000000-000000000000

require (
	github.com/flynn/noise v1.0.0 // indirect
	github.com/klauspost/cpuid/v2 v2.2.6 // indirect
	github.com/klauspost/reedsolomon v1.12.0 // indirect
	github.com/pkg/errors v0.9.1 // indirect
	github.com/templexxx/cpu v0.1.0 // indirect
	github.com/templexxx/xorsimd v0.4.2 // indirect
	github.com/tjfoc/gmsm v1.4.1 // indirect
	github.com/xtaci/kcp-go/v5 v5.6.8 // indirect
	github.com/xtaci/smux v1.5.24 // indirect
	golang.org/x/crypto v0.61.0 // indirect
	golang.org/x/mobile v0.0.0-20261210021432-8278c22f72ca // indirect
	golang.org/x/mod v0.44.0 // indirect
	golang.org/x/net v0.65.0 // indirect
	golang.org/x/sync v0.25.0 // indirect
	golang.org/x/sys v0.51.0 // indirect
	golang.org/x/tools v0.54.0 // indirect
	www.bamsoftware.com/git/dnstt.git v0.0.0 // indirect
)

replace (
	example.com/dnstt-go => ../..
	www.bamsoftware.com/git/dnstt.git => ../../third_party/dnstt
)
