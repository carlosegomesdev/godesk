package protocol

import (
	"encoding/binary"
	"errors"
	"math"
)

// Protobuf v3 wire types.
const (
	WireVarint  uint64 = 0
	WireFixed64 uint64 = 1
	WireBytes   uint64 = 2
	WireFixed32 uint64 = 5
)

var (
	ErrTruncated    = errors.New("protobuf: truncated data")
	ErrVarintOver   = errors.New("protobuf: varint overflow")
	ErrInvalidWire  = errors.New("protobuf: invalid wire type")
	ErrInvalidField = errors.New("protobuf: invalid field number")
)

// AppendTag appends a protobuf field tag (fieldNumber << 3 | wireType).
func AppendTag(b []byte, num uint32, typ uint64) []byte {
	return AppendVarint(b, uint64(num)<<3|typ)
}

// AppendVarint appends a base-128 unsigned varint.
func AppendVarint(b []byte, v uint64) []byte {
	for v >= 0x80 {
		b = append(b, byte(v)|0x80)
		v >>= 7
	}
	return append(b, byte(v))
}

func AppendBool(b []byte, num uint32, v bool) []byte {
	if !v {
		return b
	}
	b = AppendTag(b, num, WireVarint)
	return append(b, 1)
}

func AppendBoolExplicit(b []byte, num uint32, v bool) []byte {
	b = AppendTag(b, num, WireVarint)
	if v {
		return append(b, 1)
	}
	return append(b, 0)
}

func AppendInt32(b []byte, num uint32, v int32) []byte {
	if v == 0 {
		return b
	}
	b = AppendTag(b, num, WireVarint)
	return AppendVarint(b, uint64(int64(v)))
}

func AppendInt32Explicit(b []byte, num uint32, v int32) []byte {
	b = AppendTag(b, num, WireVarint)
	return AppendVarint(b, uint64(int64(v)))
}

func AppendInt64(b []byte, num uint32, v int64) []byte {
	if v == 0 {
		return b
	}
	b = AppendTag(b, num, WireVarint)
	return AppendVarint(b, uint64(v))
}

func AppendUint32(b []byte, num uint32, v uint32) []byte {
	if v == 0 {
		return b
	}
	b = AppendTag(b, num, WireVarint)
	return AppendVarint(b, uint64(v))
}

func AppendUint64(b []byte, num uint32, v uint64) []byte {
	if v == 0 {
		return b
	}
	b = AppendTag(b, num, WireVarint)
	return AppendVarint(b, v)
}

// AppendSint32 encodes a zigzag-encoded signed 32-bit integer.
func AppendSint32(b []byte, num uint32, v int32) []byte {
	if v == 0 {
		return b
	}
	return AppendSint32Explicit(b, num, v)
}

func AppendSint32Explicit(b []byte, num uint32, v int32) []byte {
	b = AppendTag(b, num, WireVarint)
	zz := uint32((v << 1) ^ (v >> 31))
	return AppendVarint(b, uint64(zz))
}

func AppendDouble(b []byte, num uint32, v float64) []byte {
	if v == 0 {
		return b
	}
	b = AppendTag(b, num, WireFixed64)
	var tmp [8]byte
	binary.LittleEndian.PutUint64(tmp[:], math.Float64bits(v))
	return append(b, tmp[:]...)
}

func AppendString(b []byte, num uint32, s string) []byte {
	if len(s) == 0 {
		return b
	}
	b = AppendTag(b, num, WireBytes)
	b = AppendVarint(b, uint64(len(s)))
	return append(b, s...)
}

func AppendStringExplicit(b []byte, num uint32, s string) []byte {
	b = AppendTag(b, num, WireBytes)
	b = AppendVarint(b, uint64(len(s)))
	return append(b, s...)
}

func AppendBytes(b []byte, num uint32, v []byte) []byte {
	if len(v) == 0 {
		return b
	}
	return AppendBytesExplicit(b, num, v)
}

func AppendBytesExplicit(b []byte, num uint32, v []byte) []byte {
	b = AppendTag(b, num, WireBytes)
	b = AppendVarint(b, uint64(len(v)))
	return append(b, v...)
}

// AppendMessage appends a length-delimited submessage (even when empty, for oneof presence).
func AppendMessage(b []byte, num uint32, payload []byte) []byte {
	b = AppendTag(b, num, WireBytes)
	b = AppendVarint(b, uint64(len(payload)))
	return append(b, payload...)
}

func ConsumeVarint(b []byte) (uint64, int, error) {
	var v uint64
	for i := 0; i < len(b) && i < 10; i++ {
		c := b[i]
		if i == 9 && c > 1 {
			return 0, 0, ErrVarintOver
		}
		v |= uint64(c&0x7F) << (7 * i)
		if c < 0x80 {
			return v, i + 1, nil
		}
	}
	if len(b) >= 10 {
		return 0, 0, ErrVarintOver
	}
	return 0, 0, ErrTruncated
}

func ConsumeTag(b []byte) (uint32, uint64, int, error) {
	v, n, err := ConsumeVarint(b)
	if err != nil {
		return 0, 0, 0, err
	}
	fieldNum := uint32(v >> 3)
	if fieldNum == 0 {
		return 0, 0, 0, ErrInvalidField
	}
	return fieldNum, v & 0x07, n, nil
}

func DecodeSint32(v uint64) int32 {
	u := uint32(v)
	return int32((u >> 1) ^ uint32(-int32(u&1)))
}

func ConsumeBytes(b []byte) ([]byte, int, error) {
	l, n, err := ConsumeVarint(b)
	if err != nil {
		return nil, 0, err
	}
	if l > uint64(len(b)-n) {
		return nil, 0, ErrTruncated
	}
	end := n + int(l)
	out := make([]byte, int(l))
	copy(out, b[n:end])
	return out, end, nil
}

func ConsumeBytesView(b []byte) ([]byte, int, error) {
	l, n, err := ConsumeVarint(b)
	if err != nil {
		return nil, 0, err
	}
	if l > uint64(len(b)-n) {
		return nil, 0, ErrTruncated
	}
	end := n + int(l)
	return b[n:end], end, nil
}

func ConsumeString(b []byte) (string, int, error) {
	raw, n, err := ConsumeBytesView(b)
	if err != nil {
		return "", 0, err
	}
	return string(raw), n, nil
}

func ConsumeFixed64(b []byte) (uint64, int, error) {
	if len(b) < 8 {
		return 0, 0, ErrTruncated
	}
	return binary.LittleEndian.Uint64(b[:8]), 8, nil
}

func ConsumeDouble(b []byte) (float64, int, error) {
	u, n, err := ConsumeFixed64(b)
	if err != nil {
		return 0, 0, err
	}
	return math.Float64frombits(u), n, nil
}

// SkipField skips an unknown field cleanly for forward/backward compatibility with RustDesk.
func SkipField(b []byte, wireType uint64) (int, error) {
	switch wireType {
	case WireVarint:
		_, n, err := ConsumeVarint(b)
		return n, err
	case WireFixed64:
		if len(b) < 8 {
			return 0, ErrTruncated
		}
		return 8, nil
	case WireBytes:
		_, n, err := ConsumeBytesView(b)
		return n, err
	case WireFixed32:
		if len(b) < 4 {
			return 0, ErrTruncated
		}
		return 4, nil
	default:
		return 0, ErrInvalidWire
	}
}
