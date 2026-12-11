package web

import (
	"bufio"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
)

const (
	wsGUID       = "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"
	OpCont       = 0x0
	OpText       = 0x1
	OpBinary     = 0x2
	OpClose      = 0x8
	OpPing       = 0x9
	OpPong       = 0xA
	maxWSMessage = 32 * 1024 * 1024
)

// WSConn is a minimal pure-Go RFC 6455 WebSocket server connection.
type WSConn struct {
	conn    net.Conn
	br      *bufio.Reader
	writeMu sync.Mutex
}

// Upgrade upgrades an HTTP GET request to a WebSocket connection.
func Upgrade(w http.ResponseWriter, r *http.Request) (*WSConn, error) {
	if !strings.EqualFold(r.Header.Get("Upgrade"), "websocket") {
		return nil, errors.New("ws: missing Upgrade: websocket header")
	}
	key := strings.TrimSpace(r.Header.Get("Sec-WebSocket-Key"))
	if key == "" {
		return nil, errors.New("ws: missing Sec-WebSocket-Key")
	}

	hj, ok := w.(http.Hijacker)
	if !ok {
		return nil, errors.New("ws: response writer does not support hijacking")
	}
	conn, rw, err := hj.Hijack()
	if err != nil {
		return nil, err
	}

	sum := sha1.Sum([]byte(key + wsGUID))
	accept := base64.StdEncoding.EncodeToString(sum[:])

	resp := fmt.Sprintf(
		"HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: %s\r\n\r\n",
		accept,
	)
	if _, err := rw.WriteString(resp); err != nil {
		_ = conn.Close()
		return nil, err
	}
	if err := rw.Flush(); err != nil {
		_ = conn.Close()
		return nil, err
	}

	return &WSConn{conn: conn, br: rw.Reader}, nil
}

func (c *WSConn) Close() error {
	c.writeMu.Lock()
	_ = c.writeFrameLocked(OpClose, nil)
	c.writeMu.Unlock()
	return c.conn.Close()
}

func (c *WSConn) WriteText(payload []byte) error {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	return c.writeFrameLocked(OpText, payload)
}

func (c *WSConn) WriteBinary(payload []byte) error {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	return c.writeFrameLocked(OpBinary, payload)
}

func (c *WSConn) writeFrameLocked(opcode byte, payload []byte) error {
	var hdr [10]byte
	hdr[0] = 0x80 | (opcode & 0x0F) // FIN=1
	n := len(payload)
	var hdrLen int
	switch {
	case n < 126:
		hdr[1] = byte(n)
		hdrLen = 2
	case n <= 0xFFFF:
		hdr[1] = 126
		binary.BigEndian.PutUint16(hdr[2:4], uint16(n))
		hdrLen = 4
	default:
		hdr[1] = 127
		binary.BigEndian.PutUint64(hdr[2:10], uint64(n))
		hdrLen = 10
	}
	if _, err := c.conn.Write(hdr[:hdrLen]); err != nil {
		return err
	}
	if n > 0 {
		_, err := c.conn.Write(payload)
		return err
	}
	return nil
}

// ReadMessage reads a complete (possibly fragmented) WebSocket message, handling Ping/Pong/Close.
func (c *WSConn) ReadMessage() (byte, []byte, error) {
	var (
		msgOp  byte
		buffer []byte
	)
	for {
		var hdr [2]byte
		if _, err := io.ReadFull(c.br, hdr[:]); err != nil {
			return 0, nil, err
		}
		fin := (hdr[0] & 0x80) != 0
		opcode := hdr[0] & 0x0F
		masked := (hdr[1] & 0x80) != 0
		plen := uint64(hdr[1] & 0x7F)

		if plen == 126 {
			var ext [2]byte
			if _, err := io.ReadFull(c.br, ext[:]); err != nil {
				return 0, nil, err
			}
			plen = uint64(binary.BigEndian.Uint16(ext[:]))
		} else if plen == 127 {
			var ext [8]byte
			if _, err := io.ReadFull(c.br, ext[:]); err != nil {
				return 0, nil, err
			}
			plen = binary.BigEndian.Uint64(ext[:])
		}

		if plen > maxWSMessage || uint64(len(buffer))+plen > maxWSMessage {
			return 0, nil, errors.New("ws: message too large")
		}

		var maskKey [4]byte
		if masked {
			if _, err := io.ReadFull(c.br, maskKey[:]); err != nil {
				return 0, nil, err
			}
		}

		payload := make([]byte, int(plen))
		if plen > 0 {
			if _, err := io.ReadFull(c.br, payload); err != nil {
				return 0, nil, err
			}
			if masked {
				for i := range payload {
					payload[i] ^= maskKey[i%4]
				}
			}
		}

		switch opcode {
		case OpPing:
			c.writeMu.Lock()
			_ = c.writeFrameLocked(OpPong, payload)
			c.writeMu.Unlock()
			continue
		case OpPong:
			continue
		case OpClose:
			return OpClose, payload, io.EOF
		case OpText, OpBinary:
			msgOp = opcode
			buffer = append(buffer, payload...)
		case OpCont:
			buffer = append(buffer, payload...)
		}

		if fin {
			return msgOp, buffer, nil
		}
	}
}
