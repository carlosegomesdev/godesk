package rendezvous

import (
	"encoding/binary"
	"net"
	"time"
)

// Default RustDesk / GoDesk network ports.
const (
	PortNatTest    = 21115
	PortRendezvous = 21116
	PortRelay      = 21117
	PortDirect     = 21118
	PortLANDiscov  = 21119
)

// EncodeAddr obfuscates a UDP/TCP SocketAddr in the compact format used by hbb_common::AddrMangle.
// IPv4: 16 bytes (LE): bytes[0..6] hold (ip4 + tm32) and (port + tm16), bytes[6..16] hold timestamp bytes.
// IPv6: 18 bytes: 16-byte IPv6 + 2-byte LE port.
func EncodeAddr(ip net.IP, port int) []byte {
	if ip4 := ip.To4(); ip4 != nil {
		tm := uint64(time.Now().UnixMicro())
		ipVal := binary.LittleEndian.Uint32(ip4)
		mangledIP := ipVal + uint32(tm)
		mangledPort := uint16(port) + uint16(tm)
		out := make([]byte, 16)
		binary.LittleEndian.PutUint32(out[0:4], mangledIP)
		binary.LittleEndian.PutUint16(out[4:6], mangledPort)
		binary.LittleEndian.PutUint64(out[6:14], tm)
		return out
	}
	ip16 := ip.To16()
	if ip16 == nil {
		return nil
	}
	out := make([]byte, 18)
	copy(out[:16], ip16)
	binary.LittleEndian.PutUint16(out[16:18], uint16(port))
	return out
}

// DecodeAddr decodes a mangled socket address back into *net.TCPAddr.
func DecodeAddr(b []byte) *net.TCPAddr {
	switch len(b) {
	case 16:
		tm := binary.LittleEndian.Uint64(b[6:14])
		ipVal := binary.LittleEndian.Uint32(b[0:4]) - uint32(tm)
		port := binary.LittleEndian.Uint16(b[4:6]) - uint16(tm)
		ip := make(net.IP, 4)
		binary.LittleEndian.PutUint32(ip, ipVal)
		return &net.TCPAddr{IP: ip, Port: int(port)}
	case 6:
		ip := make(net.IP, 4)
		copy(ip, b[0:4])
		port := binary.LittleEndian.Uint16(b[4:6])
		return &net.TCPAddr{IP: ip, Port: int(port)}
	case 18:
		ip := make(net.IP, 16)
		copy(ip, b[:16])
		port := binary.LittleEndian.Uint16(b[16:18])
		return &net.TCPAddr{IP: ip, Port: int(port)}
	default:
		return nil
	}
}
