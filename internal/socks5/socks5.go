// Package socks5 implements the small client-side subset of RFC 1928/1929
// needed to open CONNECT tunnels to arbitrary IPv4/IPv6 destinations through
// a SOCKS5 upstream reached over dnstt streams.
package socks5

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"time"
)

const (
	version5 = 0x05
	subVer   = 0x01

	methodNoAuth   = 0x00
	methodUserPass = 0x02
	methodNoMatch  = 0xFF

	cmdConnect = 0x01

	atypIPv4   = 0x01
	atypDomain = 0x03
	atypIPv6   = 0x04
)

// Credentials holds optional RFC 1929 username/password credentials.
type Credentials struct {
	Username string
	Password string
}

// Enabled reports whether credentials should be offered to the proxy.
func (c Credentials) Enabled() bool { return c.Username != "" || c.Password != "" }

// Validate checks RFC 1929 field limits and requires username and password
// to be supplied together.
func (c Credentials) Validate() error {
	if len(c.Username) > 255 {
		return errors.New("SOCKS5 username exceeds 255 bytes")
	}
	if len(c.Password) > 255 {
		return errors.New("SOCKS5 password exceeds 255 bytes")
	}
	if (c.Username == "") != (c.Password == "") {
		return errors.New("SOCKS5 username and password must be provided together")
	}
	return nil
}

// Connect performs the SOCKS5 greeting, optional username/password
// authentication, and CONNECT request for target:port on conn. On success the
// stream is ready to carry application payload. The context and timeout bound
// the handshake; deadlines are cleared before returning.
func Connect(ctx context.Context, conn net.Conn, target netip.Addr, port uint16, creds Credentials, timeout time.Duration) error {
	if conn == nil {
		return errors.New("socks5: connection is nil")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := creds.Validate(); err != nil {
		return err
	}
	target = target.Unmap()
	if !target.IsValid() || target.IsUnspecified() {
		return errors.New("socks5: invalid target address")
	}
	if port == 0 {
		return errors.New("socks5: invalid target port")
	}
	if timeout <= 0 {
		timeout = 20 * time.Second
	}
	deadline := time.Now().Add(timeout)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	if err := conn.SetDeadline(deadline); err != nil {
		return fmt.Errorf("socks5: set deadline: %w", err)
	}
	stopCancel := context.AfterFunc(ctx, func() {
		_ = conn.SetDeadline(time.Now())
	})
	defer func() {
		stopCancel()
		_ = conn.SetDeadline(time.Time{})
	}()

	// Greeting.
	var methods []byte
	if creds.Enabled() {
		methods = []byte{methodNoAuth, methodUserPass}
	} else {
		methods = []byte{methodNoAuth}
	}
	greeting := make([]byte, 0, 2+len(methods))
	greeting = append(greeting, version5, byte(len(methods)))
	greeting = append(greeting, methods...)
	if err := writeAll(conn, greeting); err != nil {
		return fmt.Errorf("socks5: write greeting: %w", err)
	}
	var choice [2]byte
	if _, err := io.ReadFull(conn, choice[:]); err != nil {
		return fmt.Errorf("socks5: read greeting response: %w", err)
	}
	if choice[0] != version5 {
		return fmt.Errorf("socks5: unexpected version %d", choice[0])
	}
	switch choice[1] {
	case methodNoAuth:
	case methodUserPass:
		if !creds.Enabled() {
			return errors.New("socks5: proxy requires username/password")
		}
		if err := authenticateUserPass(conn, creds); err != nil {
			return err
		}
	case methodNoMatch:
		return errors.New("socks5: no acceptable authentication method")
	default:
		return fmt.Errorf("socks5: unsupported authentication method %d", choice[1])
	}

	// CONNECT request.
	req := make([]byte, 0, 22)
	req = append(req, version5, cmdConnect, 0x00)
	if target.Is4() {
		a := target.As4()
		req = append(req, atypIPv4)
		req = append(req, a[:]...)
	} else {
		a := target.As16()
		req = append(req, atypIPv6)
		req = append(req, a[:]...)
	}
	var portBuf [2]byte
	binary.BigEndian.PutUint16(portBuf[:], port)
	req = append(req, portBuf[:]...)
	if err := writeAll(conn, req); err != nil {
		return fmt.Errorf("socks5: write connect: %w", err)
	}

	var reply [4]byte
	if _, err := io.ReadFull(conn, reply[:]); err != nil {
		return fmt.Errorf("socks5: read connect reply: %w", err)
	}
	if reply[0] != version5 {
		return fmt.Errorf("socks5: unexpected reply version %d", reply[0])
	}
	if reply[1] != 0x00 {
		return fmt.Errorf("socks5: connect failed: %s", replyMessage(reply[1]))
	}
	var addrLen int
	switch reply[3] {
	case atypIPv4:
		addrLen = 4
	case atypIPv6:
		addrLen = 16
	case atypDomain:
		var l [1]byte
		if _, err := io.ReadFull(conn, l[:]); err != nil {
			return fmt.Errorf("socks5: read bound domain length: %w", err)
		}
		addrLen = int(l[0])
	default:
		return fmt.Errorf("socks5: unsupported reply address type %d", reply[3])
	}
	// Consume BND.ADDR (possibly empty for an empty domain name) and the
	// two-byte BND.PORT so the stream is positioned at application payload.
	discard := make([]byte, addrLen+2)
	if _, err := io.ReadFull(conn, discard); err != nil {
		return fmt.Errorf("socks5: read bound address: %w", err)
	}
	return nil
}

func authenticateUserPass(conn net.Conn, creds Credentials) error {
	buf := make([]byte, 0, 3+len(creds.Username)+len(creds.Password))
	buf = append(buf, subVer, byte(len(creds.Username)))
	buf = append(buf, creds.Username...)
	buf = append(buf, byte(len(creds.Password)))
	buf = append(buf, creds.Password...)
	if err := writeAll(conn, buf); err != nil {
		return fmt.Errorf("socks5: write auth: %w", err)
	}
	var resp [2]byte
	if _, err := io.ReadFull(conn, resp[:]); err != nil {
		return fmt.Errorf("socks5: read auth response: %w", err)
	}
	if resp[0] != subVer {
		return fmt.Errorf("socks5: unexpected auth version %d", resp[0])
	}
	if resp[1] != 0x00 {
		return errors.New("socks5: authentication rejected")
	}
	return nil
}

func writeAll(w io.Writer, data []byte) error {
	for len(data) > 0 {
		n, err := w.Write(data)
		if err != nil {
			return err
		}
		if n <= 0 {
			return io.ErrUnexpectedEOF
		}
		data = data[n:]
	}
	return nil
}

func replyMessage(code byte) string {
	switch code {
	case 0x01:
		return "general failure"
	case 0x02:
		return "connection not allowed"
	case 0x03:
		return "network unreachable"
	case 0x04:
		return "host unreachable"
	case 0x05:
		return "connection refused"
	case 0x06:
		return "TTL expired"
	case 0x07:
		return "command not supported"
	case 0x08:
		return "address type not supported"
	default:
		return fmt.Sprintf("code %d", code)
	}
}
