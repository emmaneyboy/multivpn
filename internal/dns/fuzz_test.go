package dns

import "testing"

// FuzzNormalizeResolver checks the project-owned resolver parser never panics
// and that accepted inputs produce a non-empty endpoint and known transport.
func FuzzNormalizeResolver(f *testing.F) {
	seeds := []string{
		"",
		"8.8.8.8",
		"8.8.8.8:53",
		"[2001:4860:4860::8888]:53",
		"udp://1.1.1.1",
		"tcp://1.1.1.1:5353",
		"tls://dns.example",
		"https://dns.example/dns-query",
		"https://",
		"ftp://x",
		"::",
		"tls://[::1]:853",
		"https://user:pass@example.com/path?x=1",
	}
	for _, s := range seeds {
		f.Add(s, "")
		f.Add(s, "doh")
	}
	f.Fuzz(func(t *testing.T, address, transport string) {
		kind, endpoint, err := NormalizeResolver(Resolver{Address: address, Transport: transport})
		if err != nil {
			return
		}
		switch kind {
		case TransportUDP, TransportTCP, TransportTLS, TransportHTTPS:
		default:
			t.Fatalf("unexpected transport %q for %q", kind, address)
		}
		if endpoint == "" {
			t.Fatalf("empty endpoint for %q", address)
		}
	})
}

// FuzzTruncated checks parsing of the 2-byte DNS TC flag helper is total.
func FuzzIsTruncated(f *testing.F) {
	f.Add([]byte{})
	f.Add([]byte{0, 0})
	f.Add([]byte{0, 2})
	f.Add([]byte{0x81, 0x82})
	f.Fuzz(func(t *testing.T, b []byte) {
		_ = isTruncated(b)
	})
}
