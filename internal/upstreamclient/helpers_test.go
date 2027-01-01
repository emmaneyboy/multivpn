package upstreamclient

import (
	"net"
	"time"
)

type dummyAddr struct{}

func (dummyAddr) Network() string { return "dummy" }
func (dummyAddr) String() string  { return "dummy" }

type testPacketConn struct{}

func (*testPacketConn) ReadFrom(p []byte) (int, net.Addr, error) {
	return 0, dummyAddr{}, net.ErrClosed
}
func (*testPacketConn) WriteTo(p []byte, addr net.Addr) (int, error) {
	return 0, net.ErrClosed
}
func (*testPacketConn) Close() error                       { return nil }
func (*testPacketConn) LocalAddr() net.Addr                { return dummyAddr{} }
func (*testPacketConn) SetDeadline(t time.Time) error      { return nil }
func (*testPacketConn) SetReadDeadline(t time.Time) error  { return nil }
func (*testPacketConn) SetWriteDeadline(t time.Time) error { return nil }
