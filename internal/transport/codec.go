package transport

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
)

// Exact limits matching RustDesk's BytesCodec & connection.rs (including CVE-2026-73108 mitigation).
const (
	Max1ByteLen           = 0x3F       // 63 bytes
	Max2ByteLen           = 0x3FFF     // 16,383 bytes
	Max3ByteLen           = 0x3FFFFF   // 4,194,303 bytes
	Max4ByteLen           = 0x3FFFFFFF // 1,073,741,823 bytes
	MaxUnauthorizedPacket = 128 * 1024 // 128 KiB pre-auth cap (src/server/connection.rs)
	DefaultMaxPacketSize  = 32 * 1024 * 1024
)

var (
	ErrFrameTooLarge = errors.New("transport: frame exceeds maximum allowed size")
)

// EncodeFrame encodes payload with RustDesk's variable 1-4 byte LE BytesCodec header.
// The lowest 2 bits of byte 0 store (headerLen - 1), and the remaining upper bits store len(payload).
func EncodeFrame(payload []byte) ([]byte, error) {
	n := len(payload)
	if n > Max4ByteLen {
		return nil, fmt.Errorf("%w: %d > %d", ErrFrameTooLarge, n, Max4ByteLen)
	}
	switch {
	case n <= Max1ByteLen:
		out := make([]byte, 1+n)
		out[0] = byte(n << 2)
		copy(out[1:], payload)
		return out, nil
	case n <= Max2ByteLen:
		out := make([]byte, 2+n)
		binary.LittleEndian.PutUint16(out[:2], uint16((n<<2)|0x01))
		copy(out[2:], payload)
		return out, nil
	case n <= Max3ByteLen:
		out := make([]byte, 3+n)
		v := uint32((n << 2) | 0x02)
		out[0] = byte(v)
		out[1] = byte(v >> 8)
		out[2] = byte(v >> 16)
		copy(out[3:], payload)
		return out, nil
	default:
		out := make([]byte, 4+n)
		binary.LittleEndian.PutUint32(out[:4], uint32((n<<2)|0x03))
		copy(out[4:], payload)
		return out, nil
	}
}

// WriteFrame writes a BytesCodec-framed packet to w.
func WriteFrame(w io.Writer, payload []byte) error {
	frame, err := EncodeFrame(payload)
	if err != nil {
		return err
	}
	_, err = w.Write(frame)
	return err
}

// ReadFrame reads a single BytesCodec-framed packet from r, enforcing maxLen before allocating.
func ReadFrame(r io.Reader, maxLen int) ([]byte, error) {
	if maxLen <= 0 || maxLen > Max4ByteLen {
		maxLen = DefaultMaxPacketSize
	}
	var hdr [4]byte
	if _, err := io.ReadFull(r, hdr[:1]); err != nil {
		return nil, err
	}
	tag := hdr[0] & 0x03
	var payloadLen int
	switch tag {
	case 0:
		payloadLen = int(hdr[0] >> 2)
	case 1:
		if _, err := io.ReadFull(r, hdr[1:2]); err != nil {
			return nil, err
		}
		payloadLen = int(binary.LittleEndian.Uint16(hdr[:2]) >> 2)
	case 2:
		if _, err := io.ReadFull(r, hdr[1:3]); err != nil {
			return nil, err
		}
		v := uint32(hdr[0]) | uint32(hdr[1])<<8 | uint32(hdr[2])<<16
		payloadLen = int(v >> 2)
	case 3:
		if _, err := io.ReadFull(r, hdr[1:4]); err != nil {
			return nil, err
		}
		payloadLen = int(binary.LittleEndian.Uint32(hdr[:4]) >> 2)
	}

	if payloadLen > maxLen {
		return nil, fmt.Errorf("%w: %d > %d", ErrFrameTooLarge, payloadLen, maxLen)
	}
	if payloadLen == 0 {
		return []byte{}, nil
	}
	payload := make([]byte, payloadLen)
	if _, err := io.ReadFull(r, payload); err != nil {
		return nil, err
	}
	return payload, nil
}
