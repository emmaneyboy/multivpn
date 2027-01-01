package client

import (
	"errors"
	"time"

	dnsttdns "example.com/dnstt-go/internal/dns"
)

type Config struct {
	Domain           string
	Resolvers        []dnsttdns.Resolver
	MaxOutstanding   int
	QueryInterval    time.Duration
	QueryTimeout     time.Duration
	AdaptivePacing   bool
	MaxQueryInterval time.Duration
	EnableCompress   bool
	// Logger is optional diagnostic logging. It must not be used for
	// sensitive payloads, keys, or credentials.
	Logger func(format string, args ...interface{})
}

func DefaultConfig() Config {
	return Config{
		MaxOutstanding: 16,
		QueryInterval:  0,
		QueryTimeout:   20 * time.Second,
		EnableCompress: false,
	}
}

func (c Config) Validate() error {
	if c.Domain == "" {
		return errors.New("tunnel domain is required")
	}
	if len(c.Resolvers) == 0 {
		return errors.New("at least one recursive DNS resolver is required")
	}
	if c.MaxOutstanding < 1 {
		return errors.New("max outstanding must be positive")
	}
	if c.MaxOutstanding > 1024 {
		return errors.New("max outstanding must not exceed 1024")
	}
	if c.QueryInterval < 0 {
		return errors.New("query interval must not be negative")
	}
	if c.QueryTimeout < 0 {
		return errors.New("query timeout must not be negative")
	}
	if c.MaxQueryInterval < 0 {
		return errors.New("max query interval must not be negative")
	}
	if c.EnableCompress {
		return errors.New("compression is not supported by the dnstt wire protocol and must remain disabled")
	}
	seen := make(map[string]struct{}, len(c.Resolvers))
	for _, r := range c.Resolvers {
		if r.Address == "" {
			return errors.New("resolver address cannot be empty")
		}
		if r.Timeout < 0 {
			return errors.New("resolver timeout must not be negative")
		}
		if _, _, err := dnsttdns.NormalizeResolver(r); err != nil {
			return err
		}
		key := r.Transport + "|" + r.Address
		if _, dup := seen[key]; dup {
			return errors.New("duplicate resolver configured: " + r.Address)
		}
		seen[key] = struct{}{}
	}
	return nil
}
