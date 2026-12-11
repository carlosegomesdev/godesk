package transport

import (
	"bufio"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"godesk/internal/crypto"
	"godesk/internal/protocol"
)

// FramedConn wraps a net.Conn with RustDesk BytesCodec framing and optional NaCl stream encryption.
type FramedConn struct {
	conn      net.Conn
	reader    *bufio.Reader
	writeMu   sync.Mutex
	cipherMu  sync.RWMutex
	cipher    *crypto.StreamCipher
	maxPacket atomic.Int64
}

func NewFramedConn(conn net.Conn) *FramedConn {
	if tcp, ok := conn.(*net.TCPConn); ok {
		_ = tcp.SetNoDelay(true)
	}
	fc := &FramedConn{
		conn:   conn,
		reader: bufio.NewReaderSize(conn, 64*1024),
	}
	fc.maxPacket.Store(MaxUnauthorizedPacket)
	return fc
}

func (f *FramedConn) SetMaxPacketLen(n int) {
	f.maxPacket.Store(int64(n))
}

func (f *FramedConn) SetCipher(c *crypto.StreamCipher) {
	f.cipherMu.Lock()
	f.cipher = c
	f.cipherMu.Unlock()
}

func (f *FramedConn) IsEncrypted() bool {
	f.cipherMu.RLock()
	ok := f.cipher != nil
	f.cipherMu.RUnlock()
	return ok
}

func (f *FramedConn) RemoteAddr() net.Addr {
	return f.conn.RemoteAddr()
}

func (f *FramedConn) LocalAddr() net.Addr {
	return f.conn.LocalAddr()
}

func (f *FramedConn) SetReadDeadline(t time.Time) error {
	return f.conn.SetReadDeadline(t)
}

func (f *FramedConn) SetWriteDeadline(t time.Time) error {
	return f.conn.SetWriteDeadline(t)
}

func (f *FramedConn) Close() error {
	return f.conn.Close()
}

// SendBytes encrypts (if active) and writes a framed packet.
func (f *FramedConn) SendBytes(payload []byte) error {
	f.writeMu.Lock()
	defer f.writeMu.Unlock()

	f.cipherMu.RLock()
	c := f.cipher
	f.cipherMu.RUnlock()

	if c != nil && len(payload) > 0 {
		payload = c.Encrypt(payload)
	}
	return WriteFrame(f.conn, payload)
}

// RecvBytes reads a framed packet and decrypts it (if active).
func (f *FramedConn) RecvBytes() ([]byte, error) {
	raw, err := ReadFrame(f.reader, int(f.maxPacket.Load()))
	if err != nil {
		return nil, err
	}
	f.cipherMu.RLock()
	c := f.cipher
	f.cipherMu.RUnlock()

	if c != nil && len(raw) > 0 {
		return c.Decrypt(raw)
	}
	return raw, nil
}

func (f *FramedConn) SendMessage(msg *protocol.Message) error {
	return f.SendBytes(msg.Marshal())
}

func (f *FramedConn) RecvMessage() (*protocol.Message, error) {
	raw, err := f.RecvBytes()
	if err != nil {
		return nil, err
	}
	return protocol.UnmarshalMessage(raw)
}

func (f *FramedConn) SendRendezvous(msg *protocol.RendezvousMessage) error {
	return f.SendBytes(msg.Marshal())
}

func (f *FramedConn) RecvRendezvous() (*protocol.RendezvousMessage, error) {
	raw, err := f.RecvBytes()
	if err != nil {
		return nil, err
	}
	return protocol.UnmarshalRendezvousMessage(raw)
}
