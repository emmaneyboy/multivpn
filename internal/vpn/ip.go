package vpn

import (
	"encoding/binary"
	"net/netip"
)

const (
	protoICMP   = 1
	protoTCP    = 6
	protoUDP    = 17
	protoICMPv6 = 58
)

type packet struct {
	src     netip.Addr
	dst     netip.Addr
	proto   byte
	payload []byte
}

// parsePacket parses an IPv4 or IPv6 packet from a TUN read. Fragmented
// packets and extension headers are not forwarded (the VPN is TCP + DNS).
func parsePacket(raw []byte) (packet, bool) {
	if len(raw) < 1 {
		return packet{}, false
	}
	switch raw[0] >> 4 {
	case 4:
		return parseIPv4(raw)
	case 6:
		return parseIPv6(raw)
	default:
		return packet{}, false
	}
}

func parseIPv4(raw []byte) (packet, bool) {
	if len(raw) < 20 {
		return packet{}, false
	}
	ihl := int(raw[0]&0x0f) * 4
	if ihl < 20 || ihl > len(raw) {
		return packet{}, false
	}
	total := int(binary.BigEndian.Uint16(raw[2:4]))
	if total < ihl || total > len(raw) {
		return packet{}, false
	}
	flagsFrag := binary.BigEndian.Uint16(raw[6:8])
	if flagsFrag&0x3fff != 0 {
		// Fragmented IPv4 packets are not reassembled.
		return packet{}, false
	}
	var s, d [4]byte
	copy(s[:], raw[12:16])
	copy(d[:], raw[16:20])
	return packet{
		src:     netip.AddrFrom4(s),
		dst:     netip.AddrFrom4(d),
		proto:   raw[9],
		payload: raw[ihl:total],
	}, true
}

func parseIPv6(raw []byte) (packet, bool) {
	if len(raw) < 40 {
		return packet{}, false
	}
	payloadLen := int(binary.BigEndian.Uint16(raw[4:6]))
	end := 40 + payloadLen
	if end > len(raw) {
		return packet{}, false
	}
	next := raw[6]
	offset := 40
	for i := 0; i < 4; i++ {
		switch next {
		case 0, 43, 60: // Hop-by-hop, routing, destination options
			if offset+2 > end {
				return packet{}, false
			}
			hdrLen := (int(raw[offset+1]) + 1) * 8
			if hdrLen < 8 || offset+hdrLen > end {
				return packet{}, false
			}
			next = raw[offset]
			offset += hdrLen
		case 44, 51, 50: // Fragment, AH, ESP
			return packet{}, false
		default:
			i = 4 // stop loop
		}
	}
	var s, d [16]byte
	copy(s[:], raw[8:24])
	copy(d[:], raw[24:40])
	return packet{
		src:     netip.AddrFrom16(s),
		dst:     netip.AddrFrom16(d),
		proto:   next,
		payload: raw[offset:end],
	}, true
}

func (e *Engine) buildIP(src, dst netip.Addr, proto byte, payload []byte) []byte {
	if !src.IsValid() || !dst.IsValid() || src.Is4() != dst.Is4() {
		return nil
	}
	if src.Is4() {
		total := 20 + len(payload)
		if total > 0xffff {
			return nil
		}
		pkt := make([]byte, total)
		pkt[0] = 0x45
		pkt[1] = 0
		binary.BigEndian.PutUint16(pkt[2:4], uint16(total))
		binary.BigEndian.PutUint16(pkt[4:6], uint16(e.ipID.Add(1)))
		binary.BigEndian.PutUint16(pkt[6:8], 0x4000) // DF
		pkt[8] = 64
		pkt[9] = proto
		s := src.As4()
		d := dst.As4()
		copy(pkt[12:16], s[:])
		copy(pkt[16:20], d[:])
		binary.BigEndian.PutUint16(pkt[10:12], checksum(pkt[:20]))
		copy(pkt[20:], payload)
		return pkt
	}
	if len(payload) > 0xffff {
		return nil
	}
	pkt := make([]byte, 40+len(payload))
	pkt[0] = 0x60
	binary.BigEndian.PutUint16(pkt[4:6], uint16(len(payload)))
	pkt[6] = proto
	pkt[7] = 64
	s := src.As16()
	d := dst.As16()
	copy(pkt[8:24], s[:])
	copy(pkt[24:40], d[:])
	copy(pkt[40:], payload)
	return pkt
}

func checksum(data []byte) uint16 {
	var sum uint32
	for len(data) >= 2 {
		sum += uint32(binary.BigEndian.Uint16(data[:2]))
		data = data[2:]
	}
	if len(data) == 1 {
		sum += uint32(data[0]) << 8
	}
	for sum>>16 != 0 {
		sum = (sum & 0xffff) + (sum >> 16)
	}
	return ^uint16(sum)
}

func checksumWithPseudo(src, dst netip.Addr, proto byte, segment []byte) uint16 {
	var sum uint32
	if src.Is4() && dst.Is4() {
		s := src.As4()
		d := dst.As4()
		for i := 0; i < 4; i += 2 {
			sum += uint32(binary.BigEndian.Uint16(s[i : i+2]))
			sum += uint32(binary.BigEndian.Uint16(d[i : i+2]))
		}
		sum += uint32(proto)
		sum += uint32(len(segment))
	} else if src.Is6() && dst.Is6() {
		s := src.As16()
		d := dst.As16()
		for i := 0; i < 16; i += 2 {
			sum += uint32(binary.BigEndian.Uint16(s[i : i+2]))
			sum += uint32(binary.BigEndian.Uint16(d[i : i+2]))
		}
		sum += uint32(len(segment) >> 16)
		sum += uint32(len(segment) & 0xffff)
		sum += uint32(proto)
	} else {
		return 0
	}
	for len(segment) >= 2 {
		sum += uint32(binary.BigEndian.Uint16(segment[:2]))
		segment = segment[2:]
	}
	if len(segment) == 1 {
		sum += uint32(segment[0]) << 8
	}
	for sum>>16 != 0 {
		sum = (sum & 0xffff) + (sum >> 16)
	}
	return ^uint16(sum)
}
