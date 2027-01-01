// dnstt-go is a diagnostic and local-forwarding client for the dnstt wire
// protocol. It shares the exact protocol implementation used by the Android
// library: the pinned upstream dnstt client wrapped by internal/upstreamclient.
package main

import (
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"www.bamsoftware.com/git/dnstt.git/noise"

	"example.com/dnstt-go/pkg/api"
)

const (
	upstreamRevision = "0c5c52a57d899c05428c116898941761a2ed83c2"
	upstreamTag      = "v1.20260501.0"
)

type resolverList []string

func (r *resolverList) String() string { return strings.Join(*r, ",") }
func (r *resolverList) Set(v string) error {
	*r = append(*r, api.ParseResolvers(v)...)
	return nil
}

func main() {
	var (
		resolvers        resolverList
		udpAddr          string
		dohURL           string
		dotAddr          string
		pubkeyHex        string
		pubkeyFile       string
		listenAddr       string
		maxOutstanding   int
		intervalMs       int
		adaptive         bool
		queryTimeoutMs   int
		connectTimeoutMs int
		authMode         string
		authUser         string
		authPass         string
		authPassEnv      string
		authToken        string
		authTokenEnv     string
		authClientKey    string
		showVersion      bool
	)
	flag.Var(&resolvers, "resolver", "recursive DNS resolver (repeatable, comma-separated; udp/tcp/tls/https supported)")
	flag.StringVar(&udpAddr, "udp", "", "UDP DNS resolver address (compatible with upstream dnstt-client)")
	flag.StringVar(&dohURL, "doh", "", "DoH resolver URL (compatible with upstream dnstt-client)")
	flag.StringVar(&dotAddr, "dot", "", "DoT resolver address (compatible with upstream dnstt-client)")
	flag.StringVar(&pubkeyHex, "pubkey", "", "server public key (64 hex digits)")
	flag.StringVar(&pubkeyFile, "pubkey-file", "", "read server public key from file")
	flag.StringVar(&listenAddr, "listen", "127.0.0.1:7000", "local TCP listen address for forwarded connections")
	flag.IntVar(&maxOutstanding, "max-outstanding", 16, "maximum concurrent DNS exchanges (1..1024)")
	flag.IntVar(&intervalMs, "query-interval-ms", 0, "optional minimum spacing between DNS queries in milliseconds")
	flag.BoolVar(&adaptive, "adaptive-pacing", false, "enable client-side AIMD query pacing")
	flag.IntVar(&queryTimeoutMs, "query-timeout-ms", 20000, "per DNS exchange timeout in milliseconds")
	flag.IntVar(&connectTimeoutMs, "connect-timeout-ms", 30000, "handshake timeout in milliseconds")
	flag.StringVar(&authMode, "auth-mode", "none", "optional stream auth mode: none, auto, password, token, pubkey, socks5")
	flag.StringVar(&authUser, "auth-user", "", "optional username for stream-level auth")
	flag.StringVar(&authPass, "auth-pass", "", "optional password for stream-level auth (prefer -auth-pass-env)")
	flag.StringVar(&authPassEnv, "auth-pass-env", "", "environment variable name containing the auth password")
	flag.StringVar(&authToken, "auth-token", "", "optional token for stream-level auth (prefer -auth-token-env)")
	flag.StringVar(&authTokenEnv, "auth-token-env", "", "environment variable name containing the auth token")
	flag.StringVar(&authClientKey, "auth-client-key", "", "optional client key/credential for pubkey auth fallback")
	flag.BoolVar(&showVersion, "version", false, "print pinned upstream revision and exit")
	flag.Usage = func() {
		fmt.Fprintf(flag.CommandLine.Output(), "Usage:\n  %s [options] DOMAIN [LOCALADDR]\n\n", os.Args[0])
		fmt.Fprintf(flag.CommandLine.Output(), "Example:\n  %s -resolver 8.8.8.8 -resolver 1.1.1.1 -pubkey HEX t.example.com 127.0.0.1:7000\n\n", os.Args[0])
		flag.PrintDefaults()
	}
	flag.Parse()

	if showVersion {
		fmt.Printf("dnstt-go upstream %s (%s)\n", upstreamTag, upstreamRevision)
		return
	}
	if flag.NArg() < 1 || flag.NArg() > 2 {
		flag.Usage()
		os.Exit(2)
	}
	domain := flag.Arg(0)
	if flag.NArg() == 2 {
		listenAddr = flag.Arg(1)
	}

	if pubkeyFile != "" {
		if pubkeyHex != "" {
			fatal("only one of -pubkey and -pubkey-file may be used")
		}
		b, err := os.ReadFile(pubkeyFile)
		if err != nil {
			fatal("cannot read public key: %v", err)
		}
		if _, err := noise.DecodeKey(strings.TrimSpace(string(b))); err != nil {
			fatal("public key file: %v", err)
		}
		pubkeyHex = strings.TrimSpace(string(b))
	}
	if pubkeyHex == "" {
		fatal("one of -pubkey or -pubkey-file is required")
	}
	if _, err := noise.DecodeKey(pubkeyHex); err != nil {
		fatal("public key: %v", err)
	}

	var allResolvers []string
	allResolvers = append(allResolvers, resolvers...)
	if udpAddr != "" {
		allResolvers = append(allResolvers, "udp://"+udpAddr)
	}
	if dohURL != "" {
		allResolvers = append(allResolvers, dohURL)
	}
	if dotAddr != "" {
		allResolvers = append(allResolvers, "tls://"+dotAddr)
	}
	if len(allResolvers) == 0 {
		fatal("at least one resolver is required (-resolver, -udp, -doh, or -dot)")
	}

	if authPassEnv != "" {
		if authPass != "" {
			fatal("only one of -auth-pass and -auth-pass-env may be used")
		}
		v, ok := os.LookupEnv(authPassEnv)
		if !ok {
			fatal("environment variable %q is not set", authPassEnv)
		}
		authPass = v
	}
	if authTokenEnv != "" {
		if authToken != "" {
			fatal("only one of -auth-token and -auth-token-env may be used")
		}
		v, ok := os.LookupEnv(authTokenEnv)
		if !ok {
			fatal("environment variable %q is not set", authTokenEnv)
		}
		authToken = v
	}

	h, err := api.New(api.Options{
		Domain:           domain,
		PublicKey:        pubkeyHex,
		Resolvers:        allResolvers,
		MaxOutstanding:   maxOutstanding,
		QueryIntervalMs:  intervalMs,
		AdaptivePacing:   adaptive,
		QueryTimeoutMs:   queryTimeoutMs,
		ConnectTimeoutMs: connectTimeoutMs,
		AuthMode:         authMode,
		Username:         authUser,
		Password:         authPass,
		AuthToken:        authToken,
		ClientKey:        authClientKey,
	})
	if err != nil {
		fatal("configuration: %v", err)
	}
	defer h.Close()

	if err := h.Start(); err != nil {
		fatal("connect: %v", err)
	}
	fmt.Fprintf(os.Stderr, "dnstt-go: connected (upstream %s)\n", upstreamTag)
	addr, err := h.StartLocalListener(listenAddr)
	if err != nil {
		fatal("local listener: %v", err)
	}
	fmt.Fprintf(os.Stderr, "dnstt-go: forwarding %s through tunnel\n", addr)

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	<-sigCh
	fmt.Fprintln(os.Stderr, "dnstt-go: shutting down")
	_ = h.Stop()
	fmt.Println(h.StatsJSON())
}

func fatal(format string, args ...interface{}) {
	fmt.Fprintf(os.Stderr, "dnstt-go: "+format+"\n", args...)
	os.Exit(1)
}
