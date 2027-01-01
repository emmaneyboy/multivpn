package auth

import (
	"context"
	"errors"
	"io"
	"net"
	"strings"
	"testing"
	"time"
)

func TestConfigNormalizedMethodAndValidation(t *testing.T) {
	cases := []struct {
		name    string
		cfg     Config
		method  string
		wantErr bool
	}{
		{"empty defaults none", Config{}, MethodNone, false},
		{"explicit none", Config{Method: MethodNone}, MethodNone, false},
		{"auto empty -> none", Config{Method: MethodAuto}, MethodNone, false},
		{"auto password preferred", Config{Method: MethodAuto, Username: "alice", Password: "secret", Token: "tok"}, MethodPassword, false},
		{"auto token fallback", Config{Method: MethodAuto, Token: "tok", ClientKey: "key"}, MethodToken, false},
		{"auto pubkey fallback", Config{Method: MethodAuto, ClientKey: "client-pub"}, MethodPubkey, false},
		{"auto password missing user fails", Config{Method: MethodAuto, Password: "secret"}, MethodPassword, true},
		{"password ok", Config{Method: MethodPassword, Username: "alice", Password: "pw"}, MethodPassword, false},
		{"password missing pass", Config{Method: MethodPassword, Username: "alice"}, MethodPassword, true},
		{"token ok", Config{Method: MethodToken, Token: "tok-123"}, MethodToken, false},
		{"token missing", Config{Method: MethodToken}, MethodToken, true},
		{"pubkey ok", Config{Method: MethodPubkey, Username: "alice", ClientKey: "ssh-ed25519 AAAA"}, MethodPubkey, false},
		{"pubkey missing key", Config{Method: MethodPubkey, Username: "alice"}, MethodPubkey, true},
		{"socks5 no auth", Config{Method: MethodSOCKS5}, MethodSOCKS5, false},
		{"socks5 user+pass", Config{Method: MethodSOCKS5, Username: "u", Password: "p"}, MethodSOCKS5, false},
		{"socks5 user only", Config{Method: MethodSOCKS5, Username: "u"}, MethodSOCKS5, true},
		{"unknown method", Config{Method: "kerberos"}, "kerberos", true},
		{"negative timeout", Config{Method: MethodNone, Timeout: -time.Second}, MethodNone, true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.cfg.NormalizedMethod(); got != tc.method {
				t.Fatalf("NormalizedMethod() = %q, want %q", got, tc.method)
			}
			err := tc.cfg.Validate()
			if tc.wantErr && err == nil {
				t.Fatal("expected validation error, got nil")
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("unexpected validation error: %v", err)
			}
		})
	}
}

func TestRedactedStringHidesSecrets(t *testing.T) {
	cfg := Config{
		Method:    MethodPassword,
		Username:  "alice",
		Password:  "super-secret-password",
		Token:     "super-secret-token",
		ClientKey: "super-secret-key",
	}
	s := cfg.RedactedString()
	for _, secret := range []string{cfg.Password, cfg.Token, cfg.ClientKey} {
		if strings.Contains(s, secret) {
			t.Fatalf("RedactedString leaked secret: %q", s)
		}
	}
	if !strings.Contains(s, "method=password") || !strings.Contains(s, "user=alice") {
		t.Fatalf("unexpected RedactedString: %q", s)
	}
}

func TestAuthenticateStreamNoneSendsNothing(t *testing.T) {
	c, s := net.Pipe()
	defer c.Close()
	defer s.Close()

	if err := AuthenticateStream(context.Background(), c, Config{}); err != nil {
		t.Fatalf("none auth failed: %v", err)
	}
	_ = s.SetReadDeadline(time.Now().Add(50 * time.Millisecond))
	var b [1]byte
	if n, err := s.Read(b[:]); n != 0 || err == nil {
		t.Fatalf("expected no bytes written for none auth, got n=%d err=%v", n, err)
	}
}

func TestFrameAuthRoundTrip(t *testing.T) {
	cases := []struct {
		name string
		cfg  Config
		ok   bool
	}{
		{
			name: "password accepted",
			cfg:  Config{Method: MethodPassword, Username: "alice", Password: "pw"},
			ok:   true,
		},
		{
			name: "password rejected",
			cfg:  Config{Method: MethodPassword, Username: "alice", Password: "wrong"},
			ok:   false,
		},
		{
			name: "auto uses token when password omitted",
			cfg:  Config{Method: MethodAuto, Username: "bob", Token: "good-token"},
			ok:   true,
		},
		{
			name: "pubkey accepted",
			cfg:  Config{Method: MethodPubkey, Username: "carol", ClientKey: "pubkey-abc"},
			ok:   true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c, s := net.Pipe()
			defer c.Close()
			defer s.Close()

			serverErr := make(chan error, 1)
			go func() {
				_, err := VerifyStream(context.Background(), s, func(req Request) error {
					switch req.Method {
					case MethodPassword:
						if ConstantTimeEqual(req.Username, "alice") && ConstantTimeEqual(req.Credential, "pw") {
							return nil
						}
					case MethodToken:
						if ConstantTimeEqual(req.Credential, "good-token") {
							return nil
						}
					case MethodPubkey:
						if ConstantTimeEqual(req.Credential, "pubkey-abc") {
							return nil
						}
					}
					return errors.New("bad credentials")
				})
				serverErr <- err
			}()

			err := AuthenticateStream(context.Background(), c, tc.cfg)
			if tc.ok && err != nil {
				t.Fatalf("expected auth success, got: %v", err)
			}
			if !tc.ok && !errors.Is(err, ErrAuthRejected) {
				t.Fatalf("expected ErrAuthRejected, got: %v", err)
			}
			if serr := <-serverErr; tc.ok && serr != nil {
				t.Fatalf("server unexpected error: %v", serr)
			}
		})
	}
}

func TestSOCKS5Auth(t *testing.T) {
	t.Run("userpass accepted", func(t *testing.T) {
		c, s := net.Pipe()
		defer c.Close()
		defer s.Close()

		done := make(chan error, 1)
		go func() {
			var g [4]byte
			if _, err := io.ReadFull(s, g[:]); err != nil {
				done <- err
				return
			}
			if _, err := s.Write([]byte{socks5Version, socks5AuthUserPsw}); err != nil {
				done <- err
				return
			}
			var hdr [2]byte
			if _, err := io.ReadFull(s, hdr[:]); err != nil {
				done <- err
				return
			}
			u := make([]byte, hdr[1])
			if _, err := io.ReadFull(s, u); err != nil {
				done <- err
				return
			}
			var plen [1]byte
			if _, err := io.ReadFull(s, plen[:]); err != nil {
				done <- err
				return
			}
			p := make([]byte, plen[0])
			if _, err := io.ReadFull(s, p); err != nil {
				done <- err
				return
			}
			if string(u) == "alice" && string(p) == "secret" {
				_, err := s.Write([]byte{socks5SubVer, statusOK})
				done <- err
				return
			}
			_, err := s.Write([]byte{socks5SubVer, statusRejected})
			done <- err
		}()

		err := AuthenticateStream(context.Background(), c, Config{
			Method:   MethodSOCKS5,
			Username: "alice",
			Password: "secret",
		})
		if err != nil {
			t.Fatalf("socks5 auth failed: %v", err)
		}
		if serr := <-done; serr != nil {
			t.Fatalf("server failed: %v", serr)
		}
	})

	t.Run("no password offers no-auth", func(t *testing.T) {
		c, s := net.Pipe()
		defer c.Close()
		defer s.Close()

		done := make(chan error, 1)
		go func() {
			var g [3]byte
			if _, err := io.ReadFull(s, g[:]); err != nil {
				done <- err
				return
			}
			if g[0] != socks5Version || g[1] != 1 || g[2] != socks5AuthNone {
				done <- errors.New("expected only no-auth greeting")
				return
			}
			_, err := s.Write([]byte{socks5Version, socks5AuthNone})
			done <- err
		}()

		if err := AuthenticateStream(context.Background(), c, Config{Method: MethodSOCKS5}); err != nil {
			t.Fatalf("socks5 no-auth failed: %v", err)
		}
		if serr := <-done; serr != nil {
			t.Fatalf("server failed: %v", serr)
		}
	})
}

func TestAuthenticateStreamContextCancel(t *testing.T) {
	c, s := net.Pipe()
	defer c.Close()
	defer s.Close()

	// Drain client write so pipe doesn't block on Write, then stall response.
	go func() {
		_, _ = io.Copy(io.Discard, s)
	}()

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	err := AuthenticateStream(ctx, c, Config{
		Method:  MethodToken,
		Token:   "tok",
		Timeout: 5 * time.Second,
	})
	if err == nil {
		t.Fatal("expected timeout/cancel error, got nil")
	}
}
