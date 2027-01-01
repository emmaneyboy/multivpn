// Package auth implements optional stream-level client authentication that
// runs inside the already-encrypted dnstt Noise NK tunnel.
//
// Upstream dnstt authenticates the server via its static Curve25519 public key
// (Noise_NK_25519_ChaChaPoly_BLAKE2s) and does not define client credentials on
// the wire. Keeping client authentication as an optional stream-level step
// preserves 100% compatibility with unmodified upstream dnstt-server binaries
// when Method is empty or MethodNone, while supporting username/password,
// bearer token, client key, automatic fallback, and SOCKS5 (RFC 1928/1929)
// authentication when forwarding to an auth-aware upstream service.
package auth

import (
	"context"
	"crypto/subtle"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"time"
)

const (
	// MethodNone disables stream-level authentication (default). No extra
	// bytes are sent on the tunnel stream, preserving unmodified dnstt-server
	// compatibility.
	MethodNone = "none"
	// MethodAuto selects the best configured method: password if Password is
	// supplied, otherwise token if Token is supplied, otherwise pubkey if
	// ClientKey is supplied, otherwise none.
	MethodAuto = "auto"
	// MethodPassword authenticates with a username and password.
	MethodPassword = "password"
	// MethodToken authenticates with a bearer/shared token (username optional).
	MethodToken = "token"
	// MethodPubkey authenticates with a client public/shared key credential
	// (username optional), useful when a password is not supplied.
	MethodPubkey = "pubkey"
	// MethodSOCKS5 performs RFC 1928 / RFC 1929 greeting and optional
	// username/password authentication against an upstream SOCKS5 proxy. If no
	// password is supplied, only no-auth (0x00) is offered.
	MethodSOCKS5 = "socks5"
)

const (
	frameVersion      byte = 0x01
	methodBytePass    byte = 0x01
	methodByteToken   byte = 0x02
	methodBytePubkey  byte = 0x03
	statusOK          byte = 0x00
	statusRejected    byte = 0x01
	socks5Version     byte = 0x05
	socks5AuthNone    byte = 0x00
	socks5AuthUserPsw byte = 0x02
	socks5AuthNoMatch byte = 0xFF
	socks5SubVer      byte = 0x01

	maxUsernameLen = 255
	maxSecretLen   = 4096
	maxReasonLen   = 255
	maxSOCKS5Field = 255

	defaultHandshakeTimeout = 15 * time.Second
)

var (
	frameMagic = [2]byte{'D', 'A'}

	// ErrAuthRejected is returned when the peer rejects the client credentials.
	ErrAuthRejected = errors.New("authentication rejected")
	// ErrInvalidConfig is returned when authentication configuration is invalid.
	ErrInvalidConfig = errors.New("invalid auth configuration")
)

// Config configures optional stream-level authentication. Password, Token, and
// ClientKey are sensitive and must never be logged.
type Config struct {
	Method    string
	Username  string
	Password  string
	Token     string
	ClientKey string
	Timeout   time.Duration
}

// NormalizedMethod returns the canonical effective authentication method after
// resolving empty values to MethodNone and MethodAuto based on which
// credentials are populated.
func (c Config) NormalizedMethod() string {
	m := strings.ToLower(strings.TrimSpace(c.Method))
	switch m {
	case "":
		return MethodNone
	case MethodAuto:
		switch {
		case c.Password != "":
			return MethodPassword
		case c.Token != "":
			return MethodToken
		case c.ClientKey != "":
			return MethodPubkey
		default:
			return MethodNone
		}
	default:
		return m
	}
}

// Enabled reports whether stream-level authentication will send any bytes.
func (c Config) Enabled() bool {
	return c.NormalizedMethod() != MethodNone
}

// Validate checks that the configured method is supported and has the required
// credentials within protocol length limits.
func (c Config) Validate() error {
	raw := strings.ToLower(strings.TrimSpace(c.Method))
	switch raw {
	case "", MethodNone, MethodAuto, MethodPassword, MethodToken, MethodPubkey, MethodSOCKS5:
	default:
		return fmt.Errorf("%w: unknown auth method %q", ErrInvalidConfig, c.Method)
	}
	if c.Timeout < 0 {
		return fmt.Errorf("%w: auth timeout must not be negative", ErrInvalidConfig)
	}
	if len(c.Username) > maxUsernameLen {
		return fmt.Errorf("%w: username exceeds %d bytes", ErrInvalidConfig, maxUsernameLen)
	}
	if len(c.Password) > maxSecretLen {
		return fmt.Errorf("%w: password exceeds %d bytes", ErrInvalidConfig, maxSecretLen)
	}
	if len(c.Token) > maxSecretLen {
		return fmt.Errorf("%w: token exceeds %d bytes", ErrInvalidConfig, maxSecretLen)
	}
	if len(c.ClientKey) > maxSecretLen {
		return fmt.Errorf("%w: client key exceeds %d bytes", ErrInvalidConfig, maxSecretLen)
	}

	switch c.NormalizedMethod() {
	case MethodNone:
		return nil
	case MethodPassword:
		if strings.TrimSpace(c.Username) == "" {
			return fmt.Errorf("%w: username is required for password auth", ErrInvalidConfig)
		}
		if c.Password == "" {
			return fmt.Errorf("%w: password is required for password auth", ErrInvalidConfig)
		}
	case MethodToken:
		if c.Token == "" {
			return fmt.Errorf("%w: token is required for token auth", ErrInvalidConfig)
		}
	case MethodPubkey:
		if c.ClientKey == "" {
			return fmt.Errorf("%w: client key is required for pubkey auth", ErrInvalidConfig)
		}
	case MethodSOCKS5:
		if c.Username != "" && c.Password == "" {
			return fmt.Errorf("%w: password is required when username is set for socks5 auth", ErrInvalidConfig)
		}
		if c.Password != "" && c.Username == "" {
			return fmt.Errorf("%w: username is required when password is set for socks5 auth", ErrInvalidConfig)
		}
		if len(c.Username) > maxSOCKS5Field || len(c.Password) > maxSOCKS5Field {
			return fmt.Errorf("%w: socks5 username and password must not exceed %d bytes", ErrInvalidConfig, maxSOCKS5Field)
		}
	}
	return nil
}

// RedactedString returns a log-safe summary containing no secrets.
func (c Config) RedactedString() string {
	method := c.NormalizedMethod()
	if method == MethodNone {
		return "method=none"
	}
	if c.Username != "" {
		return fmt.Sprintf("method=%s user=%s", method, c.Username)
	}
	return fmt.Sprintf("method=%s", method)
}

// AuthenticateStream performs client-side stream authentication on conn.
// For MethodNone it returns nil immediately without writing to conn.
func AuthenticateStream(ctx context.Context, conn net.Conn, cfg Config) error {
	if err := cfg.Validate(); err != nil {
		return err
	}
	method := cfg.NormalizedMethod()
	if method == MethodNone {
		return nil
	}
	if conn == nil {
		return errors.New("stream connection is nil")
	}
	if err := ctx.Err(); err != nil {
		return err
	}

	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = defaultHandshakeTimeout
	}
	deadline := time.Now().Add(timeout)
	if ctxDeadline, ok := ctx.Deadline(); ok && ctxDeadline.Before(deadline) {
		deadline = ctxDeadline
	}
	_ = conn.SetDeadline(deadline)
	defer conn.SetDeadline(time.Time{})

	stopCancel := context.AfterFunc(ctx, func() {
		_ = conn.SetDeadline(time.Now())
	})
	defer stopCancel()

	switch method {
	case MethodSOCKS5:
		return authenticateSOCKS5(conn, cfg.Username, cfg.Password)
	case MethodPassword:
		return authenticateFrame(conn, methodBytePass, cfg.Username, cfg.Password)
	case MethodToken:
		return authenticateFrame(conn, methodByteToken, cfg.Username, cfg.Token)
	case MethodPubkey:
		return authenticateFrame(conn, methodBytePubkey, cfg.Username, cfg.ClientKey)
	default:
		return fmt.Errorf("%w: unsupported auth method %q", ErrInvalidConfig, method)
	}
}

func authenticateFrame(conn net.Conn, methodByte byte, username, credential string) error {
	total := 2 + 1 + 1 + 2 + len(username) + 2 + len(credential)
	buf := make([]byte, total)
	buf[0] = frameMagic[0]
	buf[1] = frameMagic[1]
	buf[2] = frameVersion
	buf[3] = methodByte
	off := 4
	binary.BigEndian.PutUint16(buf[off:], uint16(len(username)))
	off += 2
	off += copy(buf[off:], username)
	binary.BigEndian.PutUint16(buf[off:], uint16(len(credential)))
	off += 2
	copy(buf[off:], credential)

	if _, err := conn.Write(buf); err != nil {
		return fmt.Errorf("send auth frame: %w", err)
	}

	var respHdr [3]byte
	if _, err := io.ReadFull(conn, respHdr[:]); err != nil {
		return fmt.Errorf("read auth response: %w", err)
	}
	if respHdr[0] != frameVersion {
		return fmt.Errorf("unexpected auth response version %d", respHdr[0])
	}
	reasonLen := int(respHdr[2])
	var reason string
	if reasonLen > 0 {
		reasonBuf := make([]byte, reasonLen)
		if _, err := io.ReadFull(conn, reasonBuf); err != nil {
			return fmt.Errorf("read auth response reason: %w", err)
		}
		reason = string(reasonBuf)
	}
	if respHdr[1] != statusOK {
		if reason != "" {
			return fmt.Errorf("%w: %s", ErrAuthRejected, reason)
		}
		return ErrAuthRejected
	}
	return nil
}

func authenticateSOCKS5(conn net.Conn, username, password string) error {
	var greeting []byte
	if username != "" && password != "" {
		// Offer both username/password (preferred) and no-auth fallback.
		greeting = []byte{socks5Version, 2, socks5AuthUserPsw, socks5AuthNone}
	} else {
		// No password supplied: only offer no-auth.
		greeting = []byte{socks5Version, 1, socks5AuthNone}
	}
	if _, err := conn.Write(greeting); err != nil {
		return fmt.Errorf("socks5 greeting write: %w", err)
	}
	var choice [2]byte
	if _, err := io.ReadFull(conn, choice[:]); err != nil {
		return fmt.Errorf("socks5 greeting read: %w", err)
	}
	if choice[0] != socks5Version {
		return fmt.Errorf("socks5 unexpected version %d", choice[0])
	}
	switch choice[1] {
	case socks5AuthNone:
		return nil
	case socks5AuthUserPsw:
		if username == "" || password == "" {
			return fmt.Errorf("%w: server requires username/password", ErrAuthRejected)
		}
		req := make([]byte, 3+len(username)+len(password))
		req[0] = socks5SubVer
		req[1] = byte(len(username))
		off := 2 + copy(req[2:], username)
		req[off] = byte(len(password))
		copy(req[off+1:], password)
		if _, err := conn.Write(req); err != nil {
			return fmt.Errorf("socks5 auth write: %w", err)
		}
		var resp [2]byte
		if _, err := io.ReadFull(conn, resp[:]); err != nil {
			return fmt.Errorf("socks5 auth read: %w", err)
		}
		if resp[0] != socks5SubVer {
			return fmt.Errorf("socks5 unexpected auth version %d", resp[0])
		}
		if resp[1] != statusOK {
			return ErrAuthRejected
		}
		return nil
	case socks5AuthNoMatch:
		return fmt.Errorf("%w: socks5 no acceptable auth method", ErrAuthRejected)
	default:
		return fmt.Errorf("socks5 unsupported auth method %d", choice[1])
	}
}

// Request is a decoded client authentication frame received by VerifyStream.
type Request struct {
	Method     string
	Username   string
	Credential string
}

// Validator verifies a decoded Request on the server side. Return nil to accept
// the stream, or an error to reject it.
type Validator func(req Request) error

// VerifyStream reads a framed client authentication request from conn, invokes
// validator, and writes the bounded status response. It does not handle SOCKS5
// streams (use a standard SOCKS5 server for MethodSOCKS5).
func VerifyStream(ctx context.Context, conn net.Conn, validator Validator) (Request, error) {
	if conn == nil {
		return Request{}, errors.New("stream connection is nil")
	}
	if validator == nil {
		return Request{}, errors.New("auth validator is nil")
	}
	if err := ctx.Err(); err != nil {
		return Request{}, err
	}

	deadline := time.Now().Add(defaultHandshakeTimeout)
	if ctxDeadline, ok := ctx.Deadline(); ok && ctxDeadline.Before(deadline) {
		deadline = ctxDeadline
	}
	_ = conn.SetDeadline(deadline)
	defer conn.SetDeadline(time.Time{})

	stopCancel := context.AfterFunc(ctx, func() {
		_ = conn.SetDeadline(time.Now())
	})
	defer stopCancel()

	var hdr [4]byte
	if _, err := io.ReadFull(conn, hdr[:]); err != nil {
		return Request{}, fmt.Errorf("read auth header: %w", err)
	}
	if hdr[0] != frameMagic[0] || hdr[1] != frameMagic[1] {
		_ = writeAuthResponse(conn, statusRejected, "invalid auth header")
		return Request{}, errors.New("invalid auth magic")
	}
	if hdr[2] != frameVersion {
		_ = writeAuthResponse(conn, statusRejected, "unsupported auth version")
		return Request{}, fmt.Errorf("unsupported auth version %d", hdr[2])
	}

	var method string
	switch hdr[3] {
	case methodBytePass:
		method = MethodPassword
	case methodByteToken:
		method = MethodToken
	case methodBytePubkey:
		method = MethodPubkey
	default:
		_ = writeAuthResponse(conn, statusRejected, "unsupported auth method")
		return Request{}, fmt.Errorf("unsupported auth method byte %d", hdr[3])
	}

	var lenBuf [2]byte
	if _, err := io.ReadFull(conn, lenBuf[:]); err != nil {
		return Request{}, fmt.Errorf("read username length: %w", err)
	}
	userLen := int(binary.BigEndian.Uint16(lenBuf[:]))
	if userLen > maxUsernameLen {
		_ = writeAuthResponse(conn, statusRejected, "username too long")
		return Request{}, errors.New("username exceeds max length")
	}
	userBuf := make([]byte, userLen)
	if _, err := io.ReadFull(conn, userBuf); err != nil {
		return Request{}, fmt.Errorf("read username: %w", err)
	}

	if _, err := io.ReadFull(conn, lenBuf[:]); err != nil {
		return Request{}, fmt.Errorf("read credential length: %w", err)
	}
	credLen := int(binary.BigEndian.Uint16(lenBuf[:]))
	if credLen > maxSecretLen {
		_ = writeAuthResponse(conn, statusRejected, "credential too long")
		return Request{}, errors.New("credential exceeds max length")
	}
	credBuf := make([]byte, credLen)
	if _, err := io.ReadFull(conn, credBuf); err != nil {
		return Request{}, fmt.Errorf("read credential: %w", err)
	}

	req := Request{
		Method:     method,
		Username:   string(userBuf),
		Credential: string(credBuf),
	}
	if err := validator(req); err != nil {
		_ = writeAuthResponse(conn, statusRejected, "authentication failed")
		return req, fmt.Errorf("%w: %v", ErrAuthRejected, err)
	}
	if err := writeAuthResponse(conn, statusOK, ""); err != nil {
		return req, fmt.Errorf("write auth response: %w", err)
	}
	return req, nil
}

func writeAuthResponse(conn net.Conn, status byte, reason string) error {
	if len(reason) > maxReasonLen {
		reason = reason[:maxReasonLen]
	}
	buf := make([]byte, 3+len(reason))
	buf[0] = frameVersion
	buf[1] = status
	buf[2] = byte(len(reason))
	copy(buf[3:], reason)
	_, err := conn.Write(buf)
	return err
}

// ConstantTimeEqual compares two strings in constant time.
func ConstantTimeEqual(a, b string) bool {
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}
