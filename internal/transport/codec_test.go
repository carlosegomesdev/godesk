package transport

import (
	"bytes"
	"errors"
	"net"
	"testing"

	"godesk/internal/crypto"
	"godesk/internal/protocol"
)

func TestBytesCodecHeaderSizes(t *testing.T) {
	sizes := []int{0, 1, 63, 64, 512, 16383, 16384, 70000}
	for _, sz := range sizes {
		payload := bytes.Repeat([]byte{0xAB}, sz)
		encoded, err := EncodeFrame(payload)
		if err != nil {
			t.Fatalf("EncodeFrame(%d) failed: %v", sz, err)
		}

		// Verify header tag matches RustDesk BytesCodec spec.
		tag := encoded[0] & 0x03
		wantTag := byte(0)
		switch {
		case sz <= Max1ByteLen:
			wantTag = 0
		case sz <= Max2ByteLen:
			wantTag = 1
		case sz <= Max3ByteLen:
			wantTag = 2
		default:
			wantTag = 3
		}
		if tag != wantTag {
			t.Fatalf("size %d: got tag %d, want %d", sz, tag, wantTag)
		}

		decoded, err := ReadFrame(bytes.NewReader(encoded), DefaultMaxPacketSize)
		if err != nil {
			t.Fatalf("ReadFrame(%d) failed: %v", sz, err)
		}
		if !bytes.Equal(decoded, payload) {
			t.Fatalf("size %d: payload mismatch", sz)
		}
	}
}

func TestBytesCodecRejectsOversizedFrame(t *testing.T) {
	payload := make([]byte, 2048)
	encoded, err := EncodeFrame(payload)
	if err != nil {
		t.Fatal(err)
	}
	_, err = ReadFrame(bytes.NewReader(encoded), 1024)
	if !errors.Is(err, ErrFrameTooLarge) {
		t.Fatalf("expected ErrFrameTooLarge, got %v", err)
	}
}

func TestFramedConnEncryptedRoundTrip(t *testing.T) {
	c1, c2 := net.Pipe()
	defer c1.Close()
	defer c2.Close()

	fc1 := NewFramedConn(c1)
	fc2 := NewFramedConn(c2)

	var key [crypto.KeySize]byte
	for i := range key {
		key[i] = byte(i + 1)
	}
	fc1.SetCipher(crypto.NewStreamCipher(key, true, nil))
	fc2.SetCipher(crypto.NewStreamCipher(key, false, nil))

	sent := &protocol.Message{
		Misc: &protocol.Misc{
			ChatMessage: &protocol.ChatMessage{Text: "Olá GoDesk criptografado!"},
		},
	}

	errCh := make(chan error, 1)
	go func() {
		errCh <- fc1.SendMessage(sent)
	}()

	got, err := fc2.RecvMessage()
	if err != nil {
		t.Fatalf("RecvMessage failed: %v", err)
	}
	if err := <-errCh; err != nil {
		t.Fatalf("SendMessage failed: %v", err)
	}
	if got.Misc == nil || got.Misc.ChatMessage == nil || got.Misc.ChatMessage.Text != sent.Misc.ChatMessage.Text {
		t.Fatalf("chat message mismatch: %+v", got.Misc)
	}
}
